package xui

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/postlog/subgen/internal/entity"
)

// PanelVersion reads the installed panel release from its authenticated status.
func (c *Client) PanelVersion(ctx context.Context, t entity.PanelTarget) (string, error) {
	body, err := c.get(ctx, t, "/panel/api/server/status")
	if err != nil {
		return "", err
	}

	var status struct {
		Success bool
		Msg     string
		Obj     *struct{ PanelVersion string }
	}
	if err := json.Unmarshal(body, &status); err != nil {
		return "", err
	}

	if !status.Success {
		return "", errors.New(status.Msg)
	}

	if status.Obj == nil {
		return "", errors.New("panel status unavailable")
	}

	return status.Obj.PanelVersion, nil
}
