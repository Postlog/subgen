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
	customCreateHandler "github.com/postlog/subgen/internal/handlers/custom_create"
	customDeleteHandler "github.com/postlog/subgen/internal/handlers/custom_delete"
	deviceNameDeleteHandler "github.com/postlog/subgen/internal/handlers/device_name_delete"
	deviceNameSaveHandler "github.com/postlog/subgen/internal/handlers/device_name_save"
	deviceNamesGetHandler "github.com/postlog/subgen/internal/handlers/device_names_get"
	"github.com/postlog/subgen/internal/handlers/healthz"
	"github.com/postlog/subgen/internal/handlers/login"
	"github.com/postlog/subgen/internal/handlers/logout"
	nodeDeleteHandler "github.com/postlog/subgen/internal/handlers/node_delete"
	nodeImportVlessHandler "github.com/postlog/subgen/internal/handlers/node_import_vless"
	nodeSaveHandler "github.com/postlog/subgen/internal/handlers/node_save"
	nodesGetHandler "github.com/postlog/subgen/internal/handlers/nodes_get"
	providerCheckHandler "github.com/postlog/subgen/internal/handlers/provider_check"
	proxiesGetHandler "github.com/postlog/subgen/internal/handlers/proxies_get"
	proxyDeleteHandler "github.com/postlog/subgen/internal/handlers/proxy_delete"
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
	"github.com/postlog/subgen/internal/oas"
	"github.com/postlog/subgen/internal/repository"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/proxies"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/internal/service/fleet"
	nodesService "github.com/postlog/subgen/internal/service/nodes"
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

	// Wiring: clients → services → handlers (data flows bottom-up).
	panels := xuipanel.New(xui.New())
	fleetSvc := fleet.New(panels, nodesRepo, usersRepo)
	userOps := userUseCase.New(usersRepo, nodesRepo, panels, fleetSvc)
	proxiesSvc := proxiesService.New(proxiesRepo, fleetSvc)

	mirror := ruleset.New(routingRepo, proxiesRepo, cfg.MirrorDir())

	router, err := buildRouter(cfg, usersRepo, nodesRepo, proxiesRepo, routingRepo, configsRepo, fleetSvc, userOps, mirror, nodesService.New(nodesRepo, panels, fleetSvc, proxiesRepo), proxiesSvc)
	if err != nil {
		return fmt.Errorf("router: %w", err)
	}

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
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
func buildRouter(cfg config.Config, usersRepo *users.Repository, nodesRepo *nodes.Repository, proxiesRepo *proxies.Repository, routingRepo *routing.Repository, configsRepo *configs.Repository, fleetSvc *fleet.Service, userOps *userUseCase.UseCase, mirror *ruleset.Mirror, nodesSvc *nodesService.Service, proxiesSvc *proxiesService.Service) (http.Handler, error) {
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

		ConfigGet:     configGetHandler.New(routingRepo, usersRepo),
		ConfigSchema:  configSchemaHandler.New(),
		ConfigCustoms: configCustomsHandler.New(configsRepo, usersRepo),
		ConfigSave:    configSaveHandler.New(configsRepo, routingRepo),
		CustomCreate:  customCreateHandler.New(configsRepo),
		CustomDelete:  customDeleteHandler.New(configsRepo),
		ProviderCheck: providerCheckHandler.New(ruleset.NewChecker(), proxiesRepo),
	})

	oasSrv, err := oas.NewServer(composite, composite, oas.WithErrorHandler(composite.ErrorHandler))
	if err != nil {
		return nil, fmt.Errorf("oas server: %w", err)
	}

	// The ogen server is the root handler; the static assets are the one route served
	// outside it (http.ServeMux picks the longest prefix, so /admin/static/* goes to the
	// filesystem handler and everything else to ogen).
	mux := http.NewServeMux()
	mux.Handle("/admin/static/", web.StaticHandler(cfg.StaticDir))
	mux.Handle("/", oasSrv)

	return mux, nil
}
