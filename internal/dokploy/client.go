package dokploy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client interacts with the Dokploy HTTP API.
type Client struct {
	baseURL    string
	apiKey     string
	serverID   string
	httpClient *http.Client
}

// Environment represents a Dokploy project environment.
type Environment struct {
	EnvironmentID string `json:"environmentId"`
	Name          string `json:"name"`
}

// Project represents a Dokploy project.
type Project struct {
	ProjectID    string        `json:"projectId"`
	Name         string        `json:"name"`
	Description  string        `json:"description,omitempty"`
	Environments []Environment `json:"environments,omitempty"`
}

// Application represents a Dokploy application.
type Application struct {
	ApplicationID string `json:"applicationId"`
	Name          string `json:"name"`
	AppName       string `json:"appName"`
	ProjectID     string `json:"projectId"`
	Status        string `json:"applicationStatus,omitempty"`
	RefreshToken  string `json:"refreshToken,omitempty"`
	WebhookURL    string `json:"webhookUrl,omitempty"`
}

// Domain represents a Dokploy domain configuration.
type Domain struct {
	DomainID        string `json:"domainId"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	HTTPS           bool   `json:"https"`
	CertificateType string `json:"certificateType"`
}

// NewClient creates a new Dokploy API client.
func NewClient(baseURL, apiKey, serverID string) *Client {
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		apiKey:   apiKey,
		serverID: serverID,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// CreateProject creates a new project in Dokploy.
func (c *Client) CreateProject(ctx context.Context, name, description string) (*Project, error) {
	payload := map[string]any{
		"name":        name,
		"description": description,
	}
	var proj Project
	if err := c.doJSON(ctx, http.MethodPost, "/api/project.create", payload, &proj); err != nil {
		return nil, fmt.Errorf("dokploy create project: %w", err)
	}
	return &proj, nil
}

// ListProjects lists all existing projects in Dokploy.
func (c *Client) ListProjects(ctx context.Context) ([]Project, error) {
	var projects []Project
	if err := c.doJSON(ctx, http.MethodGet, "/api/project.all", nil, &projects); err != nil {
		return nil, fmt.Errorf("dokploy list projects: %w", err)
	}
	return projects, nil
}

// GetProject retrieves a single project by ID, including its environments.
func (c *Client) GetProject(ctx context.Context, projectID string) (*Project, error) {
	var proj Project
	if err := c.doJSON(ctx, http.MethodGet, "/api/project.one?projectId="+projectID, nil, &proj); err != nil {
		return nil, fmt.Errorf("dokploy get project: %w", err)
	}
	return &proj, nil
}

// GetApplication retrieves a single application by ID, including its webhook URL.
func (c *Client) GetApplication(ctx context.Context, applicationID string) (*Application, error) {
	var app Application
	if err := c.doJSON(ctx, http.MethodGet, "/api/application.one?applicationId="+applicationID, nil, &app); err != nil {
		return nil, fmt.Errorf("dokploy get application: %w", err)
	}
	if app.RefreshToken != "" {
		app.WebhookURL = c.baseURL + "/api/deploy/" + app.RefreshToken
	}
	return &app, nil
}

// CreateApplication creates a new application inside a Dokploy project.
func (c *Client) CreateApplication(ctx context.Context, projectID, name, appName, description string) (*Application, error) {
	proj, err := c.GetProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("dokploy resolve environment: %w", err)
	}
	if len(proj.Environments) == 0 {
		return nil, fmt.Errorf("dokploy project %s has no environments", projectID)
	}
	envID := proj.Environments[0].EnvironmentID

	payload := map[string]any{
		"projectId":     projectID,
		"environmentId": envID,
		"name":          name,
		"appName":       appName,
		"description":   description,
	}
	if c.serverID != "" {
		payload["serverId"] = c.serverID
	}

	var app Application
	if err := c.doJSON(ctx, http.MethodPost, "/api/application.create", payload, &app); err != nil {
		return nil, fmt.Errorf("dokploy create application: %w", err)
	}
	return &app, nil
}

// CreateDomain attaches a domain with Let's Encrypt SSL to a Dokploy application.
func (c *Client) CreateDomain(ctx context.Context, applicationID, host string, port int, https bool) (*Domain, error) {
	certType := "none"
	if https {
		certType = "letsencrypt"
	}

	payload := map[string]any{
		"applicationId":   applicationID,
		"host":            host,
		"port":            port,
		"https":           https,
		"certificateType": certType,
		"path":            "/",
	}

	var dom Domain
	if err := c.doJSON(ctx, http.MethodPost, "/api/domain.create", payload, &dom); err != nil {
		return nil, fmt.Errorf("dokploy create domain: %w", err)
	}
	return &dom, nil
}

// DeployApplication triggers a deployment for the given application ID.
func (c *Client) DeployApplication(ctx context.Context, applicationID string) error {
	payload := map[string]any{
		"applicationId": applicationID,
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/application.deploy", payload, nil); err != nil {
		return fmt.Errorf("dokploy deploy application: %w", err)
	}
	return nil
}

// SaveGitProvider configures a custom Git repository and branch on a Dokploy application.
func (c *Client) SaveGitProvider(ctx context.Context, applicationID, gitURL, branch, buildPath string) error {
	payload := map[string]any{
		"applicationId":      applicationID,
		"customGitUrl":       gitURL,
		"customGitBranch":    branch,
		"customGitBuildPath": buildPath,
		"watchPaths":         []string{},
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/application.saveGitProvider", payload, nil); err != nil {
		return fmt.Errorf("dokploy save git provider: %w", err)
	}
	return nil
}

// GitHubProvider represents a configured GitHub App provider in Dokploy.
type GitHubProvider struct {
	GitHubID string `json:"githubId"`
	Name     string `json:"name"`
}

// ListGitHubProviders lists all configured GitHub App providers in Dokploy.
func (c *Client) ListGitHubProviders(ctx context.Context) ([]GitHubProvider, error) {
	var providers []GitHubProvider
	if err := c.doJSON(ctx, http.MethodGet, "/api/github.githubProviders", nil, &providers); err != nil {
		return nil, fmt.Errorf("dokploy list github providers: %w", err)
	}
	return providers, nil
}

// SaveGitHubProvider configures a Dokploy application to use a connected GitHub App provider.
func (c *Client) SaveGitHubProvider(ctx context.Context, applicationID, githubID, owner, repo, branch, buildPath string) error {
	payload := map[string]any{
		"applicationId": applicationID,
		"githubId":      githubID,
		"owner":         owner,
		"repository":    repo,
		"branch":        branch,
		"buildPath":     buildPath,
		"watchPaths":    []string{},
		"triggerType":   "push",
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/application.saveGithubProvider", payload, nil); err != nil {
		return fmt.Errorf("dokploy save github provider: %w", err)
	}
	return nil
}

// Compose represents a Dokploy Docker Compose service.
type Compose struct {
	ComposeID     string `json:"composeId"`
	Name          string `json:"name"`
	AppName       string `json:"appName"`
	ProjectID     string `json:"projectId"`
	ComposeStatus string `json:"composeStatus,omitempty"`
}

// CreateCompose creates a new Docker Compose service inside a Dokploy project.
func (c *Client) CreateCompose(ctx context.Context, projectID, name, appName, description string) (*Compose, error) {
	proj, err := c.GetProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("dokploy resolve environment: %w", err)
	}
	if len(proj.Environments) == 0 {
		return nil, fmt.Errorf("dokploy project %s has no environments", projectID)
	}
	envID := proj.Environments[0].EnvironmentID

	payload := map[string]any{
		"projectId":     projectID,
		"environmentId": envID,
		"name":          name,
		"appName":       appName,
		"description":   description,
		"composeType":   "docker-compose",
	}
	if c.serverID != "" {
		payload["serverId"] = c.serverID
	}

	var comp Compose
	if err := c.doJSON(ctx, http.MethodPost, "/api/compose.create", payload, &comp); err != nil {
		return nil, fmt.Errorf("dokploy create compose: %w", err)
	}
	return &comp, nil
}

// UpdateComposeGitHub configures a Dokploy Compose service to pull from a GitHub App repository.
func (c *Client) UpdateComposeGitHub(ctx context.Context, composeID, githubID, owner, repo, branch, composePath string) error {
	payload := map[string]any{
		"composeId":   composeID,
		"sourceType":  "github",
		"githubId":    githubID,
		"owner":       owner,
		"repository":  repo,
		"branch":      branch,
		"composePath": composePath,
		"triggerType": "push",
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/compose.update", payload, nil); err != nil {
		return fmt.Errorf("dokploy update compose github: %w", err)
	}
	return nil
}

// CreateComposeDomain attaches a domain with Let's Encrypt SSL to a Compose service.
func (c *Client) CreateComposeDomain(ctx context.Context, composeID, serviceName, host string, port int, https bool) (*Domain, error) {
	certType := "none"
	if https {
		certType = "letsencrypt"
	}
	payload := map[string]any{
		"composeId":       composeID,
		"serviceName":     serviceName,
		"domainType":      "compose",
		"host":            host,
		"port":            port,
		"https":           https,
		"certificateType": certType,
		"path":            "/",
	}
	var dom Domain
	if err := c.doJSON(ctx, http.MethodPost, "/api/domain.create", payload, &dom); err != nil {
		return nil, fmt.Errorf("dokploy create compose domain: %w", err)
	}
	return &dom, nil
}

// DeployCompose triggers a deployment for the given Compose ID.
func (c *Client) DeployCompose(ctx context.Context, composeID string) error {
	payload := map[string]any{
		"composeId": composeID,
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/compose.deploy", payload, nil); err != nil {
		return fmt.Errorf("dokploy deploy compose: %w", err)
	}
	return nil
}

// GetCompose retrieves details of a Dokploy Compose service, including its status and deployments.
func (c *Client) GetCompose(ctx context.Context, composeID string) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/api/compose.one?composeId="+composeID, nil, &out); err != nil {
		return nil, fmt.Errorf("dokploy get compose: %w", err)
	}
	return out, nil
}

// UpdateComposeEnv sets the environment variables (.env content) on a Compose service.
func (c *Client) UpdateComposeEnv(ctx context.Context, composeID, env string) error {
	payload := map[string]any{
		"composeId": composeID,
		"env":       env,
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/compose.update", payload, nil); err != nil {
		return fmt.Errorf("dokploy update compose env: %w", err)
	}
	return nil
}

// SaveApplicationEnv sets the environment variables (.env content) on a Dokploy application.
func (c *Client) SaveApplicationEnv(ctx context.Context, applicationID, env string) error {
	payload := map[string]any{
		"applicationId": applicationID,
		"env":           env,
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/application.saveEnvironment", payload, nil); err != nil {
		return fmt.Errorf("dokploy save application env: %w", err)
	}
	return nil
}

// BuildWebhookURL constructs a Dokploy deploy webhook URL from a refreshToken.
func (c *Client) BuildWebhookURL(refreshToken string) string {
	if refreshToken == "" {
		return ""
	}
	return c.baseURL + "/api/deploy/" + refreshToken
}

// DeleteApplication deletes an existing Dokploy application.
func (c *Client) DeleteApplication(ctx context.Context, applicationID string) error {
	payload := map[string]any{
		"applicationId": applicationID,
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/application.delete", payload, nil); err != nil {
		return fmt.Errorf("dokploy delete application: %w", err)
	}
	return nil
}

// SaveBuildType configures the build type (e.g. dockerfile) on a Dokploy application.
func (c *Client) SaveBuildType(ctx context.Context, applicationID, buildType, dockerfile, dockerContextPath string) error {
	payload := map[string]any{
		"applicationId":     applicationID,
		"buildType":         buildType,
		"dockerfile":        dockerfile,
		"dockerContextPath": dockerContextPath,
		"dockerBuildStage":  "",
		"herokuVersion":     "",
		"railpackVersion":   "",
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/application.saveBuildType", payload, nil); err != nil {
		return fmt.Errorf("dokploy save build type: %w", err)
	}
	return nil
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
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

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
