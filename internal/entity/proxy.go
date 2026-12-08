package entity

// RuleProviderTarget identifies one mirrored external rule-provider inside a subscription
// config. Keying on (ConfigID, Name) survives SaveMihomoConfig, which replaces
// mihomo_rule_providers rows with fresh autoincrement IDs on every save.
type RuleProviderTarget struct {
	ConfigID int64
	Name     string
}

// MirroredProviderOption describes a mirrored external rule-provider selectable in the
// outbound proxy dialog.
type MirroredProviderOption struct {
	ConfigID    int64
	ConfigLabel string // "All (base)" for base config, or the custom user's name
	Name        string
	URL         string
}

// OutboundProxy is an operator-configured HTTP/HTTPS/SOCKS5 proxy stored in SQLite and
// routed dynamically to selected 3x-ui panels and mirrored external rule-providers.
type OutboundProxy struct {
	ID            int64
	Name          string
	URL           string
	Enabled       bool
	NodeIDs       []int64
	RuleProviders []RuleProviderTarget
}
