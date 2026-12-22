package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/seu-usuario/wst-dokploy-mcp/internal/cloudflare"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/config"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/dokploy"
	"github.com/seu-usuario/wst-dokploy-mcp/internal/github"
)

var (
	nonSlugChars    = regexp.MustCompile(`[^a-z0-9-]+`)
	multiHyphens    = regexp.MustCompile(`-{2,}`)
	validDNSLabelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// Handler holds the service clients and configuration for MCP tool execution.
type Handler struct {
	cfg *config.Config
	gh  *github.Client
	dp  *dokploy.Client
	cf  *cloudflare.Client
}

// NewHandler creates a new MCP tool handler.
func NewHandler(cfg *config.Config, gh *github.Client, dp *dokploy.Client, cf *cloudflare.Client) *Handler {
	return &Handler{
		cfg: cfg,
		gh:  gh,
		dp:  dp,
		cf:  cf,
	}
}

func (h *Handler) resolve(ctx context.Context) (*config.Config, *github.Client, *dokploy.Client, *cloudflare.Client) {
	if reqCfg := config.FromContext(ctx); reqCfg != nil {
		return reqCfg,
			github.NewClient(reqCfg.GitHubToken),
			dokploy.NewClient(reqCfg.DokployURL, reqCfg.DokployAPIKey, reqCfg.DokployServerID),
			cloudflare.NewClient(reqCfg.CloudflareAPIToken, reqCfg.CloudflareZoneID)
	}
	return h.cfg, h.gh, h.dp, h.cf
}

// RegisterAll registers all MCP tools on the provided MCPServer.
func (h *Handler) RegisterAll(s *server.MCPServer) {
	s.AddTool(
		mcp.NewTool("github_create_repo",
			mcp.WithDescription("Create a new GitHub repository"),
			mcp.WithString("name", mcp.Required(), mcp.Description("Repository name")),
			mcp.WithString("description", mcp.Description("Repository description")),
			mcp.WithBoolean("private", mcp.Description("Whether the repository should be private (default: true)")),
		),
		h.handleGitHubCreateRepo,
	)

	s.AddTool(
		mcp.NewTool("github_create_webhook",
			mcp.WithDescription("Create a GitHub webhook on a repository"),
			mcp.WithString("owner", mcp.Required(), mcp.Description("Repository owner (e.g. 'WBlackstorm')")),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository name (e.g. 'wst-tour')")),
			mcp.WithString("webhook_url", mcp.Required(), mcp.Description("Target webhook URL")),
			mcp.WithString("secret", mcp.Description("Optional webhook secret")),
			mcp.WithString("events", mcp.Description("Comma-separated GitHub events (default: 'push')")),
		),
		h.handleGitHubCreateWebhook,
	)

	s.AddTool(
		mcp.NewTool("dokploy_create_project",
			mcp.WithDescription("Create a new project in Dokploy"),
			mcp.WithString("name", mcp.Required(), mcp.Description("Project name")),
			mcp.WithString("description", mcp.Description("Project description")),
		),
		h.handleDokployCreateProject,
	)

	s.AddTool(
		mcp.NewTool("dokploy_list_projects",
			mcp.WithDescription("List all existing projects in Dokploy"),
		),
		h.handleDokployListProjects,
	)

	s.AddTool(
		mcp.NewTool("dokploy_provision_app",
			mcp.WithDescription("Create a Dokploy application, configure Cloudflare DNS A record, attach Let's Encrypt SSL domain, and optionally deploy"),
			mcp.WithString("project_id", mcp.Required(), mcp.Description("Dokploy project ID")),
			mcp.WithString("name", mcp.Required(), mcp.Description("Application display name")),
			mcp.WithString("subdomain", mcp.Required(), mcp.Description("Subdomain label (e.g. 'api' for api.example.com)")),
			mcp.WithNumber("port", mcp.Description("Container port exposed by the application (default: 3000)")),
			mcp.WithBoolean("proxied", mcp.Description("Enable Cloudflare proxy (orange cloud) for DNS record (default: false)")),
			mcp.WithBoolean("deploy", mcp.Description("Trigger immediate deployment after provisioning (default: false)")),
		),
		h.handleDokployProvisionApp,
	)

	s.AddTool(
		mcp.NewTool("dokploy_deploy_app",
			mcp.WithDescription("Trigger a deployment for an existing Dokploy application"),
			mcp.WithString("application_id", mcp.Required(), mcp.Description("Dokploy application ID")),
		),
		h.handleDokployDeployApp,
	)

	s.AddTool(
		mcp.NewTool("dokploy_get_app",
			mcp.WithDescription("Get details of an existing Dokploy application, including its webhook URL"),
			mcp.WithString("application_id", mcp.Required(), mcp.Description("Dokploy application ID")),
		),
		h.handleDokployGetApp,
	)

	s.AddTool(
		mcp.NewTool("dokploy_configure_app",
			mcp.WithDescription("Configure Git repository, branch, and Docker build settings on a Dokploy application"),
			mcp.WithString("application_id", mcp.Required(), mcp.Description("Dokploy application ID")),
			mcp.WithString("git_url", mcp.Description("Custom Git repository URL (used if owner/repo are not set)")),
			mcp.WithString("owner", mcp.Description("GitHub repository owner (uses Dokploy GitHub App provider)")),
			mcp.WithString("repo", mcp.Description("GitHub repository name (uses Dokploy GitHub App provider)")),
			mcp.WithString("github_id", mcp.Description("Dokploy GitHub provider ID (optional, auto-resolved if omitted)")),
			mcp.WithString("branch", mcp.Description("Git branch (default: 'main')")),
			mcp.WithString("build_path", mcp.Description("Git build path (default: '/')")),
			mcp.WithString("build_type", mcp.Description("Build type (default: 'dockerfile')")),
			mcp.WithString("dockerfile", mcp.Description("Dockerfile path (default: 'Dockerfile')")),
			mcp.WithString("docker_context_path", mcp.Description("Docker build context path (default: '.')")),
		),
		h.handleDokployConfigureApp,
	)

	s.AddTool(
		mcp.NewTool("dokploy_provision_compose",
			mcp.WithDescription("Create a Dokploy Docker Compose service, link GitHub App repo, configure Cloudflare DNS + Let's Encrypt SSL, and optionally deploy"),
			mcp.WithString("project_id", mcp.Required(), mcp.Description("Dokploy project ID")),
			mcp.WithString("name", mcp.Required(), mcp.Description("Compose service display name")),
			mcp.WithString("subdomain", mcp.Required(), mcp.Description("Subdomain label (e.g. 'nezo' for nezo.wstorm.com.br)")),
			mcp.WithString("owner", mcp.Required(), mcp.Description("GitHub repository owner")),
			mcp.WithString("repo", mcp.Required(), mcp.Description("GitHub repository name")),
			mcp.WithString("service_name", mcp.Description("Docker Compose service name to expose (default: 'web')")),
			mcp.WithNumber("port", mcp.Description("Container port exposed by the service (default: 80)")),
			mcp.WithString("branch", mcp.Description("Git branch (default: 'main')")),
			mcp.WithString("compose_path", mcp.Description("Path to docker-compose.yml (default: './docker-compose.yml')")),
			mcp.WithBoolean("proxied", mcp.Description("Enable Cloudflare proxy (default: false)")),
			mcp.WithBoolean("deploy", mcp.Description("Trigger immediate deployment (default: true)")),
		),
		h.handleDokployProvisionCompose,
	)

	s.AddTool(
		mcp.NewTool("dokploy_update_compose_env",
			mcp.WithDescription("Set environment variables (.env content) on a Dokploy Compose service and optionally redeploy"),
			mcp.WithString("compose_id", mcp.Required(), mcp.Description("Dokploy Compose ID")),
			mcp.WithString("env", mcp.Required(), mcp.Description("Environment variables in KEY=VALUE newline-separated format")),
			mcp.WithBoolean("deploy", mcp.Description("Trigger deployment after updating env (default: true)")),
		),
		h.handleDokployUpdateComposeEnv,
	)

	s.AddTool(
		mcp.NewTool("dokploy_delete_app",
			mcp.WithDescription("Delete an existing Dokploy application"),
			mcp.WithString("application_id", mcp.Required(), mcp.Description("Dokploy application ID")),
		),
		h.handleDokployDeleteApp,
	)

	s.AddTool(
		mcp.NewTool("dokploy_get_compose",
			mcp.WithDescription("Get details and status of an existing Dokploy Compose service"),
			mcp.WithString("compose_id", mcp.Required(), mcp.Description("Dokploy Compose ID")),
		),
		h.handleDokployGetCompose,
	)

	s.AddTool(
		mcp.NewTool("cloudflare_upsert_dns",
			mcp.WithDescription("Create or update a Cloudflare DNS A record pointing to SERVER_PUBLIC_IP"),
			mcp.WithString("subdomain", mcp.Required(), mcp.Description("Subdomain label (e.g. 'app' for app.example.com)")),
			mcp.WithBoolean("proxied", mcp.Description("Enable Cloudflare proxy (default: false)")),
		),
		h.handleCloudflareUpsertDNS,
	)

	s.AddTool(
		mcp.NewTool("deploy_application",
			mcp.WithDescription("End-to-end agentic deploy: find/create Dokploy project, provision Docker or Docker Compose app from a GitHub branch, set environment variables, configure Cloudflare DNS + Let's Encrypt SSL, create GitHub push webhook for auto-deploy, and trigger deployment"),
			mcp.WithString("name", mcp.Required(), mcp.Description("Application display name")),
			mcp.WithString("subdomain", mcp.Required(), mcp.Description("Subdomain label (e.g. 'app') or full domain (e.g. 'app.example.com')")),
			mcp.WithString("owner", mcp.Required(), mcp.Description("GitHub repository owner")),
			mcp.WithString("repo", mcp.Required(), mcp.Description("GitHub repository name")),
			mcp.WithString("branch", mcp.Description("Git branch to deploy (default: 'main')")),
			mcp.WithString("app_type", mcp.Description("Application type: 'docker' (Dockerfile) or 'compose' (Docker Compose) (default: 'docker')")),
			mcp.WithString("project_id", mcp.Description("Existing Dokploy project ID (optional; if omitted, finds or creates project by project_name or name)")),
			mcp.WithString("project_name", mcp.Description("Dokploy project name to find or create when project_id is omitted (default: same as name)")),
			mcp.WithString("env", mcp.Description("Environment variables in KEY=VALUE newline-separated format")),
			mcp.WithNumber("port", mcp.Description("Container port exposed by the application (default: 3000 for docker, 80 for compose)")),
			mcp.WithString("service_name", mcp.Description("Docker Compose service name to expose when app_type is 'compose' (default: 'web')")),
			mcp.WithString("dockerfile", mcp.Description("Dockerfile path when app_type is 'docker' (default: 'Dockerfile')")),
			mcp.WithString("compose_path", mcp.Description("Path to docker-compose.yml when app_type is 'compose' (default: './docker-compose.yml')")),
			mcp.WithBoolean("proxied", mcp.Description("Enable Cloudflare proxy (orange cloud) for DNS record (default: false)")),
			mcp.WithBoolean("setup_webhook", mcp.Description("Create GitHub push webhook on owner/repo for automatic redeploys (default: true)")),
			mcp.WithBoolean("deploy", mcp.Description("Trigger immediate deployment after provisioning (default: true)")),
		),
		h.handleDeployApplication,
	)

	s.AddPrompt(
		mcp.NewPrompt("deploy-app",
			mcp.WithPromptDescription("Deploy an application to Dokploy with Cloudflare DNS, SSL, environment variables, and GitHub auto-deploy webhook"),
			mcp.WithArgument("domain", mcp.ArgumentDescription("Subdomain or full domain for the application (e.g. 'app' or 'app.example.com')"), mcp.RequiredArgument()),
			mcp.WithArgument("branch", mcp.ArgumentDescription("GitHub branch to deploy (e.g. 'main')"), mcp.RequiredArgument()),
			mcp.WithArgument("app_type", mcp.ArgumentDescription("Application type: 'docker' or 'compose' (default: 'docker')")),
		),
		h.handleDeployAppPrompt,
	)
}

// SanitizeSlug normalizes an arbitrary string into a lowercase DNS-safe slug.
func SanitizeSlug(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = nonSlugChars.ReplaceAllString(s, "-")
	s = multiHyphens.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// ValidateSubdomain verifies that a subdomain label conforms to RFC 1123 DNS label rules.
func ValidateSubdomain(subdomain string) error {
	s := strings.ToLower(strings.TrimSpace(subdomain))
	if s == "" {
		return errors.New("subdomain cannot be empty")
	}
	if len(s) > 63 {
		return fmt.Errorf("subdomain %q exceeds 63 characters", s)
	}
	if !validDNSLabelRe.MatchString(s) {
		return fmt.Errorf("subdomain %q must contain only lowercase alphanumeric characters and hyphens, and cannot start or end with a hyphen", s)
	}
	return nil
}

func (h *Handler) handleGitHubCreateRepo(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	name, err := req.RequireString("name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	slug := SanitizeSlug(name)
	if slug == "" {
		return mcp.NewToolResultError("invalid repository name: produces empty slug"), nil
	}

	description := req.GetString("description", "")
	private := req.GetBool("private", true)

	_, gh, _, _ := h.resolve(ctx)
	repo, err := gh.CreateRepository(ctx, slug, description, private)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	return jsonResult(repo)
}

func (h *Handler) handleDokployCreateProject(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	name, err := req.RequireString("name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	description := req.GetString("description", "")

	_, _, dp, _ := h.resolve(ctx)
	proj, err := dp.CreateProject(ctx, name, description)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	return jsonResult(proj)
}

func (h *Handler) handleDokployProvisionApp(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	projectID, err := req.RequireString("project_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	name, err := req.RequireString("name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	subdomain, err := req.RequireString("subdomain")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	if err := ValidateSubdomain(subdomain); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	appName := SanitizeSlug(name)
	if appName == "" {
		return mcp.NewToolResultError("invalid application name: produces empty slug"), nil
	}

	port := req.GetInt("port", 3000)
	proxied := req.GetBool("proxied", false)
	deploy := req.GetBool("deploy", false)

	cfg, _, dp, cf := h.resolve(ctx)
	fqdn := fmt.Sprintf("%s.%s", subdomain, cfg.CloudflareBaseDomain)

	dnsRecord, err := cf.UpsertARecord(ctx, fqdn, cfg.ServerPublicIP, proxied)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to configure DNS: %v", err)), nil
	}

	app, err := dp.CreateApplication(ctx, projectID, name, appName, "")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to create Dokploy application: %v", err)), nil
	}

	domain, err := dp.CreateDomain(ctx, app.ApplicationID, fqdn, port, true)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to attach domain: %v", err)), nil
	}

	if deploy {
		if err := dp.DeployApplication(ctx, app.ApplicationID); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("application provisioned, but deploy failed: %v", err)), nil
		}
	}

	return jsonResult(map[string]any{
		"application": app,
		"domain":      domain,
		"dns_record":  dnsRecord,
		"url":         "https://" + fqdn,
		"deployed":    deploy,
	})
}

func (h *Handler) handleDokployDeployApp(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	appID, err := req.RequireString("application_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	_, _, dp, _ := h.resolve(ctx)
	if err := dp.DeployApplication(ctx, appID); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	return jsonResult(map[string]any{
		"application_id": appID,
		"status":         "deployment_triggered",
	})
}

func (h *Handler) handleCloudflareUpsertDNS(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	subdomain, err := req.RequireString("subdomain")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	if err := ValidateSubdomain(subdomain); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	proxied := req.GetBool("proxied", false)
	cfg, _, _, cf := h.resolve(ctx)
	fqdn := fmt.Sprintf("%s.%s", subdomain, cfg.CloudflareBaseDomain)

	record, err := cf.UpsertARecord(ctx, fqdn, cfg.ServerPublicIP, proxied)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	return jsonResult(record)
}

func (h *Handler) handleGitHubCreateWebhook(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	owner, err := req.RequireString("owner")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	repo, err := req.RequireString("repo")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	webhookURL, err := req.RequireString("webhook_url")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	secret := req.GetString("secret", "")
	eventsRaw := req.GetString("events", "push")
	var events []string
	for _, ev := range strings.Split(eventsRaw, ",") {
		if trimmed := strings.TrimSpace(ev); trimmed != "" {
			events = append(events, trimmed)
		}
	}

	_, gh, _, _ := h.resolve(ctx)
	hook, err := gh.CreateWebhook(ctx, owner, repo, webhookURL, secret, events)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonResult(hook)
}

func (h *Handler) handleDokployListProjects(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	_, _, dp, _ := h.resolve(ctx)
	projects, err := dp.ListProjects(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonResult(projects)
}

func (h *Handler) handleDokployGetApp(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	appID, err := req.RequireString("application_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	_, _, dp, _ := h.resolve(ctx)
	app, err := dp.GetApplication(ctx, appID)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonResult(app)
}

func (h *Handler) handleDokployConfigureApp(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	appID, err := req.RequireString("application_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	gitURL := req.GetString("git_url", "")
	owner := req.GetString("owner", "")
	repo := req.GetString("repo", "")
	githubID := req.GetString("github_id", "")
	branch := req.GetString("branch", "main")
	buildPath := req.GetString("build_path", "/")
	buildType := req.GetString("build_type", "dockerfile")
	dockerfile := req.GetString("dockerfile", "Dockerfile")
	dockerContextPath := req.GetString("docker_context_path", ".")

	_, _, dp, _ := h.resolve(ctx)
	if owner != "" && repo != "" {
		if githubID == "" {
			providers, err := dp.ListGitHubProviders(ctx)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if len(providers) == 0 {
				return mcp.NewToolResultError("no GitHub providers configured in Dokploy"), nil
			}
			githubID = providers[0].GitHubID
		}
		if err := dp.SaveGitHubProvider(ctx, appID, githubID, owner, repo, branch, buildPath); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
	} else if gitURL != "" {
		if err := dp.SaveGitProvider(ctx, appID, gitURL, branch, buildPath); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
	} else {
		return mcp.NewToolResultError("either owner+repo or git_url must be provided"), nil
	}

	if err := dp.SaveBuildType(ctx, appID, buildType, dockerfile, dockerContextPath); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	return jsonResult(map[string]any{
		"application_id":      appID,
		"git_url":             gitURL,
		"owner":               owner,
		"repo":                repo,
		"github_id":           githubID,
		"branch":              branch,
		"build_type":          buildType,
		"dockerfile":          dockerfile,
		"docker_context_path": dockerContextPath,
		"status":              "configured",
	})
}

func (h *Handler) handleDokployProvisionCompose(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	projectID, err := req.RequireString("project_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	name, err := req.RequireString("name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	subdomain, err := req.RequireString("subdomain")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	owner, err := req.RequireString("owner")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	repo, err := req.RequireString("repo")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	if err := ValidateSubdomain(subdomain); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	serviceName := req.GetString("service_name", "web")
	port := req.GetInt("port", 80)
	branch := req.GetString("branch", "main")
	composePath := req.GetString("compose_path", "./docker-compose.yml")
	proxied := req.GetBool("proxied", false)
	deploy := req.GetBool("deploy", true)

	cfg, _, dp, cf := h.resolve(ctx)
	appName := SanitizeSlug(name)
	comp, err := dp.CreateCompose(ctx, projectID, name, appName, "")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	providers, err := dp.ListGitHubProviders(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if len(providers) == 0 {
		return mcp.NewToolResultError("no GitHub providers configured in Dokploy"), nil
	}
	if err := dp.UpdateComposeGitHub(ctx, comp.ComposeID, providers[0].GitHubID, owner, repo, branch, composePath); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	fqdn := fmt.Sprintf("%s.%s", subdomain, cfg.CloudflareBaseDomain)
	dnsRecord, err := cf.UpsertARecord(ctx, fqdn, cfg.ServerPublicIP, proxied)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	dom, err := dp.CreateComposeDomain(ctx, comp.ComposeID, serviceName, fqdn, port, true)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	if deploy {
		if err := dp.DeployCompose(ctx, comp.ComposeID); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
	}

	return jsonResult(map[string]any{
		"compose":    comp,
		"dns_record": dnsRecord,
		"domain":     dom,
		"deployed":   deploy,
		"url":        "https://" + fqdn,
	})
}

func (h *Handler) handleDokployUpdateComposeEnv(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	composeID, err := req.RequireString("compose_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	env, err := req.RequireString("env")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	deploy := req.GetBool("deploy", true)

	_, _, dp, _ := h.resolve(ctx)
	if err := dp.UpdateComposeEnv(ctx, composeID, env); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if deploy {
		if err := dp.DeployCompose(ctx, composeID); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
	}
	return jsonResult(map[string]any{
		"compose_id": composeID,
		"deployed":   deploy,
		"status":     "env_updated",
	})
}

func (h *Handler) handleDokployDeleteApp(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	appID, err := req.RequireString("application_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	_, _, dp, _ := h.resolve(ctx)
	if err := dp.DeleteApplication(ctx, appID); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonResult(map[string]any{
		"application_id": appID,
		"status":         "deleted",
	})
}

func (h *Handler) handleDokployGetCompose(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	composeID, err := req.RequireString("compose_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	_, _, dp, _ := h.resolve(ctx)
	comp, err := dp.GetCompose(ctx, composeID)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonResult(comp)
}

func normalizeSubdomain(input, baseDomain string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	if baseDomain != "" {
		suffix := "." + strings.ToLower(strings.TrimSpace(baseDomain))
		s = strings.TrimSuffix(s, suffix)
	}
	if idx := strings.Index(s, "."); idx > 0 {
		s = s[:idx]
	}
	return SanitizeSlug(s)
}

func (h *Handler) handleDeployApplication(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	name, err := req.RequireString("name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	rawSubdomain, err := req.RequireString("subdomain")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	owner, err := req.RequireString("owner")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	repo, err := req.RequireString("repo")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	cfg, gh, dp, cf := h.resolve(ctx)

	subdomain := normalizeSubdomain(rawSubdomain, cfg.CloudflareBaseDomain)
	if !validDNSLabelRe.MatchString(subdomain) {
		return mcp.NewToolResultError(fmt.Sprintf("invalid subdomain %q", rawSubdomain)), nil
	}
	fqdn := subdomain + "." + cfg.CloudflareBaseDomain

	branch := strings.TrimSpace(req.GetString("branch", "main"))
	if branch == "" {
		branch = "main"
	}
	appType := strings.ToLower(strings.TrimSpace(req.GetString("app_type", "docker")))
	if appType == "" {
		appType = "docker"
	}
	if appType != "docker" && appType != "compose" {
		return mcp.NewToolResultError("app_type must be 'docker' or 'compose'"), nil
	}

	projectID := strings.TrimSpace(req.GetString("project_id", ""))
	if projectID == "" {
		projectName := strings.TrimSpace(req.GetString("project_name", name))
		projects, err := dp.ListProjects(ctx)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("list dokploy projects: %v", err)), nil
		}
		for _, p := range projects {
			if strings.EqualFold(p.Name, projectName) {
				projectID = p.ProjectID
				break
			}
		}
		if projectID == "" {
			proj, err := dp.CreateProject(ctx, projectName, "Provisioned by wst-dokploy-mcp")
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("create dokploy project: %v", err)), nil
			}
			projectID = proj.ProjectID
		}
	}

	proxied := req.GetBool("proxied", false)
	setupWebhook := req.GetBool("setup_webhook", true)
	shouldDeploy := req.GetBool("deploy", true)
	envContent := req.GetString("env", "")
	appSlug := SanitizeSlug(name)

	dnsRecord, err := cf.UpsertARecord(ctx, fqdn, cfg.ServerPublicIP, proxied)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("cloudflare dns: %v", err)), nil
	}

	providers, err := dp.ListGitHubProviders(ctx)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("list github providers: %v", err)), nil
	}
	if len(providers) == 0 {
		return mcp.NewToolResultError("no GitHub App provider configured in Dokploy"), nil
	}
	githubID := providers[0].GitHubID

	result := map[string]any{
		"project_id": projectID,
		"app_type":   appType,
		"branch":     branch,
		"fqdn":       fqdn,
		"url":        "https://" + fqdn,
		"dns_record": dnsRecord,
	}

	var webhookURL string

	if appType == "compose" {
		port := req.GetInt("port", 80)
		serviceName := req.GetString("service_name", "web")
		composePath := req.GetString("compose_path", "./docker-compose.yml")

		comp, err := dp.CreateCompose(ctx, projectID, name, appSlug, "")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("create compose: %v", err)), nil
		}
		if err := dp.UpdateComposeGitHub(ctx, comp.ComposeID, githubID, owner, repo, branch, composePath); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("configure compose github: %v", err)), nil
		}
		if envContent != "" {
			if err := dp.UpdateComposeEnv(ctx, comp.ComposeID, envContent); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("update compose env: %v", err)), nil
			}
		}
		dom, err := dp.CreateComposeDomain(ctx, comp.ComposeID, serviceName, fqdn, port, true)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("create compose domain: %v", err)), nil
		}

		compDetails, err := dp.GetCompose(ctx, comp.ComposeID)
		if err == nil {
			if rt, ok := compDetails["refreshToken"].(string); ok && rt != "" {
				webhookURL = dp.BuildWebhookURL(rt)
			}
		}

		if shouldDeploy {
			if err := dp.DeployCompose(ctx, comp.ComposeID); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("deploy compose: %v", err)), nil
			}
		}
		result["compose_id"] = comp.ComposeID
		result["domain"] = dom
	} else {
		port := req.GetInt("port", 3000)
		dockerfile := req.GetString("dockerfile", "Dockerfile")

		app, err := dp.CreateApplication(ctx, projectID, name, appSlug, "")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("create application: %v", err)), nil
		}
		if err := dp.SaveGitHubProvider(ctx, app.ApplicationID, githubID, owner, repo, branch, "/"); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("configure application github: %v", err)), nil
		}
		if err := dp.SaveBuildType(ctx, app.ApplicationID, "dockerfile", dockerfile, "."); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("configure build type: %v", err)), nil
		}
		if envContent != "" {
			if err := dp.SaveApplicationEnv(ctx, app.ApplicationID, envContent); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("save application env: %v", err)), nil
			}
		}
		dom, err := dp.CreateDomain(ctx, app.ApplicationID, fqdn, port, true)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("create application domain: %v", err)), nil
		}

		appDetails, err := dp.GetApplication(ctx, app.ApplicationID)
		if err == nil {
			if appDetails.WebhookURL != "" {
				webhookURL = appDetails.WebhookURL
			} else if appDetails.RefreshToken != "" {
				webhookURL = dp.BuildWebhookURL(appDetails.RefreshToken)
			}
		}

		if shouldDeploy {
			if err := dp.DeployApplication(ctx, app.ApplicationID); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("deploy application: %v", err)), nil
			}
		}
		result["application_id"] = app.ApplicationID
		result["domain"] = dom
	}

	if setupWebhook && webhookURL != "" {
		hook, err := gh.CreateWebhook(ctx, owner, repo, webhookURL, "", []string{"push"})
		if err != nil {
			result["webhook_error"] = err.Error()
		} else {
			result["webhook"] = hook
		}
	}
	result["webhook_url"] = webhookURL
	result["deployed"] = shouldDeploy

	return jsonResult(result)
}

func (h *Handler) handleDeployAppPrompt(_ context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	domain := req.Params.Arguments["domain"]
	branch := req.Params.Arguments["branch"]
	if branch == "" {
		branch = "main"
	}
	appType := req.Params.Arguments["app_type"]
	if appType == "" {
		appType = "docker"
	}

	instructions := fmt.Sprintf(
		"Deploy this application using wst-dokploy-mcp:\n"+
			"1. Ensure all local changes are committed and pushed to branch %q on GitHub.\n"+
			"2. Call the `deploy_application` MCP tool with:\n"+
			"   - subdomain: %q\n"+
			"   - branch: %q\n"+
			"   - app_type: %q\n"+
			"   - setup_webhook: true (so any push to %q triggers a new deploy)\n"+
			"   - deploy: true\n"+
			"   - env: include any required environment variables.\n"+
			"3. Report the live HTTPS URL and webhook status.",
		branch, domain, branch, appType, branch,
	)

	return mcp.NewGetPromptResult(
		"Deploy application via Dokploy, Cloudflare DNS, and GitHub Webhook",
		[]mcp.PromptMessage{
			mcp.NewPromptMessage(mcp.RoleUser, mcp.NewTextContent(instructions)),
		},
	), nil
}

func jsonResult(v any) (*mcp.CallToolResult, error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to encode result: %v", err)), nil
	}
	return mcp.NewToolResultText(string(raw)), nil
}
