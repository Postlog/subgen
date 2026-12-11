package mihomo

import "strings"

// PolicyKind is the kind of a routing target / proxy-group member: a built-in mihomo
// policy, an inbound (by id), or another proxy-group (by id). Code branches on these
// constants, never on a rendered name.
type PolicyKind string

const (
	// Built-in mihomo policies (client-independent).
	PolicyDirect       PolicyKind = "direct"
	PolicyReject       PolicyKind = "reject"
	PolicyRejectDrop   PolicyKind = "reject-drop"
	PolicyRejectNoDrop PolicyKind = "reject-no-drop"
	PolicyPass         PolicyKind = "pass"
	// References resolved against the subscriber at render (dropped when absent).
	PolicyInbound PolicyKind = "inbound" // a node inbound (PolicyRef.InboundID)
	PolicyGroup   PolicyKind = "group"   // a reference to another proxy-group (PolicyRef.GroupID)
)

// Valid reports whether k is a known policy kind.
func (k PolicyKind) Valid() bool {
	switch k {
	case PolicyDirect, PolicyReject, PolicyRejectDrop, PolicyRejectNoDrop, PolicyPass,
		PolicyInbound, PolicyGroup:
		return true
	default:
		return false
	}
}

// CanLiveInProxyProvider reports whether a group member of this kind can be emitted
// directly inside a live HTTP proxy-provider document (`/proxies/groups/{name}`).
// Mihomo's adapter.ParseProxy natively accepts inbounds, `type: direct`, and
// `type: reject`; nested proxy-groups, PASS, REJECT-DROP, and REJECT-NO-DROP have no
// provider outbound equivalent and must stay in the group's static `proxies:` list.
func (k PolicyKind) CanLiveInProxyProvider() bool {
	return k == PolicyInbound || k == PolicyDirect || k == PolicyReject
}

// BuiltinPolicyKinds returns the client-independent policy kinds (DIRECT/REJECT/…/
// PASS) for the admin schema. inbound/group are dynamic (resolved per-subscriber).
func BuiltinPolicyKinds() []PolicyKind {
	return []PolicyKind{PolicyDirect, PolicyReject, PolicyRejectDrop, PolicyRejectNoDrop, PolicyPass}
}

// IsReservedPolicyName reports whether name collides (case-insensitively) with a built-in
// Mihomo policy/group name or subgen's internal `__subgen_*` names. Used as the single
// source of truth for inbound names, inbound aliases, and group member aliases.
func IsReservedPolicyName(name string) bool {
	if strings.EqualFold(name, "GLOBAL") {
		return true
	}

	return IsReservedGroupName(name)
}

// IsReservedGroupName reports whether name is forbidden for an operator-defined proxy-group.
// GLOBAL is deliberately allowed so operators may explicitly define or hide GLOBAL.
func IsReservedGroupName(name string) bool {
	if strings.HasPrefix(strings.ToLower(name), InternalProxyNamePrefix) {
		return true
	}

	switch strings.ToUpper(name) {
	case "COMPATIBLE", "PASS-RULE":
		return true
	}

	for _, kind := range BuiltinPolicyKinds() {
		if strings.EqualFold(name, string(kind)) {
			return true
		}
	}

	return false
}

// PolicyCategory groups what a PolicyRef may point at, for the admin picker: the
// fixed built-in policies (actions), the node inbounds, or the other proxy-groups.
// The schema declares, per rule/group type, which categories are allowed — the
// frontend renders the picker purely from that.
type PolicyCategory string

const (
	CategoryActions  PolicyCategory = "actions"  // built-in policies (fixed list)
	CategoryInbounds PolicyCategory = "inbounds" // node inbounds (runtime)
	CategoryGroups   PolicyCategory = "groups"   // other proxy-groups (runtime)
)

// PolicyCategories returns the reference categories a routing rule's target / a
// proxy-group member may point at (currently the same set for both).
func PolicyCategories() []PolicyCategory {
	return []PolicyCategory{CategoryActions, CategoryInbounds, CategoryGroups}
}

// PolicyRef is a typed pointer to a routing target / group member: a built-in policy,
// a node inbound, or another proxy-group. Exactly one mode: a valid Kind, with
// InboundID iff Kind==inbound, GroupID iff Kind==group.
type PolicyRef struct {
	Alias     string // Optional label on a proxy-group member.
	Default   bool   // Optional explicit default-selected member on a select proxy-group.
	Kind      PolicyKind
	InboundID *int64 // node_inbounds.id when Kind==inbound
	GroupID   *int64 // proxy_groups.id when Kind==group
}

// Valid reports whether the ref is internally consistent.
func (r PolicyRef) Valid() bool {
	if !r.Kind.Valid() {
		return false
	}

	if (r.Kind == PolicyInbound) != (r.InboundID != nil) {
		return false
	}

	if (r.Kind == PolicyGroup) != (r.GroupID != nil) {
		return false
	}

	return true
}
