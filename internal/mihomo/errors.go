package mihomo

import "errors"

// Domain sentinel errors for decoding/validating the operator-edited mihomo config.
// They carry no human-readable text — the handler layer maps them to user-facing
// messages (see web.UserMessage). Lower layers return these; never interpolate a
// name/value into the error text.
var (
	ErrUDPGuardPass        = errors.New("UDP guard cannot distinguish selected PASS from an unsupported outbound")
	ErrMemberAliasConflict = errors.New("group member alias in use")
	ErrMemberAliasInvalid  = errors.New("invalid group member alias")
	ErrInboundAliasInvalid = errors.New("invalid inbound alias")
	ErrInboundAliasRef     = errors.New("invalid inbound alias reference")
	ErrAliasProxyConflict  = errors.New("duplicate proxy name")
	ErrAliasGroupConflict  = errors.New("alias matches group name")
	ErrAliasReserved       = errors.New("reserved proxy name")
	// Proxy-groups.
	ErrGroupNameEmpty        = errors.New("proxy-group name is empty")
	ErrGroupNameInvalid      = errors.New("proxy-group name contains forbidden characters")
	ErrGroupNameTaken        = errors.New("proxy-group name is duplicated")
	ErrGroupUnknownType      = errors.New("unknown proxy-group type")
	ErrGroupNoMembers        = errors.New("proxy-group has no members")
	ErrGroupCycle            = errors.New("proxy-groups form a reference cycle")
	ErrGroupFieldNotAllowed  = errors.New("proxy-group sets a field its type does not use")
	ErrGroupURLInvalid       = errors.New("proxy-group health-check url must be http or https without userinfo")
	ErrGroupIntervalInvalid  = errors.New("proxy-group interval must be a positive number of seconds")
	ErrGroupToleranceInvalid = errors.New("proxy-group tolerance must be a non-negative number of milliseconds")
	ErrGroupMultipleDefaults = errors.New("proxy-group can have at most one default member")

	// Policy refs (a rule target / group member).
	ErrBadRef        = errors.New("malformed policy ref")
	ErrGroupRefRange = errors.New("policy ref points at a non-existent group")

	// Routing rules.
	ErrUnknownRuleType       = errors.New("unknown rule type")
	ErrMatchNotLast          = errors.New("MATCH rule must be last")
	ErrRuleValueRequired     = errors.New("rule needs a value")
	ErrRuleValueInvalid      = errors.New("rule value is invalid")
	ErrRulePayloadNotAllowed = errors.New("rule type does not take this payload")
	ErrNoResolveUnsupported  = errors.New("rule type does not support no-resolve")
	ErrProviderRefRange      = errors.New("RULE-SET references a non-existent provider")

	// Logical rules (AND/OR/NOT) and their sub-rules (Children).
	ErrChildrenNotAllowed = errors.New("non-logical rule cannot carry sub-rules")
	ErrNotArity           = errors.New("NOT must contain exactly one sub-rule")
	ErrLogicalArity       = errors.New("AND/OR must contain at least two sub-rules")
	ErrMatchChild         = errors.New("MATCH cannot be a sub-rule")
	ErrTargetRequired     = errors.New("rule has no target")
	ErrChildTarget        = errors.New("a sub-rule cannot carry a target")
	ErrRuleDepthExceeded  = errors.New("logical rule nesting depth exceeded")

	// Rule-providers. (Name uniqueness is enforced by the DB UNIQUE(config_id,name),
	// translated to entity.ErrRuleProviderNameTaken in the repository — not here.)
	ErrProviderNameEmpty             = errors.New("rule-provider name is empty")
	ErrProviderNameInvalid           = errors.New("rule-provider name contains forbidden characters")
	ErrProviderBadSource             = errors.New("unknown rule-provider source")
	ErrProviderBadBehavior           = errors.New("unknown rule-provider behavior")
	ErrProviderBadFormat             = errors.New("unknown rule-provider format")
	ErrProviderURLEmpty              = errors.New("rule-provider url is empty")
	ErrProviderURLInvalid            = errors.New("rule-provider url must be http or https without userinfo")
	ErrProviderIntervalInvalid       = errors.New("rule-provider interval must be a positive number of seconds")
	ErrProviderMirrorIntervalInvalid = errors.New("rule-provider mirror interval must be non-negative")
	ErrProviderAuthoredURLSet        = errors.New("authored rule-provider must not set a url")
	ErrProviderAuthoredNeedsMatchers = errors.New("authored rule-provider has no matchers")
	ErrProviderMatcherUnsupported    = errors.New("authored rule-provider matcher cannot be MATCH or RULE-SET")

	// Base YAML.
	ErrBaseYAMLInvalid     = errors.New("base YAML is invalid")
	ErrBaseYAMLTooLarge    = errors.New("base YAML exceeds 256 KB limit")
	ErrGeneratedKeyPresent = errors.New("base YAML carries a generated section")

	// Subscription profile.
	ErrProfileTitleEmpty             = errors.New("profile title is empty")
	ErrProfileTitleInvalid           = errors.New("profile title contains control characters")
	ErrProfileFilenameEmpty          = errors.New("profile filename is empty")
	ErrProfileFilenameInvalid        = errors.New("profile filename has path separators or control characters")
	ErrProfileUpdateIntervalInvalid  = errors.New("profile update interval must be a positive number of hours")
	ErrProfileProxiesIntervalInvalid = errors.New("profile proxies interval must be a positive number of seconds")
)

// AliasConflict identifies the name the operator can change.
type AliasConflict struct {
	Name string
	Err  error
}

func (e AliasConflict) Error() string { return e.Err.Error() }
func (e AliasConflict) Unwrap() error { return e.Err }
