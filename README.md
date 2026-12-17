# wst-dokploy-mcp

A single-binary **Model Context Protocol (MCP)** server written in Go supporting both `stdio` and **Streamable HTTP** (`MCP_TRANSPORT=http`) transports. It enables developers to create GitHub repositories, provision projects and applications on **Dokploy**, configure **Cloudflare** DNS `A` records, and trigger deployments with **Let's Encrypt** SSL certificates directly from their IDE prompts.

## Features

- **GitHub Integration**: Create private or public repositories via the GitHub REST API.
- **Dokploy Provisioning**: Create projects, applications, attach domains with automatic Let's Encrypt SSL, and trigger deployments.
- **Cloudflare DNS**: Upsert `A` records pointing subdomains to your Dokploy server's public IPv4 address.
- **Single Binary**: Zero runtime dependencies; compiles to a static binary for Linux, macOS, and Windows.

## Available MCP Tools

| Tool | Description |
| :--- | :--- |
| `github_create_repo` | Create a new GitHub repository with slug normalization. |
| `dokploy_create_project` | Create a new project in Dokploy. |
| `dokploy_provision_app` | Upsert Cloudflare DNS `A` record, create a Dokploy application, attach a Let's Encrypt domain, and optionally deploy. |
| `dokploy_deploy_app` | Trigger a deployment for an existing Dokploy application. |
| `cloudflare_upsert_dns` | Create or update a Cloudflare DNS `A` record pointing to `SERVER_PUBLIC_IP`. |

## Installation

### From Source

```bash
git clone https://github.com/seu-usuario/wst-dokploy-mcp.git
cd wst-dokploy-mcp
make build
```

To install into `$GOPATH/bin`:

```bash
make install
```

### With Docker (VPS / Streamable HTTP)

1. Start the server with Docker Compose (exposes `/mcp` and `/health` on port `8080`):

```bash
docker compose up -d --build
```

2. Configure your IDE MCP client to connect to the remote endpoint, passing your credentials via HTTP `headers`:

```json
{
  "mcpServers": {
    "wst-dokploy": {
      "serverUrl": "https://mcp.example.com/mcp",
      "headers": {
        "X-GitHub-Token": "ghp_...",
        "X-Dokploy-Url": "https://dokploy.example.com",
        "X-Dokploy-Api-Key": "...",
        "X-Cloudflare-Api-Token": "...",
        "X-Cloudflare-Zone-Id": "...",
        "X-Cloudflare-Base-Domain": "example.com",
        "X-Server-Public-Ip": "203.0.113.10"
      }
    }
  }
}
```

Optional headers: `X-GitHub-Owner`, `X-Dokploy-Server-Id`.

> **Note:** When `MCP_TRANSPORT=http` is set, server-side environment variables are optional and act as defaults if a client omits a header.

### With Docker (`stdio`)

1. Build the image:

```bash
docker build -t wst-dokploy-mcp:latest .
```

2. Configure your IDE MCP client to run the container via `stdio`, passing the credentials directly in `env`:

```json
{
  "mcpServers": {
    "wst-dokploy": {
      "command": "docker",
      "args": [
        "run",
        "-i",
        "--rm",
        "-e", "GITHUB_TOKEN",
        "-e", "DOKPLOY_URL",
        "-e", "DOKPLOY_API_KEY",
        "-e", "CLOUDFLARE_API_TOKEN",
        "-e", "CLOUDFLARE_ZONE_ID",
        "-e", "CLOUDFLARE_BASE_DOMAIN",
        "-e", "SERVER_PUBLIC_IP",
        "wst-dokploy-mcp:latest"
      ],
      "env": {
        "GITHUB_TOKEN": "ghp_...",
        "DOKPLOY_URL": "https://dokploy.example.com",
        "DOKPLOY_API_KEY": "...",
        "CLOUDFLARE_API_TOKEN": "...",
        "CLOUDFLARE_ZONE_ID": "...",
        "CLOUDFLARE_BASE_DOMAIN": "example.com",
        "SERVER_PUBLIC_IP": "203.0.113.10"
      }
    }
  }
}
```

## Configuration

Copy `.env.example` to `.env` (or export the variables in your IDE MCP configuration):

| Variable | Required | Description |
| :--- | :---: | :--- |
| `GITHUB_TOKEN` | Yes | GitHub Personal Access Token (`repo` scope). |
| `GITHUB_OWNER` | No | Default GitHub username or organization. |
| `DOKPLOY_URL` | Yes | Base URL of your Dokploy instance (e.g., `https://dokploy.example.com`). |
| `DOKPLOY_API_KEY` | Yes | Dokploy API key. |
| `DOKPLOY_SERVER_ID` | No | Default Dokploy Server ID for multi-server setups. |
| `CLOUDFLARE_API_TOKEN` | Yes | Cloudflare API Token with `Zone:DNS:Edit` permission. |
| `CLOUDFLARE_ZONE_ID` | Yes | Cloudflare Zone ID for your base domain. |
| `CLOUDFLARE_BASE_DOMAIN` | Yes | Base domain managed by the Zone ID (e.g., `example.com`). |
| `SERVER_PUBLIC_IP` | Yes | Public IPv4 address of your Dokploy server. |

### IDE MCP Configuration Example

```json
{
  "mcpServers": {
    "wst-dokploy": {
      "command": "/path/to/wst-dokploy-mcp",
      "env": {
        "GITHUB_TOKEN": "ghp_...",
        "DOKPLOY_URL": "https://dokploy.example.com",
        "DOKPLOY_API_KEY": "...",
        "CLOUDFLARE_API_TOKEN": "...",
        "CLOUDFLARE_ZONE_ID": "...",
        "CLOUDFLARE_BASE_DOMAIN": "example.com",
        "SERVER_PUBLIC_IP": "203.0.113.10"
      }
    }
  }
}
```

## Development

```bash
# Run unit tests with race detector
make test

# Run go vet and formatting checks
make lint

# Cross-compile release binaries into dist/
make release
```

## License

Licensed under the [Apache License 2.0](LICENSE).
