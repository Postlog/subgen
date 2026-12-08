package render

import (
	"log/slog"

	"github.com/postlog/subgen/internal/mihomo"
)

// buildGroups renders the operator-defined proxy-groups for one subscriber and the
// server-filtered per-group proxy-providers backing any group that contains inbound
// members. Built-in policies and group references stay inline under proxies: (wrapping
// any aliased static member in a hidden selector); inbound members are pulled via use:
// with no client-side filter regex so adding, renaming, aliasing, or reordering inbounds
// updates live without a profile reload. When a group mixes static proxies: and use:,
// exclude-filter hides the provider's empty-state sentinel without stripping built-in DIRECT.
func buildGroups(groups []mihomo.ProxyGroup, res entityNameResolver, o Options, takenProviderKeys map[string]bool) ([]map[string]any, map[string]any) {
	out := make([]map[string]any, 0, len(groups))
	providers := map[string]any{}

	var hidden []map[string]any

	for _, g := range groups {
		var (
			static           []string
			hasInbound       bool
			explicitDefault  string
			autoFirstInbound string
		)

		for _, m := range g.Members {
			if m.Kind == mihomo.PolicyInbound {
				hasInbound = true

				if g.Type == mihomo.GroupSelect {
					if name, ok := res.resolve(m); ok {
						if m.Alias != "" {
							name = m.Alias
						}

						if m.Default {
							explicitDefault = name
						}

						// In mixed select groups, Mihomo places static proxies: before use: providers.
						// Remember the first subscriber-available inbound before any static member so
						// default-selected preserves operator order when no explicit default is set.
						if autoFirstInbound == "" && len(static) == 0 {
							autoFirstInbound = name
						}
					}
				}

				continue
			}

			name, ok := res.resolve(m)
			if !ok {
				slog.Error("render: group member did not resolve", "subID", res.subID, "group", g.Name, "kind", string(m.Kind))
				continue
			}

			if m.Alias != "" {
				hidden = append(hidden, map[string]any{
					"name": m.Alias, "type": mihomo.GroupSelect.String(), "hidden": true, "proxies": []string{name},
				})
				name = m.Alias
			}

			if g.Type == mihomo.GroupSelect && m.Default {
				explicitDefault = name
			}

			static = append(static, name)
		}

		gm := map[string]any{
			"name": g.Name,
			"type": g.Type.String(),
		}

		if hasInbound {
			provKey := allocProviderKey("group-"+g.Name, takenProviderKeys)
			providers[provKey] = proxyProviderEntry(groupProviderURL(o, g.Name), o.ProxiesInterval, groupProviderHealthCheck(g))
			gm["use"] = []string{provKey}

			if len(static) > 0 {
				gm["proxies"] = static
				gm["exclude-filter"] = emptyProxyExcludeFilter
			}
		} else {
			if len(static) == 0 {
				static = []string{"DIRECT"}
			}

			gm["proxies"] = static
		}

		if g.Type == mihomo.GroupSelect {
			switch {
			case explicitDefault != "":
				gm["default-selected"] = explicitDefault
			case hasInbound && len(static) > 0 && autoFirstInbound != "":
				gm["default-selected"] = autoFirstInbound
			}
		}

		if g.Type.UsesHealthCheck() {
			if g.URL != "" {
				gm["url"] = g.URL
			}

			if g.Interval != nil {
				gm["interval"] = *g.Interval
			}

			if g.Type == mihomo.GroupURLTest && g.Tolerance != nil {
				gm["tolerance"] = *g.Tolerance
			}

			if g.Lazy != nil {
				gm["lazy"] = *g.Lazy
			}
		}

		out = append(out, gm)
	}

	return append(out, hidden...), providers
}

// hideGlobalGroup marks an explicit GLOBAL group hidden, or synthesizes a hidden GLOBAL
// selector referencing DIRECT, REJECT, and every rendered group (without creating an
// extra background proxy-provider when operator groups already exist).
func hideGlobalGroup(groups []map[string]any) []map[string]any {
	const global = "GLOBAL"

	members := []string{"DIRECT", "REJECT"}

	for _, group := range groups {
		name := group["name"].(string)
		if name == global {
			group["hidden"] = true
			return groups
		}

		members = append(members, name)
	}

	return append(groups, map[string]any{
		"name":    global,
		"type":    mihomo.GroupSelect.String(),
		"hidden":  true,
		"proxies": members,
	})
}

// minimalGlobalGroup synthesizes an explicit GLOBAL selector for configs with no
// operator-defined proxy-groups so Mihomo exposes the subscriber's live proxies provider
// (Mihomo's implicit GLOBAL only includes inline proxies and proxy-groups, not providers).
func minimalGlobalGroup(groups []map[string]any, allKey string, hidden bool) []map[string]any {
	members := make([]string, 0, 2+len(groups))
	members = append(members, "DIRECT", "REJECT")

	for _, group := range groups {
		members = append(members, group["name"].(string))
	}

	gm := map[string]any{
		"name":           "GLOBAL",
		"type":           mihomo.GroupSelect.String(),
		"proxies":        members,
		"use":            []string{allKey},
		"exclude-filter": emptyProxyExcludeFilter,
	}
	if hidden {
		gm["hidden"] = true
	}

	return append(groups, gm)
}
