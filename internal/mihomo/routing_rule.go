package mihomo

// RuleType is a mihomo (Clash.Meta) rule matcher. It is a typed value, not a free
// string — the admin UI offers exactly these and the renderer emits them verbatim.
type RuleType string

const (
	RuleDomain           RuleType = "DOMAIN"
	RuleDomainSuffix     RuleType = "DOMAIN-SUFFIX"
	RuleDomainKeyword    RuleType = "DOMAIN-KEYWORD"
	RuleDomainRegex      RuleType = "DOMAIN-REGEX"
	RuleDomainWildcard   RuleType = "DOMAIN-WILDCARD"
	RuleGeosite          RuleType = "GEOSITE"
	RuleIPCIDR           RuleType = "IP-CIDR"
	RuleIPCIDR6          RuleType = "IP-CIDR6"
	RuleIPSuffix         RuleType = "IP-SUFFIX"
	RuleIPASN            RuleType = "IP-ASN"
	RuleGeoIP            RuleType = "GEOIP"
	RuleSrcGeoIP         RuleType = "SRC-GEOIP"
	RuleSrcIPCIDR        RuleType = "SRC-IP-CIDR"
	RuleSrcPort          RuleType = "SRC-PORT"
	RuleDstPort          RuleType = "DST-PORT"
	RuleInPort           RuleType = "IN-PORT"
	RuleInType           RuleType = "IN-TYPE"
	RuleInName           RuleType = "IN-NAME"
	RuleInUser           RuleType = "IN-USER"
	RuleSrcIPASN         RuleType = "SRC-IP-ASN"
	RuleSrcIPSuffix      RuleType = "SRC-IP-SUFFIX"
	RuleProcessName      RuleType = "PROCESS-NAME"
	RuleProcessNameWild  RuleType = "PROCESS-NAME-WILDCARD"
	RuleProcessNameRegex RuleType = "PROCESS-NAME-REGEX"
	RuleProcessPath      RuleType = "PROCESS-PATH"
	RuleProcessPathWild  RuleType = "PROCESS-PATH-WILDCARD"
	RuleProcessPathRegex RuleType = "PROCESS-PATH-REGEX"
	RuleNetwork          RuleType = "NETWORK"
	RuleDSCP             RuleType = "DSCP"
	RuleUID              RuleType = "UID"
	RuleRuleSet          RuleType = "RULE-SET"
	RuleMatch            RuleType = "MATCH"

	// Logical rules: their payload is a parenthesised list of sub-rules
	// (RoutingRule.Children — the same recursive type), not a plain value. NOT takes
	// exactly one sub-rule; AND/OR take two or more.
	RuleAnd RuleType = "AND"
	RuleOr  RuleType = "OR"
	RuleNot RuleType = "NOT"
)

// FieldConstraint describes engine-agnostic primitive validation constraints for one
// config field (reusable across Mihomo, Xray, sing-box, and future engine schemas).
type FieldConstraint struct {
	Required bool   `json:"required,omitempty"`
	Min      *int   `json:"min,omitempty"`
	Max      *int   `json:"max,omitempty"`
	MinItems *int   `json:"minItems,omitempty"`
	MaxItems *int   `json:"maxItems,omitempty"`
	MaxBytes *int   `json:"maxBytes,omitempty"`
	Pattern  string `json:"pattern,omitempty"`
}

// FieldConstraints returns the primitive field constraints for Mihomo config editors
// (single source of truth for /admin/api/config/mihomo/schema and MCP schema tools).
func FieldConstraints() map[string]FieldConstraint {
	minZero := 0
	minOne := 1
	maxYAML := maxBaseYAMLBytes

	return map[string]FieldConstraint{
		"profile.title":           {Required: true},
		"profile.filename":        {Required: true, Pattern: `^[^/\\]+$`},
		"profile.updateInterval":  {Required: true, Min: &minOne},
		"profile.proxiesInterval": {Required: true, Min: &minOne},
		"group.name":              {Required: true, Pattern: `^[^/\\,]+$`},
		"group.members":           {MinItems: &minOne},
		"group.interval":          {Min: &minOne},
		"group.tolerance":         {Min: &minZero},
		"provider.name":           {Required: true, Pattern: `^[^/\\,]+$`},
		"provider.interval":       {Required: true, Min: &minOne},
		"provider.mirrorInterval": {Min: &minZero},
		"provider.url":            {Required: true},
		"provider.matchers":       {MinItems: &minOne},
		"baseYAML":                {MaxBytes: &maxYAML},
	}
}

// RuleTypeOptions are a rule type's admin-schema options: whether its payload is a
// rule-provider name (RULE-SET), whether the no-resolve option is meaningful, whether
// it is a logical rule (AND/OR/NOT) with child-arity bounds, and an optional portable
// regex pattern for instant primitive value checks.
type RuleTypeOptions struct {
	TakesProvider     bool
	SupportsNoResolve bool
	Logical           bool
	MinChildren       int
	MaxChildren       int
	ValuePattern      string
}

const (
	patternDigits  = `^[0-9]+$`
	patternPort    = `^[0-9]{1,5}(-[0-9]{1,5})?(/[0-9]{1,5}(-[0-9]{1,5})?)*$`
	patternNetwork = `^([Tt][Cc][Pp]|[Uu][Dd][Pp])$`
	patternDSCP    = `^([0-9]|[1-5][0-9]|6[0-3])$`
)

// ruleTypes is the known-type registry (single source for validity, options and the
// admin schema).
var ruleTypes = map[RuleType]RuleTypeOptions{
	RuleDomain:           {},
	RuleDomainSuffix:     {},
	RuleDomainKeyword:    {},
	RuleDomainRegex:      {},
	RuleDomainWildcard:   {},
	RuleGeosite:          {},
	RuleIPCIDR:           {SupportsNoResolve: true},
	RuleIPCIDR6:          {SupportsNoResolve: true},
	RuleIPSuffix:         {SupportsNoResolve: true},
	RuleIPASN:            {SupportsNoResolve: true, ValuePattern: patternDigits},
	RuleGeoIP:            {SupportsNoResolve: true},
	RuleSrcGeoIP:         {},
	RuleSrcIPCIDR:        {},
	RuleSrcIPASN:         {ValuePattern: patternDigits},
	RuleSrcIPSuffix:      {},
	RuleSrcPort:          {ValuePattern: patternPort},
	RuleDstPort:          {ValuePattern: patternPort},
	RuleInPort:           {ValuePattern: patternPort},
	RuleInType:           {},
	RuleInName:           {},
	RuleInUser:           {},
	RuleProcessName:      {},
	RuleProcessNameWild:  {},
	RuleProcessNameRegex: {},
	RuleProcessPath:      {},
	RuleProcessPathWild:  {},
	RuleProcessPathRegex: {},
	RuleNetwork:          {ValuePattern: patternNetwork},
	RuleDSCP:             {ValuePattern: patternDSCP},
	RuleUID:              {ValuePattern: patternDigits},
	RuleRuleSet:          {TakesProvider: true, SupportsNoResolve: true},
	RuleMatch:            {},
	RuleAnd:              {Logical: true, MinChildren: 2},
	RuleOr:               {Logical: true, MinChildren: 2},
	RuleNot:              {Logical: true, MinChildren: 1, MaxChildren: 1},
}

// RuleTypeCatalog returns the rule-type options map (the admin-schema source). The
// caller orders it (e.g. by name).
func RuleTypeCatalog() map[RuleType]RuleTypeOptions { return ruleTypes }

// Valid reports whether t is a known rule type.
func (t RuleType) Valid() bool { _, ok := ruleTypes[t]; return ok }

// IsMatch reports whether t is the catch-all MATCH (no payload).
func (t RuleType) IsMatch() bool { return t == RuleMatch }

// IsLogical reports whether t is a logical rule (AND/OR/NOT) — its payload is a list of
// sub-conditions, not a plain value, provider or no-resolve.
func (t RuleType) IsLogical() bool { return ruleTypes[t].Logical }

// TakesProvider reports whether the rule's payload is a rule-provider name (RULE-SET).
func (t RuleType) TakesProvider() bool { return ruleTypes[t].TakesProvider }

// SupportsNoResolve reports whether the no-resolve option is meaningful for t (IP
// matchers and RULE-SET).
func (t RuleType) SupportsNoResolve() bool { return ruleTypes[t].SupportsNoResolve }

// RequiresValue reports whether t takes a plain matcher payload string.
func (t RuleType) RequiresValue() bool {
	o, ok := ruleTypes[t]
	return ok && !t.IsMatch() && !o.TakesProvider && !o.Logical
}

// String returns the wire value (used as the rule line's first field).
func (t RuleType) String() string { return string(t) }

// RoutingRule is one mihomo rule. It is recursive: a logical rule (Type AND/OR/NOT)
// carries its sub-rules in Children (rendered as TYPE,((c1),(c2),…)); every other type is
// a leaf with Children empty. Value is the plain matcher payload — optional (pointer): nil
// for RULE-SET, MATCH and the logical types, set for every other type. ProviderID is the
// rule-provider this rule points at by id (RULE-SET only). NoResolve is the optional
// no-resolve option (nil/false = off) for a supported matcher at any depth.
//
// Target is the typed routing target — a pointer because it is OPTIONAL: a top-level rule
// always has one, but a Child (a sub-rule of a logical rule) has none (it is a matcher,
// not a routing decision). Validation enforces target presence based on the rule position.
type RoutingRule struct {
	ID         int64
	Position   int
	Type       RuleType
	Value      *string
	ProviderID *int64
	NoResolve  *bool
	Target     *PolicyRef
	Children   []RoutingRule
}
