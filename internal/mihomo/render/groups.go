package render

import (
	"log/slog"

	"github.com/postlog/subgen/internal/mihomo"
)

// needsOrderedInboundWrappers reports whether Mihomo's "proxies: before use:" rule
// would violate g's operator-defined member order.
//
// Why this matters:
//   - Mihomo always places a group's static `proxies:` list BEFORE its `use:`
//     proxy-providers.
//   - For `select` (client UI list order), `fallback` (first healthy member wins), and
//     `relay` (strict hop chain), putting a static member (group or DIRECT) into
//     `proxies:` and an inbound into `use:` silently reverses `[inbound, group]` into
//     `[group, inbound]`. Only `url-test` and `load-balance` treat members as unordered.
//
// When this returns true (at least one inbound appears BEFORE a static member in a
// select/fallback/relay group), buildGroups renders all members into `proxies:` in
// exact operator order, wrapping each subscriber-available inbound in a hidden `select`
// group backed by its live `/proxies/inbounds/{id}` provider (named with the member's
// display name/alias for `select`, or `_inbound_<id>` for `fallback`/`relay`). When all
// static members already precede all inbounds (or the group has only inbounds / only
// static members), native `proxies:` + `use:` already preserves exact order without wrappers.
func needsOrderedInboundWrappers(g mihomo.ProxyGroup) bool {
	if !g.Type.PreservesMemberOrder() {
		return false
	}

	seenInbound := false

	for _, m := range g.Members {
		if m.Kind == mihomo.PolicyInbound {
			seenInbound = true
			continue
		}

		if seenInbound {
			return true
		}
	}

	return false
}

// buildGroups renders the operator-defined proxy-groups for one subscriber and the
// server-filtered per-group proxy-providers backing any group that contains inbound
// members. Built-in policies and group references stay inline under proxies: (wrapping
// any aliased static member in a hidden selector); inbound members are pulled via use:
// with no client-side filter regex so adding, renaming, aliasing, or reordering inbounds
// updates live without a profile reload. When a group mixes static proxies: and use:,
// exclude-filter hides the provider's empty-state sentinel without stripping built-in DIRECT.
//
// For mixed ordered groups (select/fallback/relay where an inbound precedes a static
// member), every member is emitted into proxies: in exact operator order using hidden live
// inbound wrappers from wrappers (see needsOrderedInboundWrappers).
func buildGroups(groups []mihomo.ProxyGroup, res entityNameResolver, o Options, takenProviderKeys map[string]bool, wrappers *inboundWrapperPool) ([]map[string]any, map[string]any) {
	out := make([]map[string]any, 0, len(groups))
	providers := map[string]any{}

	var hidden []map[string]any

	for _, g := range groups {
		gm := map[string]any{
			"name": g.Name,
			"type": g.Type.String(),
		}

		if g.Hidden {
			gm["hidden"] = true
		}

		if needsOrderedInboundWrappers(g) {
			ordered, explicitDefault := buildOrderedGroupMembers(g, res, wrappers, &hidden)
			if len(ordered) == 0 {
				ordered = []string{"DIRECT"}
			}

			gm["proxies"] = ordered

			// When no explicit default is configured, Mihomo picks proxies[0] by default,
			// which is already the first available member in operator order.
			if g.Type.SupportsDefaultSelected() && explicitDefault != "" {
				gm["default-selected"] = explicitDefault
			}
		} else {
			var (
				static          []string
				hasInbound      bool
				explicitDefault string
			)

			for _, m := range g.Members {
				if m.Kind == mihomo.PolicyInbound {
					hasInbound = true

					// Static-first and pure-inbound select groups keep native `use: [group-<name>]`
					// so member/alias edits stay live; only an explicit default needs emitting in
					// the main profile YAML.
					if g.Type.SupportsDefaultSelected() && m.Default {
						if name, ok := res.resolve(m); ok {
							if m.Alias != "" {
								name = m.Alias
							}

							explicitDefault = name
						}
					}

					continue
				}

				name, ok := resolveStaticMember(g.Name, m, res, &hidden)
				if !ok {
					continue
				}

				if g.Type.SupportsDefaultSelected() && m.Default {
					explicitDefault = name
				}

				static = append(static, name)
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

			if g.Type.SupportsDefaultSelected() && explicitDefault != "" {
				gm["default-selected"] = explicitDefault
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

// buildOrderedGroupMembers resolves every member of a mixed select/fallback/relay group
// into a single ordered proxies: slice. Each subscriber-available inbound is wrapped in a
// hidden live select group (using its display name/alias for select groups, or
// `_inbound_<id>` for fallback/relay) so Mihomo preserves exact operator order; inbounds
// the subscriber does not have are silently omitted. Also returns any explicit default
// member name for select groups.
func buildOrderedGroupMembers(g mihomo.ProxyGroup, res entityNameResolver, wrappers *inboundWrapperPool, hidden *[]map[string]any) ([]string, string) {
	ordered := make([]string, 0, len(g.Members))
	explicitDefault := ""

	for _, m := range g.Members {
		if m.Kind == mihomo.PolicyInbound {
			if m.InboundID == nil {
				continue
			}

			// Drop inbounds unavailable to this subscriber so fallback skips straight to
			// the next available member and select omits unreachable options.
			name, ok := res.resolve(m)
			if !ok {
				continue
			}

			var memberName string

			if g.Type.UsesNamedInboundWrappers() {
				// Per-member alias overrides the config-scoped InboundAlias (already applied
				// by res.resolve), matching RenderGroupProxies precedence.
				if m.Alias != "" {
					name = m.Alias
				}

				// Mihomo always prepends `proxies:` before `use:` (and forbids putting another
				// group's CompatibleProvider inside `use:`), so wrapping each inbound in a
				// hidden named selector is the only way to keep exact operator order while
				// still displaying clean option names in client UIs.
				memberName = wrappers.ensureNamed(*m.InboundID, name)
				if g.Type.SupportsDefaultSelected() && m.Default {
					explicitDefault = memberName
				}
			} else {
				// Non-interactive ordered groups (fallback/relay) use anonymous `_inbound_<id>`
				// wrappers so they never shadow the real leaf proxy name inside sibling
				// `group-*` providers on clients like ClashMi.
				memberName = wrappers.ensure(*m.InboundID)
			}

			ordered = append(ordered, memberName)

			continue
		}

		if name, ok := resolveStaticMember(g.Name, m, res, hidden); ok {
			if g.Type.SupportsDefaultSelected() && m.Default {
				explicitDefault = name
			}

			ordered = append(ordered, name)
		}
	}

	return ordered, explicitDefault
}

// resolveStaticMember resolves a non-inbound group member (built-in policy or nested
// group reference) and wraps it in a hidden selector when a per-member alias is set.
func resolveStaticMember(groupName string, m mihomo.PolicyRef, res entityNameResolver, hidden *[]map[string]any) (string, bool) {
	name, ok := res.resolve(m)
	if !ok {
		slog.Error("render: group member did not resolve", "subID", res.subID, "group", groupName, "kind", string(m.Kind))
		return "", false
	}

	if m.Alias != "" {
		*hidden = append(*hidden, map[string]any{
			"name": m.Alias, "type": mihomo.GroupSelect.String(), "hidden": true, "proxies": []string{name},
		})
		name = m.Alias
	}

	return name, true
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
