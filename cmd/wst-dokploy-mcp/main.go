package main

import (
	"fmt"
	"os"

	"github.com/mark3labs/mcp-go/server"

	"github.com/seu-usuario/wst-dokploy-mcp/internal/cloudflare"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/config"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/dokploy"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/github"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/tools"
)

var version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(1)
	}

	ghClient := github.NewClient(cfg.GitHubToken)
	dpClient := dokploy.NewClient(cfg.DokployURL, cfg.DokployAPIKey, cfg.DokployServerID)
	cfClient := cloudflare.NewClient(cfg.CloudflareAPIToken, cfg.CloudflareZoneID)

	mcpServer := server.NewMCPServer(
		"wst-dokploy-mcp",
		version,
		server.WithToolCapabilities(true),
	)

	handler := tools.NewHandler(cfg, ghClient, dpClient, cfClient)
	handler.RegisterAll(mcpServer)

	if err := server.ServeStdio(mcpServer); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}
