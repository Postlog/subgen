package entity

// SubscriptionClient is a pair of headers reported in the same subscription request.
type SubscriptionClient struct {
	UserAgent       string
	HWID            string
	DeviceName      string
	Version         ConfigVersion
	DeliveredDigest []byte // SHA-256 of rendered body and profile metadata; nil for pre-digest records
	FetchedAt       int64  // Unix milliseconds
	Current         bool
	ContentChanged  bool // true when Version matches target but DeliveredDigest differs
}

// SubscriptionClientHistory is a user's stored subscription client observations along
// with the owner metadata needed to evaluate rendered delivery freshness.
type SubscriptionClientHistory struct {
	UserName string
	SubID    string
	Target   ConfigVersion
	Clients  []SubscriptionClient
}

// SubscriptionClientDelivery is the minimal stored observation record used to compute
// per-user current/observed counts across a page of users.
type SubscriptionClientDelivery struct {
	UserID          int64
	Version         ConfigVersion
	Target          ConfigVersion
	DeliveredDigest []byte
}

// SubscriptionClientCounts summarizes observed vs. up-to-date clients for one user.
type SubscriptionClientCounts struct {
	Observed int
	Current  int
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
