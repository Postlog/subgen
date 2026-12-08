package entity

import "errors"

// Node validation sentinels — node/inbound input validation moved out of the handler into
// the nodes service (value validation lives in the service layer — see AGENTS.md). The service returns
// these; the handler maps each to a user-facing 400 message (constant by handler). They
// carry no interpolated values — the offending field is known at the call site.
var (
	ErrValidationNodeName           = errors.New("invalid node name")
	ErrValidationHost               = errors.New("invalid host")
	ErrValidationPanelURL           = errors.New("invalid panel base url")
	ErrValidationBasePath           = errors.New("panel base path required")
	ErrValidationPanelTokenRequired = errors.New("panel API token required when changing panel URL or base path")
	ErrValidationNoInbounds         = errors.New("no inbounds")
	ErrValidationInboundName        = errors.New("invalid inbound name")
	ErrValidationInboundPort        = errors.New("invalid inbound port")
	ErrValidationPublicPort         = errors.New("invalid public port")
	ErrValidationInboundNameUq      = errors.New("duplicate inbound name")

	// Inbound kind + hysteria2 creds + custom options.
	ErrValidationHysteria2UDP    = errors.New("hysteria2 requires UDP support")
	ErrValidationInboundKind     = errors.New("invalid inbound kind")
	ErrValidationInboundSettings = errors.New("inbound settings do not match its kind")
	ErrValidationInboundOptions  = errors.New("invalid inbound custom options")
	ErrValidationHysteria2Pass   = errors.New("hysteria2 inbound requires a password")
	ErrValidationHysteria2Obfs   = errors.New("hysteria2 obfs must be salamander with an obfs password")
	ErrValidationHysteria2Band   = errors.New("hysteria2 up/down must be a bandwidth")
	ErrValidationHysteria2SNI    = errors.New("hysteria2 sni must be a valid host")

	// Outbound proxy validation.
	ErrValidationProxyName             = errors.New("invalid proxy name")
	ErrValidationProxyURL              = errors.New("invalid proxy url")
	ErrValidationProxyTarget           = errors.New("proxy target does not exist")
	ErrValidationProxyPasswordRequired = errors.New("proxy password required when changing proxy address")
)
