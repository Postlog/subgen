package entity

// SubscriptionClient is a pair of headers reported in the same subscription request.
type SubscriptionClient struct {
	UserAgent string
	HWID      string
}
