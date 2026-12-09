// Command service runs subgen: it serves per-client mihomo (Clash.Meta)
// subscription configs and a small admin panel. Bootstrap settings (listener,
// TLS, secret, admin creds, db path) come from the environment / a local .env
// file; operational config (nodes, rules, rule-providers, base YAML) lives in
// SQLite and is edited via the admin panel.
//
// This file is the composition root: it loads config, opens the repositories,
// constructs the clients/services/handlers and wires the HTTP router (the ogen server
// + a static-asset handler alongside it).
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/postlog/subgen/internal/cert"
	"github.com/postlog/subgen/internal/clients/xui"
	"github.com/postlog/subgen/internal/config"
	"github.com/postlog/subgen/internal/entity"
	adminShellHandler "github.com/postlog/subgen/internal/handlers/admin_shell"
	"github.com/postlog/subgen/internal/handlers/api"
	configCustomsHandler "github.com/postlog/subgen/internal/handlers/config_customs"
	configGetHandler "github.com/postlog/subgen/internal/handlers/config_get"
	configSaveHandler "github.com/postlog/subgen/internal/handlers/config_save"
	configSchemaHandler "github.com/postlog/subgen/internal/handlers/config_schema"
	configValidateHandler "github.com/postlog/subgen/internal/handlers/config_validate"
	customCreateHandler "github.com/postlog/subgen/internal/handlers/custom_create"
	customDeleteHandler "github.com/postlog/subgen/internal/handlers/custom_delete"
	deviceNameDeleteHandler "github.com/postlog/subgen/internal/handlers/device_name_delete"
	deviceNameSaveHandler "github.com/postlog/subgen/internal/handlers/device_name_save"
	deviceNamesGetHandler "github.com/postlog/subgen/internal/handlers/device_names_get"
	"github.com/postlog/subgen/internal/handlers/healthz"
	"github.com/postlog/subgen/internal/handlers/login"
	"github.com/postlog/subgen/internal/handlers/logout"
	mcpSessionRevokeHandler "github.com/postlog/subgen/internal/handlers/mcp_session_revoke"
	mcpSessionsGetHandler "github.com/postlog/subgen/internal/handlers/mcp_sessions_get"
	nodeDeleteHandler "github.com/postlog/subgen/internal/handlers/node_delete"
	nodeImportVlessHandler "github.com/postlog/subgen/internal/handlers/node_import_vless"
	nodeSaveHandler "github.com/postlog/subgen/internal/handlers/node_save"
	nodesGetHandler "github.com/postlog/subgen/internal/handlers/nodes_get"
	providerCheckHandler "github.com/postlog/subgen/internal/handlers/provider_check"
	proxiesGetHandler "github.com/postlog/subgen/internal/handlers/proxies_get"
	proxyDeleteHandler "github.com/postlog/subgen/internal/handlers/proxy_delete"
	proxyPasswordHandler "github.com/postlog/subgen/internal/handlers/proxy_password"
	proxyProbeHandler "github.com/postlog/subgen/internal/handlers/proxy_probe"
	proxySaveHandler "github.com/postlog/subgen/internal/handlers/proxy_save"
	"github.com/postlog/subgen/internal/handlers/rules"
	"github.com/postlog/subgen/internal/handlers/sub"
	userCreateHandler "github.com/postlog/subgen/internal/handlers/user_create"
	userDeleteHandler "github.com/postlog/subgen/internal/handlers/user_delete"
	userEditHandler "github.com/postlog/subgen/internal/handlers/user_edit"
	userRecreateHandler "github.com/postlog/subgen/internal/handlers/user_recreate"
	userSubscriptionClientDeleteHandler "github.com/postlog/subgen/internal/handlers/user_subscription_client_delete"
	userSubscriptionClientsHandler "github.com/postlog/subgen/internal/handlers/user_subscription_clients"
	userSubscriptionClientsClearHandler "github.com/postlog/subgen/internal/handlers/user_subscription_clients_clear"
	usersGetHandler "github.com/postlog/subgen/internal/handlers/users_get"
	usersLiveHandler "github.com/postlog/subgen/internal/handlers/users_live"
	"github.com/postlog/subgen/internal/handlers/web"
	"github.com/postlog/subgen/internal/mcp/oauthhttp"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	mcpmihomo "github.com/postlog/subgen/internal/mcp/tools/mihomo"
	mcpmirrors "github.com/postlog/subgen/internal/mcp/tools/mirrors"
	mcpnodes "github.com/postlog/subgen/internal/mcp/tools/nodes"
	mcpproxies "github.com/postlog/subgen/internal/mcp/tools/proxies"
	mcpsubs "github.com/postlog/subgen/internal/mcp/tools/subscriptions"
	mcpsystem "github.com/postlog/subgen/internal/mcp/tools/system"
	mcpusers "github.com/postlog/subgen/internal/mcp/tools/users"
	"github.com/postlog/subgen/internal/oas"
	"github.com/postlog/subgen/internal/repository"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/nodes"
	oauthRepo "github.com/postlog/subgen/internal/repository/oauth"
	"github.com/postlog/subgen/internal/repository/proxies"
	"github.com/postlog/subgen/internal/repository/routing"
	statusRepo "github.com/postlog/subgen/internal/repository/status"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/internal/service/fleet"
	"github.com/postlog/subgen/internal/service/mihomocfg"
	nodesService "github.com/postlog/subgen/internal/service/nodes"
	oauthService "github.com/postlog/subgen/internal/service/oauth"
	proxiesService "github.com/postlog/subgen/internal/service/proxies"
	"github.com/postlog/subgen/internal/service/ruleset"
	"github.com/postlog/subgen/internal/service/sublinks"
	"github.com/postlog/subgen/internal/service/substatus"
	"github.com/postlog/subgen/internal/service/xuipanel"
	userUseCase "github.com/postlog/subgen/internal/usecase/users"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	envFile := flag.String("env", ".env", "path to .env file (KEY=VALUE); the process environment takes precedence")

	flag.Parse()

	cfg, err := config.Load(*envFile)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := repository.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer db.Close()

	usersRepo := users.New(db, cfg.Secret)
	nodesRepo := nodes.New(db)
	proxiesRepo := proxies.New(db)
	routingRepo := routing.New(db)
	configsRepo := configs.New(db, routingRepo)
	oauthStore := oauthRepo.New(db)
	statusStore := statusRepo.New(db)

	signingSecret := cfg.MCPOAuthSecret
	if signingSecret == "" {
		signingSecret = cfg.Secret
	}

	oauthSvc, err := oauthService.New(oauthStore, oauthService.Params{
		PublicBase:      cfg.PublicBase,
		SigningSecret:   signingSecret,
		AdminUser:       cfg.AdminUser,
		AdminPassword:   cfg.AdminPassword,
		StaticToken:     cfg.MCPToken,
		MaxScope:        entity.MCPScope(cfg.MCPMaxScope),
		DCREnabled:      cfg.MCPDCREnabled,
		PreClientID:     cfg.MCPOAuthClientID,
		PreClientSecret: cfg.MCPOAuthClientSecret,
		PreRedirectURIs: cfg.MCPOAuthRedirectURIs,
	})
	if err != nil {
		return fmt.Errorf("oauth: %w", err)
	}

	if err := oauthSvc.EnsurePreRegistered(ctx); err != nil {
		return fmt.Errorf("oauth pre-registered client: %w", err)
	}

	// Wiring: clients → services → handlers (data flows bottom-up).
	panels := xuipanel.New(xui.New())
	fleetSvc := fleet.New(panels, nodesRepo, usersRepo)
	userOps := userUseCase.New(usersRepo, nodesRepo, panels, fleetSvc)
	proxiesSvc := proxiesService.New(proxiesRepo, fleetSvc)

	var (
		mirror  *ruleset.Mirror
		checker *ruleset.Checker
	)

	if cfg.AllowPrivateRulesets {
		mirror = ruleset.NewWithClient(routingRepo, proxiesRepo, cfg.MirrorDir(), ruleset.NewUnsafeHTTPClient(30*time.Second))
		checker = ruleset.NewCheckerWithClient(ruleset.NewUnsafeHTTPClient(15 * time.Second))
	} else {
		mirror = ruleset.New(routingRepo, proxiesRepo, cfg.MirrorDir())
		checker = ruleset.NewChecker()
	}

	mihomoSvc := mihomocfg.New(configsRepo, routingRepo, usersRepo, nodesRepo)

	router, err := buildRouter(cfg, usersRepo, nodesRepo, routingRepo, configsRepo, statusStore, oauthSvc, panels, fleetSvc, userOps, mirror, checker, mihomoSvc, nodesService.New(nodesRepo, panels, fleetSvc, proxiesRepo), proxiesSvc)
	if err != nil {
		return fmt.Errorf("router: %w", err)
	}

	if cfg.MCPEnabled {
		go runOAuthGC(ctx, oauthSvc)
	}

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	serveErr := make(chan error, 1)

	go func() { serveErr <- serve(cfg, srv) }()

	select {
	case <-ctx.Done():
		slog.Info("shutting down")
	case err := <-serveErr:
		return err
	}

	shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_ = srv.Shutdown(shCtx)

	return nil
}

// serve starts the HTTP(S) listener and blocks until it stops; a clean shutdown
// (http.ErrServerClosed) returns nil.
func serve(cfg config.Config, srv *http.Server) error {
	if cfg.TLSEnabled() {
		certs, err := cert.NewReloader(cfg.TLSCert, cfg.TLSKey)
		if err != nil {
			return fmt.Errorf("tls: %w", err)
		}

		srv.TLSConfig = &tls.Config{GetCertificate: certs.GetCertificate, MinVersion: tls.VersionTLS12}

		slog.Info("subgen listening", "addr", cfg.Listen, "tls", true)

		if err := srv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			return fmt.Errorf("serve: %w", err)
		}

		return nil
	}

	slog.Info("subgen listening", "addr", cfg.Listen, "tls", false)

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

// buildRouter wires the HTTP handler. Every typed route — the API, the subscription /
// rules endpoints, and the browser pages (login page + SPA shell) — is owned by the
// ogen-generated server, whose router multiplexes them from the OpenAPI spec; it is the
// root handler. The only thing mounted alongside it is the static-asset tree
// (/admin/static/*), a plain filesystem handler — not a typed API — as ogen's
// static-router guidance recommends. No third-party mux.
func buildRouter(cfg config.Config, usersRepo *users.Repository, nodesRepo *nodes.Repository, routingRepo *routing.Repository, configsRepo *configs.Repository, statusStore *statusRepo.Repository, oauthSvc *oauthService.Service, panels *xuipanel.Service, fleetSvc *fleet.Service, userOps *userUseCase.UseCase, mirror *ruleset.Mirror, checker *ruleset.Checker, mihomoSvc *mihomocfg.Service, nodesSvc *nodesService.Service, proxiesSvc *proxiesService.Service) (http.Handler, error) {
	// Per-engine subscription renderers, keyed by config kind. Adding an engine = a
	// new engineRenderer + one entry here; the route and handler don't change.
	renderers := map[entity.ConfigKind]sub.EngineRenderer{
		entity.ConfigKindMihomo: sub.NewMihomoRenderer(routingRepo, cfg.PublicBase),
	}

	sess := web.NewSession(cfg.Secret)

	// Subscription-link catalog (raw sub URLs + app deeplinks) for the users list; it
	// resolves each user's effective profile title for the deeplink name.
	subLinksSvc := sublinks.New(cfg.Secret, cfg.PublicBase, routingRepo)
	subStatusSvc := substatus.New(usersRepo, nodesRepo, routingRepo, cfg.Secret, cfg.PublicBase)

	// The login handler serves both the sign-in action (POST /admin/api/login) and the
	// login PAGE (GET /admin/login).
	loginHandler := login.New(sess, cfg.AdminUser, cfg.AdminPassword, cfg.StaticDir)

	// The ogen server (api composite) — forwards every operation to its per-action
	// handler, with the admin session cookie + idiomatic errors handled inside.
	composite := api.New(sess, api.Handlers{
		Healthz: healthz.New(),
		Sub: sub.New(
			usersRepo, fleetSvc, renderers,
		),
		Rules:      rules.New(mirror),
		Login:      loginHandler,
		Logout:     logout.New(sess),
		AdminShell: adminShellHandler.New(sess, cfg.StaticDir),

		DeviceNamesGet:               deviceNamesGetHandler.New(usersRepo),
		DeviceNameDelete:             deviceNameDeleteHandler.New(usersRepo),
		DeviceNameSave:               deviceNameSaveHandler.New(userOps),
		UserSubscriptionClientDelete: userSubscriptionClientDeleteHandler.New(usersRepo),
		UserSubscriptionClientsClear: userSubscriptionClientsClearHandler.New(usersRepo),
		UserSubscriptionClients:      userSubscriptionClientsHandler.New(subStatusSvc),
		UsersGet:                     usersGetHandler.New(usersRepo, subLinksSvc, subStatusSvc),
		UsersLive:                    usersLiveHandler.New(usersRepo, fleetSvc),
		UserCreate:                   userCreateHandler.New(userOps),
		UserEdit:                     userEditHandler.New(userOps),
		UserDelete:                   userDeleteHandler.New(userOps),
		UserRecreate:                 userRecreateHandler.New(userOps),
		NodesGet:                     nodesGetHandler.New(nodesRepo),
		NodeSave:                     nodeSaveHandler.New(nodesSvc),
		NodeImportVless:              nodeImportVlessHandler.New(nodesSvc),
		NodeDelete:                   nodeDeleteHandler.New(nodesSvc),
		ProxiesGet:                   proxiesGetHandler.New(proxiesSvc, nodesRepo),
		ProxySave:                    proxySaveHandler.New(proxiesSvc),
		ProxyDelete:                  proxyDeleteHandler.New(proxiesSvc),
		ProxyTest:                    proxyProbeHandler.New(proxiesSvc),
		ProxyPassword:                proxyPasswordHandler.New(proxiesSvc),

		ConfigGet:        configGetHandler.New(routingRepo, usersRepo),
		ConfigSchema:     configSchemaHandler.New(),
		ConfigCustoms:    configCustomsHandler.New(configsRepo, usersRepo),
		ConfigSave:       configSaveHandler.New(configsRepo, routingRepo),
		ConfigValidate:   configValidateHandler.New(mihomoSvc),
		CustomCreate:     customCreateHandler.New(configsRepo),
		CustomDelete:     customDeleteHandler.New(configsRepo),
		ProviderCheck:    providerCheckHandler.New(checker, proxiesSvc),
		McpSessionsGet:   mcpSessionsGetHandler.New(oauthSvc),
		McpSessionRevoke: mcpSessionRevokeHandler.New(oauthSvc),
	})

	oasSrv, err := oas.NewServer(composite, composite, oas.WithErrorHandler(composite.ErrorHandler))
	if err != nil {
		return nil, fmt.Errorf("oas server: %w", err)
	}

	// The ogen server is the root handler; static assets (/admin/static/*) and the
	// optional MCP + OAuth 2.1 endpoints are mounted alongside it on the stdlib mux.
	mux := http.NewServeMux()
	mux.Handle("/admin/static/", web.StaticHandler(cfg.StaticDir))

	if cfg.MCPEnabled {
		supportedKinds := make([]string, 0, len(renderers))
		for k := range renderers {
			supportedKinds = append(supportedKinds, string(k))
		}

		mcpSrv := mcpserver.NewServer("1.0.0")
		mcpsystem.New(statusStore, cfg.PublicBase, cfg.TLSEnabled(), supportedKinds).Register(mcpSrv)
		mcpnodes.New(nodesRepo, nodesSvc, panels).Register(mcpSrv)
		mcpusers.New(usersRepo, userOps, subLinksSvc, fleetSvc, subStatusSvc).Register(mcpSrv)
		mcpsubs.New(usersRepo, userOps, fleetSvc, routingRepo, subStatusSvc, cfg.Secret, cfg.PublicBase).Register(mcpSrv)
		mcpmihomo.New(mihomoSvc).Register(mcpSrv)
		mcpmirrors.New(mirror, checker, proxiesSvc, cfg.PublicBase).Register(mcpSrv)
		mcpproxies.New(proxiesSvc, nodesRepo).Register(mcpSrv)

		oauthhttp.New(oauthSvc, cfg.TrustedProxies).RegisterRoutes(mux)
		mux.Handle("/mcp", mcpserver.NewHTTPHandler(mcpSrv, mcpserver.HTTPParams{
			PublicBase:     cfg.PublicBase,
			AllowedOrigins: cfg.MCPAllowedOrigins,
			Verifier:       oauthSvc.VerifyBearer,
		}))

		slog.Info("mcp server enabled", "resource", oauthSvc.ResourceURI(), "max_scope", cfg.MCPMaxScope, "dcr", cfg.MCPDCREnabled)
	}

	mux.Handle("/", oasSrv)

	return mux, nil
}

func runOAuthGC(ctx context.Context, svc *oauthService.Service) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			gcCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := svc.GC(gcCtx); err != nil {
				slog.Warn("oauth gc: failed", "err", err)
			}

			cancel()
		}
	}
}
