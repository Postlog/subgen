// Package rules handles GET /rules/{file} — mirrored rule-provider files.
package rules

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

// Handler serves mirrored rule-provider files from disk.
type Handler struct {
	mirror rulesetMirror
}

// New builds the handler.
func New(mirror rulesetMirror) *Handler { return &Handler{mirror: mirror} }

// Rules implements oas.Handler. A missing/unknown file is a 404 (RulesNotFound); a hit
// streams the mirrored bytes with nosniff.
//
// Note: ogen pins the 200 media type from the spec (application/octet-stream), so the
// mirror's per-file content type is not echoed per-request.
func (h *Handler) Rules(ctx context.Context, params oas.RulesParams) (oas.RulesRes, error) {
	if params.File == "" {
		return &oas.RulesNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	data, err := h.mirror.Get(ctx, params.File, params.Config.Or(0))
	if errors.Is(err, entity.ErrMirrorUnavailable) {
		return &oas.RulesServiceUnavailable{Data: strings.NewReader("mirror temporarily unavailable\n")}, nil
	}

	if err != nil {
		slog.Error("handler rules: mirror read failed", "file", params.File, "err", err)
		return nil, err
	}

	if data == nil {
		return &oas.RulesNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	return &oas.RulesOKHeaders{
		XContentTypeOptions: oas.NewOptString("nosniff"),
		Response:            oas.RulesOK{Data: data},
	}, nil
}
