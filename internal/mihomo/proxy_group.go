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
// url/interval health-check options, and whether it takes the url-test tolerance.
type ProxyGroupTypeOptions struct {
	UsesHealthCheck bool
	UsesTolerance   bool
}

// proxyGroupTypes is the known group-type registry (single source for validity,
// options and the admin schema).
var proxyGroupTypes = map[ProxyGroupType]ProxyGroupTypeOptions{
	GroupSelect:      {},
	GroupURLTest:     {UsesHealthCheck: true, UsesTolerance: true},
	GroupFallback:    {UsesHealthCheck: true},
	GroupLoadBalance: {UsesHealthCheck: true},
	GroupRelay:       {},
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
func (g ProxyGroupType) PreservesMemberOrder() bool {
	return g == GroupSelect || g == GroupFallback || g == GroupRelay
}

// SupportsDefaultSelected reports whether Mihomo honors the `default-selected` option
// on this group type. Only Selector (`select`) accepts an explicit initial selection;
// all other group types pick members dynamically or by order.
func (g ProxyGroupType) SupportsDefaultSelected() bool {
	return g == GroupSelect
}

// UsesNamedInboundWrappers reports whether wrapped inbound members in an ordered mixed
// group must carry the member's human display name (member alias > inbound alias >
// inbound name) instead of an anonymous `_inbound_<id>` wrapper.
//
// Only `select` needs named wrappers because clients render its `proxies:` entries as
// user-selectable choices. `fallback` and `relay` intentionally keep anonymous
// `_inbound_<id>` wrappers so a hidden wrapper never shares a name with the same
// inbound inside a sibling `group-*` provider (clients such as ClashMi deduplicate
// provider proxies against `GET /proxies` by name, so a named wrapper would shadow the
// real VLESS/Hysteria2 leaf node in unrelated `select` groups and break per-node ping).
func (g ProxyGroupType) UsesNamedInboundWrappers() bool {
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
