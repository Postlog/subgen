// Package config_validate implements the configValidate operation
// (POST /admin/api/config/mihomo/validate) — dry-run validation and semantic warning
// analysis for an operator's Mihomo config draft without mutating SQLite.
package config_validate

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/oas"
)

const (
	msgInvalidAlias    = "Custom inbound names cannot be empty or contain commas or control characters."
	msgInvalidAliasRef = "Each custom inbound name must refer to a different existing inbound."
	msgUserNotFound    = "User not found"
	msgBadDraft        = "Invalid Mihomo configuration payload"
)

// Handler validates a Mihomo config draft and returns section-scoped errors and warnings.
type Handler struct {
	svc mihomocfgService
}

// New builds the handler.
func New(svc mihomocfgService) *Handler {
	return &Handler{svc: svc}
}

// ConfigValidate implements oas.Handler.
func (h *Handler) ConfigValidate(ctx context.Context, req *oas.ConfigValidateReq) (oas.ConfigValidateRes, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		slog.Error("handler config_validate: marshal request failed", "err", err)
		return nil, err
	}

	draft, err := mihomo.DecodeConfig(raw)
	if err != nil {
		switch {
		case errors.Is(err, mihomo.ErrInboundAliasInvalid):
			return &oas.ConfigValidateOK{
				Valid: false,
				Errors: []oas.MihomoDiagnostic{{
					Section: oas.MihomoDiagnosticSectionAliases,
					Code:    "inbound_alias_invalid",
					Title:   mihomo.DiagnosticTitle("inbound_alias_invalid"),
					Message: msgInvalidAlias,
				}},
				Warnings: []oas.MihomoDiagnostic{},
				Infos:    []oas.MihomoDiagnostic{},
			}, nil
		case errors.Is(err, mihomo.ErrInboundAliasRef):
			return &oas.ConfigValidateOK{
				Valid: false,
				Errors: []oas.MihomoDiagnostic{{
					Section: oas.MihomoDiagnosticSectionAliases,
					Code:    "inbound_alias_ref",
					Title:   mihomo.DiagnosticTitle("inbound_alias_ref"),
					Message: msgInvalidAliasRef,
				}},
				Warnings: []oas.MihomoDiagnostic{},
				Infos:    []oas.MihomoDiagnostic{},
			}, nil
		default:
			slog.Warn("handler config_validate: decode failed", "err", err)
			return &oas.ConfigValidateBadRequest{ErrMessage: msgBadDraft}, nil
		}
	}

	var userID *int64

	if req.UserId.Set && req.UserId.Value > 0 {
		id := req.UserId.Value
		userID = &id
	}

	res, err := h.svc.Validate(ctx, userID, draft)
	if err != nil {
		if errors.Is(err, entity.ErrUserNotFound) {
			slog.Warn("handler config_validate: user not found", "userId", req.UserId.Or(0))
			return &oas.ConfigValidateBadRequest{ErrMessage: msgUserNotFound}, nil
		}

		slog.Error("handler config_validate: validate failed", "userId", req.UserId.Or(0), "err", err)

		return nil, err
	}

	return &oas.ConfigValidateOK{
		Valid:    len(res.Errors) == 0,
		Errors:   toOASDiagnostics(res.Errors),
		Warnings: toOASDiagnostics(res.Warnings),
		Infos:    toOASDiagnostics(res.Infos),
	}, nil
}

func toOASDiagnostics(in []mihomo.Diagnostic) []oas.MihomoDiagnostic {
	out := make([]oas.MihomoDiagnostic, 0, len(in))
	for _, d := range in {
		item := oas.MihomoDiagnostic{
			Section: oas.MihomoDiagnosticSection(d.Section),
			Code:    d.Code,
			Title:   d.Title,
			Message: d.Message,
		}

		if d.GroupIdx != nil {
			item.GroupIdx.SetTo(*d.GroupIdx)
		}

		if len(d.MemberIndices) > 0 {
			item.MemberIndices = append([]int(nil), d.MemberIndices...)
		}

		if d.RuleIdx != nil {
			item.RuleIdx.SetTo(*d.RuleIdx)
		}

		if d.ProviderIdx != nil {
			item.ProviderIdx.SetTo(*d.ProviderIdx)
		}

		if d.RuleType != "" {
			item.RuleType.SetTo(d.RuleType)
		}

		if d.TargetName != "" {
			item.TargetName.SetTo(d.TargetName)
		}

		if d.ConflictName != "" {
			item.ConflictName.SetTo(d.ConflictName)
		}

		if len(d.Inbounds) > 0 {
			item.Inbounds = append([]string(nil), d.Inbounds...)
		}

		if d.FallsToDirect {
			item.FallsToDirect.SetTo(true)
		}

		out = append(out, item)
	}

	return out
}
