package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const defaultBaseURL = "https://api.github.com"

// Client interacts with the GitHub REST API.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// Repository represents a GitHub repository.
type Repository struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	HTMLURL  string `json:"html_url"`
	CloneURL string `json:"clone_url"`
	SSHURL   string `json:"ssh_url"`
	Private  bool   `json:"private"`
}

// NewClient creates a new GitHub REST API client.
func NewClient(token string) *Client {
	return &Client{
		baseURL: defaultBaseURL,
		token:   token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// CreateRepository creates a new repository under the authenticated user.
func (c *Client) CreateRepository(ctx context.Context, name, description string, private bool) (*Repository, error) {
	payload := map[string]any{
		"name":        name,
		"description": description,
		"private":     private,
		"auto_init":   true,
	}

	var repo Repository
	if err := c.doJSON(ctx, http.MethodPost, "/user/repos", payload, &repo); err != nil {
		return nil, fmt.Errorf("github create repository: %w", err)
	}
	return &repo, nil
}

// GetRepository retrieves metadata for an existing GitHub repository.
func (c *Client) GetRepository(ctx context.Context, owner, name string) (*Repository, error) {
	path := fmt.Sprintf("/repos/%s/%s", owner, name)
	var repo Repository
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &repo); err != nil {
		return nil, fmt.Errorf("github get repository: %w", err)
	}
	return &repo, nil
}

// Webhook represents a GitHub repository webhook.
type Webhook struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Active bool     `json:"active"`
	Events []string `json:"events"`
	URL    string   `json:"url"`
}

// CreateWebhook creates a webhook on a GitHub repository.
func (c *Client) CreateWebhook(ctx context.Context, owner, repo, webhookURL, secret string, events []string) (*Webhook, error) {
	if len(events) == 0 {
		events = []string{"push"}
	}
	config := map[string]any{
		"url":          webhookURL,
		"content_type": "json",
		"insecure_ssl": "0",
	}
	if secret != "" {
		config["secret"] = secret
	}
	payload := map[string]any{
		"name":   "web",
		"active": true,
		"events": events,
		"config": config,
	}

	path := fmt.Sprintf("/repos/%s/%s/hooks", owner, repo)
	var hook Webhook
	if err := c.doJSON(ctx, http.MethodPost, path, payload, &hook); err != nil {
		return nil, fmt.Errorf("github create webhook: %w", err)
	}
	return &hook, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	rawResp, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", res.StatusCode, string(rawResp))
	}

	if out != nil && len(rawResp) > 0 {
		if err := json.Unmarshal(rawResp, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}

	return nil
}
