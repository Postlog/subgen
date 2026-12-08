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

// inboundWrapperKey uniquely identifies a synthesized hidden inbound wrapper group by
// inbound ID and its provider health-check parameters. Two consumers needing the same
// inbound with identical health-check settings reuse one wrapper and one HTTP provider;
// consumers with different health-check URLs/intervals get separate providers so one
// group's probe URL never overwrites another's.
type inboundWrapperKey struct {
	inboundID int64
	hasHC     bool
	url       string
	interval  int
	lazy      bool
}

// inboundWrapperPool synthesizes hidden single-inbound `select` wrapper groups backed
// by live `/proxies/inbounds/{id}` proxy-providers.
//
// Mihomo requires a named proxy-group (rather than a raw proxy inside a provider) in
// exactly two situations:
//  1. Direct inbound routing rules (`buildRules`), because Mihomo rules cannot target
//     a proxy-provider item directly.
//  2. Mixed ordered proxy-groups (`fallback` and `relay`) where an inbound appears
//     before a static member (`buildGroups`), because Mihomo always evaluates a group's
//     static `proxies:` list before its `use:` providers, which would otherwise silently
//     reverse the operator's priority or hop order.
//
// Sharing one pool per render pass deduplicates `_inbound_<id>` wrappers across both
// callers while keeping proxy credentials/ports updating live without a profile reload.
type inboundWrapperPool struct {
	o                 Options
	takenGroups       map[string]bool
	takenProviderKeys map[string]bool
	byKey             map[inboundWrapperKey]string
	anyByInbound      map[int64]string
	groups            []map[string]any
	providers         map[string]any
}

func newInboundWrapperPool(o Options, takenGroups, takenProviderKeys map[string]bool) *inboundWrapperPool {
	return &inboundWrapperPool{
		o:                 o,
		takenGroups:       takenGroups,
		takenProviderKeys: takenProviderKeys,
		byKey:             map[inboundWrapperKey]string{},
		anyByInbound:      map[int64]string{},
		providers:         map[string]any{},
	}
}

// ensure returns the name of a hidden `select` wrapper group backed by the live
// `/proxies/inbounds/{inboundID}` provider, creating it on first use. When hc is nil
// (e.g. a routing rule), any existing wrapper for inboundID is reused to avoid polling
// the same inbound provider twice.
func (p *inboundWrapperPool) ensure(inboundID int64, hc *providerHealthCheck) string {
	if hc == nil {
		if existing, ok := p.anyByInbound[inboundID]; ok {
			return existing
		}
	}

	key := inboundWrapperKey{inboundID: inboundID}
	if hc != nil {
		key.hasHC = true
		key.url = hc.url
		key.interval = hc.interval
		key.lazy = hc.lazy
	}

	if existing, ok := p.byKey[key]; ok {
		return existing
	}

	_, duplicateForInbound := p.anyByInbound[inboundID]

	wrapper := inboundWrapperName(inboundID, p.takenGroups)
	p.takenProviderKeys[wrapper] = true

	provKey := allocProviderKey("inbound-"+strconv.FormatInt(inboundID, 10), p.takenProviderKeys)
	providerURL := inboundProviderURL(p.o, inboundID)
	entry := proxyProviderEntry(providerURL, p.o.ProxiesInterval, hc)

	if duplicateForInbound {
		// Distinct providers for the same inbound (e.g. different health-check probes)
		// must not share one cache file path on disk.
		digest := sha256.Sum256([]byte("proxy-provider\x00" + providerURL + "\x00" + provKey))
		entry["path"] = fmt.Sprintf("./providers/%x.yaml", digest[:16])
	}

	p.providers[provKey] = entry
	p.groups = append(p.groups, map[string]any{
		"name":   wrapper,
		"type":   mihomo.GroupSelect.String(),
		"hidden": true,
		"use":    []string{provKey},
	})

	p.byKey[key] = wrapper
	if _, exists := p.anyByInbound[inboundID]; !exists {
		p.anyByInbound[inboundID] = wrapper
	}

	return wrapper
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
// referenced directly by a routing rule (via its hidden wrapper group). If the subscriber
// no longer has the inbound assigned, a direct fallback entry is returned to purge stale
// credentials from the client's disk cache.
func RenderInboundProxy(sub *entity.Subscriber, inboundID int64, aliases map[int64]string) ([]byte, error) {
	for _, p := range sub.Proxies {
		if p.InboundID == inboundID {
			if alias, ok := aliases[p.InboundID]; ok {
				p.Name = alias
			}

			return yaml.Marshal(map[string]any{"proxies": []map[string]any{proxyToMap(p)}})
		}
	}

	return yaml.Marshal(map[string]any{"proxies": []map[string]any{directFallbackProxy()}})
}
