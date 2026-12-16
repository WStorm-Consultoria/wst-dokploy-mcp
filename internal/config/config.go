package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	GitHubToken          string
	GitHubOwner          string
	DokployURL           string
	DokployAPIKey        string
	DokployServerID      string
	CloudflareAPIToken   string
	CloudflareZoneID     string
	CloudflareBaseDomain string
	ServerPublicIP       string
}

// Load reads configuration from environment variables and validates all required fields.
func Load() (*Config, error) {
	cfg := &Config{
		GitHubToken:          strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		GitHubOwner:          strings.TrimSpace(os.Getenv("GITHUB_OWNER")),
		DokployURL:           strings.TrimRight(strings.TrimSpace(os.Getenv("DOKPLOY_URL")), "/"),
		DokployAPIKey:        strings.TrimSpace(os.Getenv("DOKPLOY_API_KEY")),
		DokployServerID:      strings.TrimSpace(os.Getenv("DOKPLOY_SERVER_ID")),
		CloudflareAPIToken:   strings.TrimSpace(os.Getenv("CLOUDFLARE_API_TOKEN")),
		CloudflareZoneID:     strings.TrimSpace(os.Getenv("CLOUDFLARE_ZONE_ID")),
		CloudflareBaseDomain: strings.TrimSpace(os.Getenv("CLOUDFLARE_BASE_DOMAIN")),
		ServerPublicIP:       strings.TrimSpace(os.Getenv("SERVER_PUBLIC_IP")),
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Validate checks that all required configuration fields are present and well-formed.
func (c *Config) Validate() error {
	var missing []string

	if c.GitHubToken == "" {
		missing = append(missing, "GITHUB_TOKEN")
	}
	if c.DokployURL == "" {
		missing = append(missing, "DOKPLOY_URL")
	}
	if c.DokployAPIKey == "" {
		missing = append(missing, "DOKPLOY_API_KEY")
	}
	if c.CloudflareAPIToken == "" {
		missing = append(missing, "CLOUDFLARE_API_TOKEN")
	}
	if c.CloudflareZoneID == "" {
		missing = append(missing, "CLOUDFLARE_ZONE_ID")
	}
	if c.CloudflareBaseDomain == "" {
		missing = append(missing, "CLOUDFLARE_BASE_DOMAIN")
	}
	if c.ServerPublicIP == "" {
		missing = append(missing, "SERVER_PUBLIC_IP")
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	parsedURL, err := url.ParseRequestURI(c.DokployURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return fmt.Errorf("invalid DOKPLOY_URL %q: must be a valid http or https URL", c.DokployURL)
	}

	ip := net.ParseIP(c.ServerPublicIP)
	if ip == nil || ip.To4() == nil {
		return errors.New("invalid SERVER_PUBLIC_IP: must be a valid IPv4 address")
	}

	return nil
}
