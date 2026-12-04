package xui

import (
	"context"
	"net/url"

	"github.com/postlog/subgen/internal/entity"
)

// AttachClient attaches one existing identity on panels predating bulkAttach.
func (c *Client) AttachClient(ctx context.Context, t entity.PanelTarget, email string, id int) error {
	return c.postJSON(ctx, t, "/panel/api/clients/"+url.PathEscape(email)+"/attach", map[string][]int{"inboundIds": {id}})
}
