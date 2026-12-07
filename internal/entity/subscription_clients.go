package entity

// SubscriptionClient is a pair of headers reported in the same subscription request.
type SubscriptionClient struct {
	UserAgent string
	HWID      string
	Version   ConfigVersion
	FetchedAt int64 // Unix milliseconds
	Current   bool
}

// ConfigVersion identifies a saved editor profile. Zero is the implicit default.
type ConfigVersion struct {
	ID       int64
	Revision int64
	Personal bool
}
