package render

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

const (
	defaultHealthCheckURL      = "https://www.gstatic.com/generate_204"
	defaultHealthCheckInterval = 300
	emptyProxyExcludeFilter    = "^" + mihomo.EmptyProviderProxyName + "$"
)

type providerHealthCheck struct {
	url      string
	interval int
	lazy     bool
}

func proxyProviderEntry(providerURL string, interval int, hc *providerHealthCheck) map[string]any {
	digest := sha256.Sum256([]byte("proxy-provider\x00" + providerURL))

	entry := map[string]any{
		"type": "http",
		"url":  providerURL,
		"path": fmt.Sprintf("./providers/%x.yaml", digest[:16]),
	}
	if interval > 0 {
		entry["interval"] = interval
	}

	if hc != nil {
		entry["health-check"] = map[string]any{
			"enable":   true,
			"url":      hc.url,
			"interval": hc.interval,
			"lazy":     hc.lazy,
		}
	}

	return entry
}

func groupProviderHealthCheck(g mihomo.ProxyGroup) *providerHealthCheck {
	if !g.Type.UsesHealthCheck() {
		return nil
	}

	hc := &providerHealthCheck{
		url:      g.URL,
		interval: defaultHealthCheckInterval,
		lazy:     true,
	}
	if hc.url == "" {
		hc.url = defaultHealthCheckURL
	}

	if g.Interval != nil && *g.Interval > 0 {
		hc.interval = *g.Interval
	}

	if g.Lazy != nil {
		hc.lazy = *g.Lazy
	}

	return hc
}

func groupProviderURL(o Options, groupName string) string {
	base := strings.TrimRight(o.PublicBase, "/")
	return base + "/sub/mihomo/" + url.PathEscape(o.Token) + "/proxies/groups/" + url.PathEscape(groupName)
}

func inboundProviderURL(o Options, inboundID int64) string {
	base := strings.TrimRight(o.PublicBase, "/")
	return base + "/sub/mihomo/" + url.PathEscape(o.Token) + "/proxies/inbounds/" + strconv.FormatInt(inboundID, 10)
}

func allProxiesProviderURL(o Options) string {
	base := strings.TrimRight(o.PublicBase, "/")
	return base + "/sub/mihomo/" + url.PathEscape(o.Token) + "/proxies"
}

// directFallbackProxy returns a valid built-in direct outbound so Mihomo's proxy-provider
// parser never rejects an empty proxies array and always overwrites stale/revoked cache
// files on disk. Its sentinel name lets mixed groups hide it via exclude-filter without
// filtering out the built-in DIRECT policy.
func directFallbackProxy() map[string]any {
	return map[string]any{
		"name": mihomo.EmptyProviderProxyName,
		"type": "direct",
		"udp":  true,
	}
}

// allocProviderKey picks a proxy-providers key that does not collide with any
// proxy-group name, hidden wrapper/alias group, Mihomo's reserved "default" provider, or
// an already-allocated provider key.
func allocProviderKey(base string, taken map[string]bool) string {
	if !taken[base] {
		taken[base] = true
		return base
	}

	for i := 2; ; i++ {
		candidate := base + "_" + strconv.Itoa(i)
		if !taken[candidate] {
			taken[candidate] = true
			return candidate
		}
	}
}

func inboundWrapperName(inboundID int64, taken map[string]bool) string {
	name := "_inbound_" + strconv.FormatInt(inboundID, 10)
	for taken[name] {
		name = "_" + name
	}

	taken[name] = true

	return name
}

// inboundWrapperPool synthesizes hidden single-inbound `select` wrapper groups backed
// by live `/proxies/inbounds/{id}` proxy-providers.
//
// Mihomo requires a named proxy-group (rather than a raw proxy inside a provider) in
// exactly two situations:
//  1. Direct inbound routing rules (`buildRules`), because Mihomo rules cannot target
//     a proxy-provider item directly.
//  2. Mixed ordered proxy-groups (`select`, `fallback`, `relay`) where an inbound appears
//     before a static member (`buildGroups`), because Mihomo always places a group's
//     static `proxies:` list before its `use:` providers, which would otherwise silently
//     reverse the operator's priority, hop, or UI display order.
//
// Each inbound gets at most ONE `inbound-<id>` HTTP provider across the entire config
// (shared by anonymous `_inbound_<id>` wrappers for rules/fallback/relay and by named
// hidden `select` wrappers for ordered `select` groups). No provider-level `health-check:`
// is attached because parent groups already probe the wrapper directly per testUrl.
//
// Revocation safety: each wrapper sets `exclude-filter: ^__subgen_empty__$` and
// `empty-fallback: REJECT`. When an inbound is revoked before the client reloads the
// main subscription profile, `/proxies/inbounds/{id}` serves the `__subgen_empty__`
// sentinel to evict stale cached credentials on disk, the filter strips the sentinel,
// and Mihomo v1.19+ substitutes `REJECT` so parent `fallback` groups immediately fail
// over to the next healthy member (even when the probe URL is reachable via `DIRECT`)
// and direct inbound rules fail closed. Older Mihomo releases ignore unknown keys and
// fall back to `COMPATIBLE` (`DIRECT`) cleanly without parse errors.
type inboundWrapperPool struct {
	o                 Options
	takenGroups       map[string]bool
	takenProviderKeys map[string]bool
	providerByInbound map[int64]string
	byInbound         map[int64]string
	byDisplayName     map[string]string
	groups            []map[string]any
	providers         map[string]any
}

func newInboundWrapperPool(o Options, takenGroups, takenProviderKeys map[string]bool) *inboundWrapperPool {
	return &inboundWrapperPool{
		o:                 o,
		takenGroups:       takenGroups,
		takenProviderKeys: takenProviderKeys,
		providerByInbound: map[int64]string{},
		byInbound:         map[int64]string{},
		byDisplayName:     map[string]string{},
		providers:         map[string]any{},
	}
}

func (p *inboundWrapperPool) ensureProvider(inboundID int64) string {
	if existing, ok := p.providerByInbound[inboundID]; ok {
		return existing
	}

	// Both anonymous (`_inbound_<id>`) and named (`displayName`) wrappers share a single
	// `/proxies/inbounds/{inboundID}` HTTP provider so Mihomo fetches and caches each
	// inbound's credentials only once regardless of how many rules or groups wrap it.
	provKey := allocProviderKey("inbound-"+strconv.FormatInt(inboundID, 10), p.takenProviderKeys)
	p.providers[provKey] = proxyProviderEntry(inboundProviderURL(p.o, inboundID), p.o.ProxiesInterval, nil)
	p.providerByInbound[inboundID] = provKey

	return provKey
}

// ensure returns the name of the anonymous hidden `_inbound_<id>` wrapper group backed
// by the live `/proxies/inbounds/{inboundID}` provider, creating it on first use.
func (p *inboundWrapperPool) ensure(inboundID int64) string {
	if existing, ok := p.byInbound[inboundID]; ok {
		return existing
	}

	wrapper := inboundWrapperName(inboundID, p.takenGroups)
	p.takenProviderKeys[wrapper] = true

	provKey := p.ensureProvider(inboundID)
	p.groups = append(p.groups, newHiddenInboundWrapper(wrapper, provKey))
	p.byInbound[inboundID] = wrapper

	return wrapper
}

// ensureNamed returns a hidden `select` wrapper carrying displayName (for ordered
// `select` groups where clients display the wrapper's name directly), backed by the
// shared `/proxies/inbounds/{inboundID}` provider and deduplicated by displayName.
func (p *inboundWrapperPool) ensureNamed(inboundID int64, displayName string) string {
	// Multiple ordered select groups referencing the same unaliased inbound reuse one
	// hidden wrapper so Mihomo never sees duplicate proxy-group names.
	if existing, ok := p.byDisplayName[displayName]; ok {
		return existing
	}

	// Reserve displayName in both maps so later anonymous wrappers and provider keys
	// cannot collide with this wrapper (Mihomo registers every `proxies:` group in its
	// provider map under the group's own name).
	p.takenGroups[displayName] = true
	p.takenProviderKeys[displayName] = true

	provKey := p.ensureProvider(inboundID)
	p.groups = append(p.groups, newHiddenInboundWrapper(displayName, provKey))
	p.byDisplayName[displayName] = displayName

	return displayName
}

func newHiddenInboundWrapper(name, provKey string) map[string]any {
	return map[string]any{
		"name":           name,
		"type":           mihomo.GroupSelect.String(),
		"hidden":         true,
		"use":            []string{provKey},
		"exclude-filter": emptyProxyExcludeFilter,
		"empty-fallback": "REJECT",
	}
}

// RenderAllProxies renders all proxies assigned to a subscriber with config-scoped
// inbound aliases applied. When no proxies are assigned, a direct fallback entry is
// emitted so Mihomo accepts the proxy-provider document and evicts revoked credentials.
func RenderAllProxies(sub *entity.Subscriber, aliases map[int64]string) ([]byte, error) {
	proxies := make([]map[string]any, 0, len(sub.Proxies))
	for _, p := range sub.Proxies {
		if alias, ok := aliases[p.InboundID]; ok {
			p.Name = alias
		}

		proxies = append(proxies, proxyToMap(p))
	}

	if len(proxies) == 0 {
		proxies = []map[string]any{directFallbackProxy()}
	}

	return yaml.Marshal(map[string]any{"proxies": proxies})
}

// RenderGroupProxies renders the live proxy-provider payload for one operator-defined
// proxy-group, preserving the exact saved order of its inbound members and applying
// config-scoped inbound aliases. Returns found=false when the group has no inbound
// members in the config.
func RenderGroupProxies(sub *entity.Subscriber, group mihomo.ProxyGroup, aliases map[int64]string) ([]byte, bool, error) {
	hasInbound := false

	for _, m := range group.Members {
		if m.Kind == mihomo.PolicyInbound && m.InboundID != nil {
			hasInbound = true
			break
		}
	}

	if !hasInbound {
		return nil, false, nil
	}

	byInbound := make(map[int64]entity.Proxy, len(sub.Proxies))
	for _, p := range sub.Proxies {
		if p.InboundID == 0 {
			continue
		}

		if alias, ok := aliases[p.InboundID]; ok {
			p.Name = alias
		}

		byInbound[p.InboundID] = p
	}

	proxies := make([]map[string]any, 0, len(group.Members))
	seen := make(map[string]bool, len(group.Members))

	for _, m := range group.Members {
		if m.Kind != mihomo.PolicyInbound || m.InboundID == nil {
			continue
		}

		id := *m.InboundID

		p, ok := byInbound[id]
		if !ok {
			continue
		}

		if m.Alias != "" {
			p.Name = m.Alias
		}

		if seen[p.Name] {
			continue
		}

		seen[p.Name] = true
		proxies = append(proxies, proxyToMap(p))
	}

	if len(proxies) == 0 {
		proxies = []map[string]any{directFallbackProxy()}
	}

	out, err := yaml.Marshal(map[string]any{"proxies": proxies})

	return out, true, err
}

// RenderInboundProxy renders the live proxy-provider payload for a single inbound
// referenced by a direct routing rule or wrapped ordered group. The leaf proxy uses
// the reserved internal name InboundProviderProxyName(inboundID) so it can never match
// a hidden select wrapper's display name (avoiding group.name == group.now recursion
// loops in clients like ClashMi). If the subscriber no longer has the inbound assigned,
// a direct fallback entry is returned to purge stale credentials from disk cache.
func RenderInboundProxy(sub *entity.Subscriber, inboundID int64) ([]byte, error) {
	for _, p := range sub.Proxies {
		if p.InboundID == inboundID {
			// Always use the reserved internal leaf name rather than the inbound's display
			// name: ClashMi's `getNowChain` walks `GET /proxies` recursively by `node.now`
			// with no visited set, so a hidden wrapper whose `name == now` causes a stack
			// overflow crash.
			p.Name = mihomo.InboundProviderProxyName(inboundID)

			return yaml.Marshal(map[string]any{"proxies": []map[string]any{proxyToMap(p)}})
		}
	}

	return yaml.Marshal(map[string]any{"proxies": []map[string]any{directFallbackProxy()}})
}
