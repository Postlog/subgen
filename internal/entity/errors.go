package entity

import "errors"

// Domain sentinel errors. Lower layers (repository/service/clients) return these,
// wrapping with fmt.Errorf("%w", …) only to add call-chain context. They carry no
// interpolated values — identifying data is already in the caller's context. The
// handler layer maps each sentinel to user-facing text.
var (
	ErrInvalidDeviceName     = errors.New("invalid device name")
	ErrDeviceNotObserved     = errors.New("device not observed")
	ErrMirrorUnavailable     = errors.New("mirror source unavailable")
	ErrInvalidUserName       = errors.New("invalid name")
	ErrPanelClientNotFound   = errors.New("panel client not found")
	ErrNameTaken             = errors.New("name already taken")
	ErrNodeNameTaken         = errors.New("node name already taken")
	ErrInboundDuplicate      = errors.New("inbound name or port already used on node")
	ErrRuleProviderNameTaken = errors.New("rule-provider name already taken")
	ErrNoConnectionSelected  = errors.New("no connection selected")
	ErrDescriptionTooLong    = errors.New("description too long")
	ErrNodeNotFound          = errors.New("node not found")
	ErrInboundNotFound       = errors.New("inbound not found")
	ErrInboundReferenced     = errors.New("inbound still referenced")
	ErrVLESSSettings         = errors.New("invalid VLESS settings")
	ErrVLESSImport           = errors.New("VLESS panel import failed")
	ErrVLESSInbound          = errors.New("no matching VLESS panel inbound")
	ErrIncompatibleFlows     = errors.New("incompatible client flows on one panel")
	ErrVLESSFlow             = errors.New("ambiguous VLESS client flow")
	ErrUserNotFound          = errors.New("user not found")
	ErrUserConfigExists      = errors.New("user already has a custom config")
	ErrUserConfigNotFound    = errors.New("user has no custom config")
	ErrProxyNotFound         = errors.New("proxy not found")
	ErrProxyNameTaken        = errors.New("proxy name already taken")
	ErrRevisionMismatch      = errors.New("config revision mismatch")
)

// PanelClientExistsError means a client with the user's nickname (email) already
// exists on a panel subgen would provision to, for a panel the user does not yet
// own. subgen never deletes it — the operator must resolve it on that panel. It
// carries the node so the handler layer can name it. Compare with errors.As.
type PanelClientExistsError struct{ Node string }

func (e PanelClientExistsError) Error() string {
	return "a client with this email already exists on panel " + e.Node
}
