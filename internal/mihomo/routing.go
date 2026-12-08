package mihomo

import "strings"

// RuleProviderSource describes where a rule-provider's rules come from: an external
// upstream URL (optionally mirrored by subgen) or an authored matcher list edited in
// subgen and served live per subscription token as classical text.
type RuleProviderSource string

const (
	RuleProviderExternal RuleProviderSource = "external"
	RuleProviderAuthored RuleProviderSource = "authored"
)

// Valid reports whether s is a known rule-provider source.
func (s RuleProviderSource) Valid() bool {
	return s == RuleProviderExternal || s == RuleProviderAuthored
}

// RuleProvider is a mihomo rule-provider source (one row of the rule_providers
// table). Interval is the mihomo client's ruleset auto-update TTL (seconds), always
// rendered into the YAML. Source selects the content origin:
//   - external: Behavior/Format/URL describe the upstream. When Mirror is true, subgen
//     caches the upstream file and serves it, using MirrorInterval as its cache TTL.
//   - authored: Matchers carries the operator's target-less matcher tree; Behavior/Format
//     are fixed to classical/text, URL/Mirror are empty, and subgen serves it per-token.
//
// ID is the surrogate id (mihomo_rule_providers.id) a RULE-SET rule references via
// RoutingRule.ProviderID. It is set on read; on the save path (inside a ConfigDraft)
// it is unset — not yet assigned. Name stays the provider's own attribute and the
// mihomo YAML key; the id never leaves the backend (the wire references by index).
type RuleProvider struct {
	ConfigID       int64 // owning config for mirror lookup
	ID             int64
	Name           string
	Source         RuleProviderSource
	Behavior       string
	Format         string
	Mirror         bool
	URL            string
	Interval       int
	MirrorInterval int
	ProxyIDs       []int64 `json:"-"` // server-side outbound proxy bindings (excluded from client config revision hash)
	Matchers       []RoutingRule
}

// RuleProviderSources / RuleProviderBehaviors / RuleProviderFormats are the mihomo
// options the admin schema offers for a rule-provider.
func RuleProviderSources() []string {
	return []string{string(RuleProviderExternal), string(RuleProviderAuthored)}
}
func RuleProviderBehaviors() []string { return []string{"domain", "ipcidr", "classical"} }
func RuleProviderFormats() []string   { return []string{"mrs", "yaml", "text"} }

// GeneratedKeys are the top-level mihomo YAML keys subgen owns; the operator's base YAML
// must not set them (render strips them, save rejects them). sub-rules is reserved: subgen
// does not generate named sub-rule groups, but it owns the key so an operator cannot smuggle
// a sub-rules section into the base YAML and collide with generation.
func GeneratedKeys() []string {
	return []string{"proxies", "proxy-groups", "rules", "rule-providers", "sub-rules"}
}

// File is the public name of the mirrored ruleset.
func (p RuleProvider) File() string {
	switch strings.ToLower(p.Format) {
	case "mrs":
		return p.Name + ".mrs"
	case "yaml":
		return p.Name + ".yaml"
	default:
		return p.Name + ".txt"
	}
}
