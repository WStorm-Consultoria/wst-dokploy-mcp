package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/mark3labs/mcp-go/server"

	"github.com/seu-usuario/wst-dokploy-mcp/internal/cloudflare"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/config"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/dokploy"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/github"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/tools"
)

var version = "dev"

func main() {
	transport := strings.ToLower(strings.TrimSpace(os.Getenv("MCP_TRANSPORT")))
	if transport == "" {
		transport = "stdio"
	}

	var cfg *config.Config
	var err error
	if transport == "http" {
		cfg = config.LoadFromEnv()
	} else {
		cfg, err = config.Load()
		if err != nil {
			fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
			os.Exit(1)
		}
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

	if transport == "http" {
		port := strings.TrimSpace(os.Getenv("PORT"))
		if port == "" {
			port = "8080"
		}
		addr := ":" + port

		streamable := server.NewStreamableHTTPServer(
			mcpServer,
			server.WithHTTPContextFunc(config.HTTPContextFunc(cfg)),
		)

		mux := http.NewServeMux()
		mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		mux.Handle("/mcp", streamable)
		mux.Handle("/", streamable)

		fmt.Fprintf(os.Stderr, "wst-dokploy-mcp listening on %s (Streamable HTTP)\n", addr)
		if err := http.ListenAndServe(addr, mux); err != nil {
			fmt.Fprintf(os.Stderr, "server error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := server.ServeStdio(mcpServer); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}
