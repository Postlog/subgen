package entity

import "github.com/google/uuid"

// ProfileCoverage counts usable local assignments for the base profile audience.
type ProfileCoverage struct {
	Total    int
	Assigned map[int64]int
}

type GrantTarget struct {
	Inbound Inbound
	Panel   PanelTarget
	NodeID  int64
}

type GrantRecipient struct {
	ID          int64
	Name, SubID string
	OnPanel     bool
}

type GrantBatch struct {
	Granted int
	Failed  []string
	Next    int64
}

// GrantCredential is the panel-confirmed identity to persist for one recipient.
type GrantCredential struct {
	UserID int64
	UUID   uuid.UUID
}
