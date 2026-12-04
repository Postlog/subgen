package xui

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/postlog/subgen/internal/entity"
)

// ClientBinding reads one identity and its inbound IDs from the panel.
func (c *Client) ClientBinding(ctx context.Context, t entity.PanelTarget, email string) (entity.PanelClient, []int, error) {
	var reply struct {
		Success bool
		Msg     string
		Obj     struct {
			Client struct {
				UUID               uuid.UUID
				Email, SubID, Flow string
			}
			InboundIDs []int
		}
	}

	body, err := c.get(ctx, t, "/panel/api/clients/get/"+url.PathEscape(email))
	if err != nil {
		return entity.PanelClient{}, nil, err
	}

	if err := json.Unmarshal(body, &reply); err != nil {
		return entity.PanelClient{}, nil, err
	}

	if !reply.Success {
		// 3x-ui encodes GORM not-found as a localized prefix and a stable parenthesized cause.
		if strings.HasSuffix(reply.Msg, "(record not found)") {
			return entity.PanelClient{}, nil, entity.ErrPanelClientNotFound
		}

		return entity.PanelClient{}, nil, errors.New(reply.Msg)
	}

	p := reply.Obj.Client

	return entity.PanelClient{UUID: p.UUID, Email: p.Email, SubID: p.SubID, Flow: p.Flow}, reply.Obj.InboundIDs, nil
}
