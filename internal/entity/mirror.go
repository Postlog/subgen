package entity

// MirroredProviderInfo combines a mirrored rule-provider with its owning config/user metadata.
type MirroredProviderInfo struct {
	ConfigID       int64
	UserID         *int64
	UserName       string
	Name           string
	Behavior       string
	Format         string
	URL            string
	Interval       int
	MirrorInterval int
	File           string
}

// MirrorProviderStatus adds on-disk cache state to MirroredProviderInfo for list_mirrored_providers.
type MirrorProviderStatus struct {
	MirroredProviderInfo
	PublicURL        string
	Cached           bool
	SizeBytes        int64
	LastModified     int64
	AgeSeconds       int64
	Stale            bool
	RecentErrorState bool
}

// MirrorRefreshOptions scopes a manual or scheduled mirror refresh pass.
type MirrorRefreshOptions struct {
	Force        bool
	ConfigID     *int64
	ProviderName string
}

// MirrorRefreshResult reports the outcome of refreshing one unique mirror source.
type MirrorRefreshResult struct {
	ConfigID   int64
	Name       string
	File       string
	Status     string // "refreshed" | "skipped_fresh" | "failed"
	SizeBytes  int64
	Error      string
	Err        error
	DurationMS int64
}
