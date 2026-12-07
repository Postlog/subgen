// Command subctl is the subgen CLI utility: it inspects the fleet and renders
// subscriptions to stdout (debugging). It reads the same .env + store as the
// service but does not serve HTTP.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/postlog/subgen/internal/clients/xui"
	"github.com/postlog/subgen/internal/config"
	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo/render"
	"github.com/postlog/subgen/internal/repository"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/nodes"
	oauthRepo "github.com/postlog/subgen/internal/repository/oauth"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/internal/service/fleet"
	oauthService "github.com/postlog/subgen/internal/service/oauth"
	"github.com/postlog/subgen/internal/service/xuipanel"
	"github.com/postlog/subgen/internal/token"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	envFile := flag.String("env", ".env", "path to .env file (KEY=VALUE); the process environment takes precedence")
	dumpFleet := flag.Bool("dump-fleet", false, "fetch the fleet, print subId/token/proxies, and exit")
	printSub := flag.String("print", "", "render the config for a given subId to stdout and exit")
	mcpSessions := flag.Bool("mcp-sessions", false, "list active MCP OAuth 2.1 sessions and exit")
	revokeMCPSession := flag.String("revoke-mcp-session", "", "revoke an MCP OAuth session by family_id, or 'all' to revoke every session")

	flag.Parse()

	if !*dumpFleet && *printSub == "" && !*mcpSessions && *revokeMCPSession == "" {
		return errors.New("nothing to do: pass -dump-fleet, -print <subId>, -mcp-sessions, or -revoke-mcp-session <family_id|all>")
	}

	cfg, err := config.Load(*envFile)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := repository.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}

	defer db.Close()

	if *mcpSessions || *revokeMCPSession != "" {
		return handleMCPSessions(ctx, cfg, oauthRepo.New(db), *mcpSessions, *revokeMCPSession)
	}

	nodesRepo := nodes.New(db)
	routingRepo := routing.New(db)
	usersRepo := users.New(db, cfg.Secret)
	configsRepo := configs.New(db, routingRepo)

	fleets := fleet.New(xuipanel.New(xui.New()), nodesRepo, usersRepo)
	if *printSub != "" {
		return printOne(ctx, cfg, usersRepo, configsRepo, routingRepo, fleets, *printSub)
	}

	fl, err := fleets.Fleet(ctx)
	if err != nil {
		return fmt.Errorf("fetch fleet: %w", err)
	}

	base := strings.TrimRight(cfg.PublicBase, "/")

	for _, id := range fl.SubIDs() {
		sub := fl.Sub(id)
		tok := token.Make(cfg.Secret, id)
		fmt.Printf("subId=%s emails=%v proxies=%d\n", id, sub.Emails, len(sub.Proxies))

		if base != "" {
			fmt.Printf("    url: %s/sub/mihomo/%s\n", base, tok)
		}

		for _, p := range sub.Proxies {
			switch {
			case p.Hysteria2 != nil:
				fmt.Printf("    - %-18s %s:%d hysteria2\n", p.Name, p.Hysteria2.Server, p.Hysteria2.Port)
			case p.VLESS != nil:
				fmt.Printf("    - %-18s %s:%d vless %s/%s\n", p.Name, p.VLESS.Server, p.VLESS.Port, p.VLESS.Network, p.VLESS.Security)
			}
		}
	}

	return nil
}

// printOne renders one subscriber's config to stdout, resolving the user's custom
// mihomo config when present (else the base) — mirroring the /sub handler.
func printOne(ctx context.Context, cfg config.Config, usersRepo *users.Repository, configsRepo *configs.Repository, routingRepo *routing.Repository, fleets *fleet.Service, subID string) error {
	userID, err := usersRepo.IDBySubID(ctx, subID)
	if err != nil {
		return fmt.Errorf("users.IDBySubID: %w", err)
	}

	sub, _, err := fleets.Subscriber(ctx, entity.User{ID: userID, SubID: subID})
	if err != nil {
		return fmt.Errorf("fleets.Subscriber: %w", err)
	}

	configID, err := resolveConfigID(ctx, configsRepo, userID)
	if err != nil {
		return fmt.Errorf("config scope: %w", err)
	}

	opts, err := renderOptions(ctx, cfg, routingRepo, configID, subID)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	out, err := render.Render(sub, opts)
	if err != nil {
		return fmt.Errorf("render: %w", err)
	}

	_, _ = os.Stdout.Write(out)

	return nil
}

// resolveConfigID maps a subId to its render config id (custom config when present,
// else base, else 0 for an empty config).
func resolveConfigID(ctx context.Context, configsRepo *configs.Repository, userID int64) (int64, error) {
	if id, ok, err := configsRepo.UserConfigID(ctx, userID, entity.ConfigKindMihomo); err != nil {
		return 0, err
	} else if ok {
		return id, nil
	}

	if id, ok, err := configsRepo.BaseConfigID(ctx, entity.ConfigKindMihomo); err != nil {
		return 0, err
	} else if ok {
		return id, nil
	}

	return 0, nil
}

func renderOptions(ctx context.Context, cfg config.Config, routingRepo *routing.Repository, configID int64, subID string) (render.Options, error) {
	rules, err := routingRepo.Rules(ctx, configID)
	if err != nil {
		return render.Options{}, err
	}

	groups, err := routingRepo.ProxyGroups(ctx, configID)
	if err != nil {
		return render.Options{}, err
	}

	provs, err := routingRepo.RuleProviders(ctx, configID)
	if err != nil {
		return render.Options{}, err
	}

	base, err := routingRepo.Setting(ctx, configID, "base_yaml")
	if err != nil {
		return render.Options{}, err
	}

	aliases, err := routingRepo.InboundAliases(ctx, configID)
	if err != nil {
		return render.Options{}, err
	}

	profile, err := routingRepo.Profile(ctx, configID)
	if err != nil {
		return render.Options{}, err
	}

	return render.Options{
		BlockUnsupportedUDP: profile.BlockUnsupportedUDP,
		InboundAliases:      aliases,
		ConfigID:            configID,
		BaseYAML:            base,
		Rules:               rules,
		Groups:              groups,
		Providers:           provs,
		PublicBase:          cfg.PublicBase,
		Token:               token.Make(cfg.Secret, subID),
	}, nil
}

func handleMCPSessions(ctx context.Context, cfg config.Config, repo *oauthRepo.Repository, list bool, revokeTarget string) error {
	signingSecret := cfg.MCPOAuthSecret
	if signingSecret == "" {
		signingSecret = cfg.Secret
	}

	svc, err := oauthService.New(repo, oauthService.Params{
		PublicBase:    cfg.PublicBase,
		SigningSecret: signingSecret,
		AdminUser:     cfg.AdminUser,
		AdminPassword: cfg.AdminPassword,
		MaxScope:      entity.MCPScope(cfg.MCPMaxScope),
	})
	if err != nil {
		return fmt.Errorf("oauth service: %w", err)
	}

	if revokeTarget != "" {
		if revokeTarget == "all" {
			n, err := svc.RevokeAllSessions(ctx)
			if err != nil {
				return fmt.Errorf("revoke all sessions: %w", err)
			}

			fmt.Printf("revoked all MCP OAuth sessions (%d token rows updated)\n", n)

			return nil
		}

		if err := svc.RevokeSession(ctx, revokeTarget); err != nil {
			return fmt.Errorf("revoke session %s: %w", revokeTarget, err)
		}

		fmt.Printf("revoked MCP OAuth session %s\n", revokeTarget)

		return nil
	}

	if list {
		sessions, err := svc.ListSessions(ctx)
		if err != nil {
			return fmt.Errorf("list sessions: %w", err)
		}

		if len(sessions) == 0 {
			fmt.Println("no active MCP OAuth sessions")
			return nil
		}

		for _, s := range sessions {
			fmt.Printf("family_id=%s client_id=%s client_name=%q scope=%q created=%s expires=%s family_expires=%s\n",
				s.FamilyID, s.ClientID, s.ClientName, s.Scope,
				time.Unix(s.CreatedAt, 0).UTC().Format(time.RFC3339),
				time.Unix(s.ExpiresAt, 0).UTC().Format(time.RFC3339),
				time.Unix(s.FamilyExpiresAt, 0).UTC().Format(time.RFC3339),
			)
		}
	}

	return nil
}
