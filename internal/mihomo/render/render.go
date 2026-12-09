// Package render turns a subscriber + operator config into a mihomo YAML config:
// the operator's editable "base" YAML (dns, sniffer, knobs…) with the generated
// sections (proxy-providers, proxy-groups, rules, rule-providers, sub-rules) injected.
package render

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// generated lists the top-level keys subgen owns; they are stripped from the base
// YAML and replaced with freshly generated content (mihomo is the single source).
var generated = mihomo.GeneratedKeys()

// Options is the operator-configured mihomo data render needs, assembled from the
// store by the caller. render has no dependency on the config package. Proxy-groups
// and routing rules are structured (typed PolicyRefs), resolved per-subscriber.
type Options struct {
	HideGlobal          bool
	BlockUnsupportedUDP bool
	ConfigID            int64
	InboundAliases      map[int64]string
	BaseYAML            string
	Rules               []mihomo.RoutingRule
	Groups              []mihomo.ProxyGroup
	Providers           []mihomo.RuleProvider
	PublicBase          string
	Token               string
	ProxiesInterval     int
}

// OptionsFromProfile builds render options from a stored subscription profile so
// delivery rendering and freshness checks always project the exact same fields.
func OptionsFromProfile(configID int64, stored mihomo.SubscriptionProfile, publicBase string) Options {
	return Options{
		ConfigID:            configID,
		InboundAliases:      stored.InboundAliases,
		BaseYAML:            stored.BaseYAML,
		Rules:               stored.Rules,
		Groups:              stored.Groups,
		Providers:           stored.Providers,
		HideGlobal:          stored.Profile.HideGlobal,
		BlockUnsupportedUDP: stored.Profile.BlockUnsupportedUDP,
		ProxiesInterval:     stored.Profile.ProxiesInterval,
		PublicBase:          publicBase,
	}
}

// Prepared holds subscriber-independent render state for one mihomo config (parsed base
// YAML, precomputed external rule-providers, static YAML digest, and group/provider name
// indexes). Reusing it across subscribers avoids repeating YAML unmarshaling and static
// YAML encoding per user.
type Prepared struct {
	base                map[string]any
	externalProviders   map[string]any
	authoredProviders   []mihomo.RuleProvider
	publicBase          string
	proxiesInterval     int
	staticDigest        [32]byte
	inboundAliases      map[int64]string
	groupName           map[int64]string
	passGroups          map[int64]bool
	providerName        map[int64]string
	takenGroups         map[string]bool
	takenProviderKeys   map[string]bool
	rules               []mihomo.RoutingRule
	groups              []mihomo.ProxyGroup
	hideGlobal          bool
	blockUnsupportedUDP bool
}

// subscriberSections holds the per-subscriber generated sections of a mihomo document.
type subscriberSections struct {
	proxyProviders    map[string]any
	groups            []map[string]any
	rules             []string
	subRules          map[string][]string
	authoredProviders map[string]any
}

// Prepare parses the static base YAML and precomputes subscriber-independent maps and
// the static section digest once.
func Prepare(o Options) (*Prepared, error) {
	base := map[string]any{}
	if strings.TrimSpace(o.BaseYAML) != "" {
		if err := yaml.Unmarshal([]byte(o.BaseYAML), &base); err != nil {
			return nil, fmt.Errorf("base config: %w", err)
		}

		if base == nil {
			base = map[string]any{}
		}
	}

	for _, k := range generated {
		delete(base, k)
	}

	extRP, authRP := splitRuleProviders(o)

	staticDoc := make(map[string]any, len(base)+1)
	maps.Copy(staticDoc, base)

	if extRP != nil {
		staticDoc["rule-providers"] = extRP
	}

	staticYAML, err := yaml.Marshal(staticDoc)
	if err != nil {
		return nil, fmt.Errorf("static config: %w", err)
	}

	staticDigest := sha256.Sum256(staticYAML)

	groupName := make(map[int64]string, len(o.Groups))
	for _, g := range o.Groups {
		groupName[g.ID] = g.Name
	}

	providerName := make(map[int64]string, len(o.Providers))
	for _, rp := range o.Providers {
		providerName[rp.ID] = rp.Name
	}

	// Collect every group name (including hidden static-member alias selectors and GLOBAL)
	// before allocating synthetic wrapper names or proxy-provider keys. Mihomo places each
	// group's static proxies: into the same provider namespace as proxy-providers and
	// reserves "default", so both namespaces share one collision-free set.
	takenGroups := map[string]bool{"GLOBAL": true}
	for _, g := range o.Groups {
		takenGroups[g.Name] = true
		for _, m := range g.Members {
			if m.Alias != "" {
				takenGroups[m.Alias] = true
			}
		}
	}

	takenProviderKeys := make(map[string]bool, len(takenGroups)+1)
	maps.Copy(takenProviderKeys, takenGroups)
	takenProviderKeys["default"] = true

	var inboundAliases map[int64]string
	if len(o.InboundAliases) > 0 {
		inboundAliases = make(map[int64]string, len(o.InboundAliases))
		maps.Copy(inboundAliases, o.InboundAliases)
	}

	return &Prepared{
		base:                base,
		externalProviders:   extRP,
		authoredProviders:   authRP,
		publicBase:          o.PublicBase,
		proxiesInterval:     o.ProxiesInterval,
		staticDigest:        staticDigest,
		inboundAliases:      inboundAliases,
		groupName:           groupName,
		passGroups:          computePassGroups(o.Groups),
		providerName:        providerName,
		takenGroups:         takenGroups,
		takenProviderKeys:   takenProviderKeys,
		rules:               o.Rules,
		groups:              o.Groups,
		hideGlobal:          o.HideGlobal,
		blockUnsupportedUDP: o.BlockUnsupportedUDP,
	}, nil
}

// Render produces the mihomo YAML bytes for one subscriber. Nodes are delivered through
// server-filtered proxy-providers (per group and per direct inbound rule target, or a
// single proxies provider attached to GLOBAL when no operator groups exist) rather than
// an inline proxies: array, so the mihomo core refreshes them live while the tunnel is up.
func Render(sub *entity.Subscriber, o Options) ([]byte, error) {
	p, err := Prepare(o)
	if err != nil {
		return nil, err
	}

	return p.Render(sub, o.Token)
}

// Render produces the mihomo YAML bytes for one subscriber from the prepared config.
func (p *Prepared) Render(sub *entity.Subscriber, token string) ([]byte, error) {
	return yaml.Marshal(p.assembleDoc(p.buildSections(sub, token)))
}

// RenderWithDigest produces the mihomo YAML bytes and the canonical delivery digest in a
// single pass, sharing the built subscriber sections so neither YAML rendering nor digest
// computation duplicates work.
func (p *Prepared) RenderWithDigest(sub *entity.Subscriber, token, title, filename string, updateInterval int) ([]byte, [32]byte, error) {
	sec := p.buildSections(sub, token)

	body, err := yaml.Marshal(p.assembleDoc(sec))
	if err != nil {
		return nil, [32]byte{}, err
	}

	return body, p.hashSections(sec, title, filename, updateInterval), nil
}

// DeliveryDigest computes the canonical SHA-256 fingerprint of the subscriber's rendered
// subscription and profile metadata without running the YAML emitter per subscriber. It
// always matches the digest returned by RenderWithDigest for the same inputs.
func (p *Prepared) DeliveryDigest(sub *entity.Subscriber, token, title, filename string, updateInterval int) [32]byte {
	return p.hashSections(p.buildSections(sub, token), title, filename, updateInterval)
}

func (p *Prepared) buildSections(sub *entity.Subscriber, token string) subscriberSections {
	res := newEntityNameResolver(sub, p.inboundAliases, p.groupName, p.providerName)
	o := Options{
		HideGlobal:          p.hideGlobal,
		BlockUnsupportedUDP: p.blockUnsupportedUDP,
		PublicBase:          p.publicBase,
		Token:               token,
		ProxiesInterval:     p.proxiesInterval,
	}

	takenGroups := make(map[string]bool, len(p.takenGroups))
	maps.Copy(takenGroups, p.takenGroups)

	takenProviderKeys := make(map[string]bool, len(p.takenProviderKeys)+len(sub.Proxies))
	maps.Copy(takenProviderKeys, p.takenProviderKeys)

	// Reserve resolved subscriber inbound display names up front: ordered select groups
	// synthesize hidden wrappers with those names, and Mihomo registers every group name
	// inside providersMap too, so neither anonymous wrappers nor `group-*`/`inbound-*`
	// provider keys may claim them first.
	for _, proxy := range sub.Proxies {
		name := proxy.Name
		if alias, ok := p.inboundAliases[proxy.InboundID]; ok && alias != "" {
			name = alias
		}

		if name != "" {
			takenGroups[name] = true
			takenProviderKeys[name] = true
		}
	}

	wrappers := newInboundWrapperPool(o, takenGroups, takenProviderKeys)

	groups, proxyProviders := buildGroups(p.groups, res, o, takenProviderKeys, wrappers)
	rules, subRules := buildRules(p.rules, res, o, wrappers, p.passGroups)

	maps.Copy(proxyProviders, wrappers.providers)

	groups = append(groups, wrappers.groups...)

	switch {
	case len(p.groups) == 0:
		allKey := allocProviderKey("proxies", takenProviderKeys)
		proxyProviders[allKey] = proxyProviderEntry(allProxiesProviderURL(o), o.ProxiesInterval, nil)
		groups = minimalGlobalGroup(groups, allKey, o.HideGlobal)
	case p.hideGlobal:
		groups = hideGlobalGroup(groups)
	}

	return subscriberSections{
		proxyProviders:    proxyProviders,
		groups:            groups,
		rules:             rules,
		subRules:          subRules,
		authoredProviders: buildAuthoredRuleProviders(p.authoredProviders, p.publicBase, token),
	}
}

func (p *Prepared) assembleDoc(sec subscriberSections) map[string]any {
	doc := make(map[string]any, len(p.base)+5)
	maps.Copy(doc, p.base)

	if len(sec.proxyProviders) > 0 {
		doc["proxy-providers"] = sec.proxyProviders
	}

	doc["proxy-groups"] = sec.groups
	doc["rules"] = sec.rules

	if len(sec.subRules) > 0 {
		doc["sub-rules"] = sec.subRules
	}

	if len(p.externalProviders) > 0 || len(sec.authoredProviders) > 0 {
		rp := make(map[string]any, len(p.externalProviders)+len(sec.authoredProviders))
		maps.Copy(rp, p.externalProviders)
		maps.Copy(rp, sec.authoredProviders)
		doc["rule-providers"] = rp
	}

	return doc
}
