package entity

// SubscriptionClient is a pair of headers reported in the same subscription request.
type SubscriptionClient struct {
	UserAgent  string
	HWID       string
	DeviceName string
	Version    ConfigVersion
	FetchedAt  int64 // Unix milliseconds
	Current    bool
}

// DeviceName identifies a user-owned label by the reported hardware ID.
type DeviceName struct {
	HWID string
	Name string
}

// ConfigVersion identifies a saved editor profile. Zero is the implicit default.
type ConfigVersion struct {
	ID       int64
	Revision int64
	Personal bool
}
