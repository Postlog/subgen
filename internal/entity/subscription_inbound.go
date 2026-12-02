package entity

import "github.com/google/uuid"

// SubscriptionInbound is an assigned inbound with the subscriber's provisioned credential.
type SubscriptionInbound struct {
	Pending  bool // local assignment awaiting successful provisioning
	NodeName string
	NodeID   int64
	Host     string
	Target   PanelTarget // only used by legacy bindings without stored parameters
	Inbound  Inbound
	UUID     uuid.UUID
	Flow     string
}
