//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package oauthhttp
package oauthhttp

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
	oauthsvc "github.com/postlog/subgen/internal/service/oauth"
)

type oauthService interface {
	PublicBase() string
	ResourceURI() string
	DCREnabled() bool
	SupportedScopes() []string
	RegisterClient(ctx context.Context, req oauthsvc.RegisterClientRequest) (oauthsvc.RegisteredClient, error)
	ValidateAuthorizeRequest(ctx context.Context, req oauthsvc.AuthorizeRequest) (oauthsvc.ValidatedAuthorize, error)
	MakeCSRF(b oauthsvc.CSRFBinding) (cookieNonce, formToken string, err error)
	VerifyCSRF(cookieNonce, formToken string, b oauthsvc.CSRFBinding) error
	IssueCode(ctx context.Context, req oauthsvc.IssueCodeRequest) (string, error)
	ExchangeCode(ctx context.Context, req oauthsvc.ExchangeCodeRequest) (entity.OAuthTokenPair, string, error)
	Refresh(ctx context.Context, req oauthsvc.RefreshRequest) (entity.OAuthTokenPair, string, error)
	Revoke(ctx context.Context, req oauthsvc.RevokeRequest) error
}
