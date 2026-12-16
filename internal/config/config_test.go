package config

import (
	"strings"
	"testing"
)

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GITHUB_TOKEN", "ghp_testtoken123")
	t.Setenv("GITHUB_OWNER", "test-org")
	t.Setenv("DOKPLOY_URL", "https://dokploy.example.com/")
	t.Setenv("DOKPLOY_API_KEY", "dk_testkey123")
	t.Setenv("DOKPLOY_SERVER_ID", "srv_123")
	t.Setenv("CLOUDFLARE_API_TOKEN", "cf_testtoken123")
	t.Setenv("CLOUDFLARE_ZONE_ID", "zone_123")
	t.Setenv("CLOUDFLARE_BASE_DOMAIN", "example.com")
	t.Setenv("SERVER_PUBLIC_IP", "203.0.113.10")
}

func TestLoad_ValidConfig(t *testing.T) {
	setValidEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if cfg.DokployURL != "https://dokploy.example.com" {
		t.Errorf("expected trailing slash to be trimmed, got %q", cfg.DokployURL)
	}
	if cfg.GitHubOwner != "test-org" {
		t.Errorf("expected GitHubOwner 'test-org', got %q", cfg.GitHubOwner)
	}
	if cfg.ServerPublicIP != "203.0.113.10" {
		t.Errorf("expected ServerPublicIP '203.0.113.10', got %q", cfg.ServerPublicIP)
	}
}

func TestLoad_MissingRequiredVars(t *testing.T) {
	required := []string{
		"GITHUB_TOKEN",
		"DOKPLOY_URL",
		"DOKPLOY_API_KEY",
		"CLOUDFLARE_API_TOKEN",
		"CLOUDFLARE_ZONE_ID",
		"CLOUDFLARE_BASE_DOMAIN",
		"SERVER_PUBLIC_IP",
	}

	for _, envVar := range required {
		t.Run("missing_"+envVar, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv(envVar, "")

			_, err := Load()
			if err == nil {
				t.Fatalf("expected error when %s is missing, got nil", envVar)
			}
			if !strings.Contains(err.Error(), envVar) {
				t.Errorf("expected error to mention %s, got %q", envVar, err.Error())
			}
		})
	}
}

func TestLoad_InvalidDokployURL(t *testing.T) {
	cases := []string{
		"not-a-url",
		"ftp://dokploy.example.com",
		"https://",
	}

	for _, tc := range cases {
		t.Run(tc, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv("DOKPLOY_URL", tc)

			_, err := Load()
			if err == nil {
				t.Fatalf("expected error for invalid DOKPLOY_URL %q, got nil", tc)
			}
		})
	}
}

func TestLoad_InvalidServerPublicIP(t *testing.T) {
	cases := []string{
		"not-an-ip",
		"999.999.999.999",
		"2001:db8::1", // IPv6 is rejected for A records
	}

	for _, tc := range cases {
		t.Run(tc, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv("SERVER_PUBLIC_IP", tc)

			_, err := Load()
			if err == nil {
				t.Fatalf("expected error for invalid SERVER_PUBLIC_IP %q, got nil", tc)
			}
		})
	}
}
