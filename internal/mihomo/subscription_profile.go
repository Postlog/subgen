package mihomo

// SubscriptionProfile contains the stored inputs for one subscription render.
type SubscriptionProfile struct {
	Profile        Profile
	BaseYAML       string
	InboundAliases map[int64]string
	Rules          []RoutingRule
	Groups         []ProxyGroup
	Providers      []RuleProvider
}
