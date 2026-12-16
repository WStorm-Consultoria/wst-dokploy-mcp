package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const defaultBaseURL = "https://api.cloudflare.com/client/v4"

// Client interacts with the Cloudflare v4 DNS API.
type Client struct {
	baseURL    string
	apiToken   string
	zoneID     string
	httpClient *http.Client
}

// DNSRecord represents a Cloudflare DNS record.
type DNSRecord struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl"`
	Proxied bool   `json:"proxied"`
}

type apiResponse[T any] struct {
	Success bool       `json:"success"`
	Errors  []apiError `json:"errors"`
	Result  T          `json:"result"`
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// NewClient creates a new Cloudflare API v4 client.
func NewClient(apiToken, zoneID string) *Client {
	return &Client{
		baseURL:  defaultBaseURL,
		apiToken: apiToken,
		zoneID:   zoneID,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// UpsertARecord creates or updates an A record for the given FQDN pointing to ip.
func (c *Client) UpsertARecord(ctx context.Context, fqdn, ip string, proxied bool) (*DNSRecord, error) {
	existing, err := c.findARecord(ctx, fqdn)
	if err != nil {
		return nil, fmt.Errorf("cloudflare lookup failed: %w", err)
	}

	payload := map[string]any{
		"type":    "A",
		"name":    fqdn,
		"content": ip,
		"ttl":     1, // Automatic TTL
		"proxied": proxied,
	}

	if existing != nil {
		endpoint := fmt.Sprintf("%s/zones/%s/dns_records/%s", c.baseURL, c.zoneID, existing.ID)
		var resp apiResponse[DNSRecord]
		if err := c.doJSON(ctx, http.MethodPut, endpoint, payload, &resp); err != nil {
			return nil, fmt.Errorf("cloudflare update failed: %w", err)
		}
		return &resp.Result, nil
	}

	endpoint := fmt.Sprintf("%s/zones/%s/dns_records", c.baseURL, c.zoneID)
	var resp apiResponse[DNSRecord]
	if err := c.doJSON(ctx, http.MethodPost, endpoint, payload, &resp); err != nil {
		return nil, fmt.Errorf("cloudflare create failed: %w", err)
	}
	return &resp.Result, nil
}

func (c *Client) findARecord(ctx context.Context, fqdn string) (*DNSRecord, error) {
	endpoint := fmt.Sprintf("%s/zones/%s/dns_records?type=A&name=%s",
		c.baseURL, c.zoneID, url.QueryEscape(fqdn))

	var resp apiResponse[[]DNSRecord]
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return nil, err
	}
	if len(resp.Result) == 0 {
		return nil, nil
	}
	return &resp.Result[0], nil
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("Content-Type", "application/json")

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

	if out != nil {
		if err := json.Unmarshal(rawResp, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}

	return nil
}
