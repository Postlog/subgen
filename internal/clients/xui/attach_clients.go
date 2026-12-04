package xui

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

// AttachClients adds existing identities to a single inbound and returns confirmed emails.
func (c *Client) AttachClients(ctx context.Context, t entity.PanelTarget, emails []string, inboundID int) ([]string, error) {
	var result struct{ Attached, Skipped []string }

	err := c.postResult(ctx, t, "/panel/api/clients/bulkAttach", map[string]any{"emails": emails, "inboundIds": []int{inboundID}}, &result)
	if err != nil {
		return nil, err
	}
	// For a single target, skipped means already attached to this inbound.
	return append(result.Attached, result.Skipped...), nil
}
