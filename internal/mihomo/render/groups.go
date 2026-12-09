package render

import (
	"log/slog"

	"github.com/postlog/subgen/internal/mihomo"
)

// buildGroups renders the operator-defined proxy-groups for one subscriber and the
// server-filtered per-group proxy-providers backing any group that contains inbound
// members.
//
// No proxy-group ever synthesizes per-inbound wrapper groups: every member that can live
// inside a proxy-provider (inbounds, plus trailing DIRECT/REJECT in ordered groups via
// ProxyGroup.SplitMembers) is delivered live through `use: [group-<name>]` so adding,
// removing, renaming, aliasing, or reordering them takes effect without a profile reload.
// Static-only members (nested groups, PASS, REJECT-DROP, REJECT-NO-DROP) and any
// leading static entries stay inline under `proxies:` (wrapping aliased static members
// in a hidden selector). When a group mixes static `proxies:` and `use:`, exclude-filter
// hides the provider's empty-state sentinel without stripping built-in DIRECT.
func buildGroups(groups []mihomo.ProxyGroup, res entityNameResolver, o Options, takenProviderKeys map[string]bool) ([]map[string]any, map[string]any) {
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

		staticRefs, providerRefs := g.SplitMembers()

		var (
			static          []string
			explicitDefault string
		)

		for _, m := range staticRefs {
			name, ok := resolveStaticMember(g.Name, m, res, &hidden)
			if !ok {
				continue
			}

			if g.Type.SupportsDefaultSelected() && m.Default {
				explicitDefault = name
			}

			static = append(static, name)
		}

		if len(providerRefs) > 0 {
			if g.Type.SupportsDefaultSelected() {
				for _, m := range providerRefs {
					if !m.Default {
						continue
					}

					if name, ok := resolveProviderMemberName(m, res); ok {
						explicitDefault = name
					}
				}
			}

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

// resolveProviderMemberName resolves the rendered proxy name of a provider-delivered
// member (inbound, DIRECT, or REJECT) for select's `default-selected` field.
func resolveProviderMemberName(m mihomo.PolicyRef, res entityNameResolver) (string, bool) {
	switch m.Kind {
	case mihomo.PolicyInbound:
		name, ok := res.resolve(m)
		if !ok {
			return "", false
		}

		if m.Alias != "" {
			return m.Alias, true
		}

		return name, true
	case mihomo.PolicyDirect:
		if m.Alias != "" {
			return m.Alias, true
		}

		return "DIRECT", true
	case mihomo.PolicyReject:
		if m.Alias != "" {
			return m.Alias, true
		}

		return "REJECT", true
	default:
		return "", false
	}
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
