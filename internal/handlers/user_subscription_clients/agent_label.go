package user_subscription_clients

import "github.com/postlog/subgen/internal/useragent"

func agentLabel(raw string) (label, platform string) {
	return useragent.Label(raw)
}
