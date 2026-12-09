package mihomo

// ProxyGroupType is a mihomo proxy-group policy.
type ProxyGroupType string

const (
	GroupSelect      ProxyGroupType = "select"       // manual switcher (shown in client)
	GroupURLTest     ProxyGroupType = "url-test"     // auto-pick lowest latency
	GroupFallback    ProxyGroupType = "fallback"     // first available
	GroupLoadBalance ProxyGroupType = "load-balance" // distribute
	GroupRelay       ProxyGroupType = "relay"        // chain in order
)

// ProxyGroupTypeOptions are a group type's admin-schema options: whether it takes
// url/interval health-check options, whether it takes the url-test tolerance, and
// whether Mihomo treats its member order as significant.
type ProxyGroupTypeOptions struct {
	UsesHealthCheck bool
	UsesTolerance   bool
	PreservesOrder  bool
}

// proxyGroupTypes is the known group-type registry (single source for validity,
// options and the admin schema).
var proxyGroupTypes = map[ProxyGroupType]ProxyGroupTypeOptions{
	GroupSelect:      {PreservesOrder: true},
	GroupURLTest:     {UsesHealthCheck: true, UsesTolerance: true},
	GroupFallback:    {UsesHealthCheck: true, PreservesOrder: true},
	GroupLoadBalance: {UsesHealthCheck: true},
	GroupRelay:       {PreservesOrder: true},
}

// ProxyGroupTypeCatalog returns the group-type options map (the admin-schema source).
func ProxyGroupTypeCatalog() map[ProxyGroupType]ProxyGroupTypeOptions { return proxyGroupTypes }

// Valid reports whether g is a known group type.
func (g ProxyGroupType) Valid() bool { _, ok := proxyGroupTypes[g]; return ok }

// UsesHealthCheck reports whether the type takes url/interval/lazy health-check options
// (url-test / fallback / load-balance).
func (g ProxyGroupType) UsesHealthCheck() bool { return proxyGroupTypes[g].UsesHealthCheck }

// UsesTolerance reports whether the type takes the url-test tolerance option.
func (g ProxyGroupType) UsesTolerance() bool { return proxyGroupTypes[g].UsesTolerance }

// PreservesMemberOrder reports whether member order is significant in Mihomo —
// semantically for fallback (first healthy wins) and relay (hop chain), and visually
// for select (client UI list order). Only url-test and load-balance treat members as
// an unordered pool.
func (g ProxyGroupType) PreservesMemberOrder() bool { return proxyGroupTypes[g].PreservesOrder }

// SupportsDefaultSelected reports whether Mihomo honors the `default-selected` option
// on this group type. Only Selector (`select`) accepts an explicit initial selection;
// all other group types pick members dynamically or by order.
func (g ProxyGroupType) SupportsDefaultSelected() bool {
	return g == GroupSelect
}

// String returns the wire value.
func (g ProxyGroupType) String() string { return string(g) }

// ProxyGroup is an operator-defined mihomo proxy-group. Its members are typed
// PolicyRefs resolved per-subscriber at render — the connection selector and any
// routing groups are ordinary ProxyGroup rows. Interval/Tolerance/Lazy are optional
// (pointers): nil means "not set / not applicable to this type", distinct from an
// explicit zero. They are meaningful only for the health-check types.
type ProxyGroup struct {
	ID        int64
	Position  int
	Name      string
	Type      ProxyGroupType
	URL       string // health-check url (url-test/fallback/load-balance)
	Interval  *int   // health-check interval, seconds
	Tolerance *int   // url-test tolerance, ms
	Lazy      *bool
	Hidden    bool // hides the group in clients that honor Mihomo's hidden: true
	Members   []PolicyRef
}

// SplitMembers partitions g.Members into the entries emitted into the main profile's
// static `proxies:` list and the entries delivered live through `use: [group-<name>]`.
//
// Why this split keeps full live delivery without hidden inbound wrappers:
//   - Groups with no PolicyInbound need no proxy-provider at all (`provider` is nil).
//   - Unordered groups (`url-test`, `load-balance`) keep all non-inbound members in
//     `proxies:` and all inbounds in `use:`.
//   - Ordered groups (`select`, `fallback`, `relay`) place every member through the last
//     static-only member (nested group, PASS, REJECT-DROP, REJECT-NO-DROP) into `proxies:`
//     and every trailing provider-native member (inbounds, DIRECT, REJECT) into `use:`,
//     preserving exact operator order while keeping inbounds, DIRECT, and REJECT live.
//     Inbounds are always routed to `provider` defensively even on legacy unvalidated rows.
func (g ProxyGroup) SplitMembers() (static, provider []PolicyRef) {
	return splitGroupMembers(g.Type, g.Members, func(m PolicyRef) PolicyKind { return m.Kind })
}

func splitGroupMembers[T any](groupType ProxyGroupType, members []T, kindOf func(T) PolicyKind) (static, provider []T) {
	hasInbound := false

	for _, m := range members {
		if kindOf(m) == PolicyInbound {
			hasInbound = true
			break
		}
	}

	if !hasInbound {
		return members, nil
	}

	if !groupType.PreservesMemberOrder() {
		for _, m := range members {
			if kindOf(m) == PolicyInbound {
				provider = append(provider, m)
			} else {
				static = append(static, m)
			}
		}

		return static, provider
	}

	splitIdx := 0

	for i, m := range members {
		if !kindOf(m).CanLiveInProxyProvider() {
			splitIdx = i + 1
		}
	}

	for i, m := range members {
		if kindOf(m) == PolicyInbound || i >= splitIdx {
			provider = append(provider, m)
		} else {
			static = append(static, m)
		}
	}

	return static, provider
}
