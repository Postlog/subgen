package xui

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/postlog/subgen/internal/entity"
)

// InboundOptions reads the panel's lightweight port-to-ID catalog without client lists.
func (c *Client) InboundOptions(ctx context.Context, t entity.PanelTarget) ([]entity.PanelInbound, error) {
	body, err := c.get(ctx, t, "/panel/api/inbounds/options")
	if err != nil {
		return nil, err
	}

	var reply struct {
		Success bool
		Msg     string
		Obj     []struct {
			ID, Port int
			Protocol string
		}
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, err
	}

	if !reply.Success {
		return nil, errors.New(reply.Msg)
	}

	out := make([]entity.PanelInbound, 0, len(reply.Obj))
	for _, i := range reply.Obj {
		out = append(out, entity.PanelInbound{ID: i.ID, Port: i.Port, Protocol: i.Protocol})
	}

	return out, nil
}
