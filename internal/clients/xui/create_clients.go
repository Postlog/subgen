package xui

import (
	"context"
	"errors"

	"github.com/postlog/subgen/internal/entity"
)

// CreateClients submits one page of new clients and returns the successful emails.
func (c *Client) CreateClients(ctx context.Context, t entity.PanelTarget, clients []entity.ClientSpec, inboundID int) ([]string, error) {
	payload := make([]map[string]any, 0, len(clients))
	for _, cs := range clients {
		payload = append(payload, clientPayload([]int{inboundID}, cs))
	}

	var result struct {
		Created int
		Skipped []struct{ Email string }
	}
	if err := c.postResult(ctx, t, "/panel/api/clients/bulkCreate", payload, &result); err != nil {
		return nil, err
	}

	skipped := make(map[string]bool, len(result.Skipped))
	for _, skip := range result.Skipped {
		skipped[skip.Email] = true
	}

	var created []string

	for _, cs := range clients {
		if !skipped[cs.Email] {
			created = append(created, cs.Email)
		}
	}

	if len(created) != result.Created {
		return nil, errors.New("inconsistent bulk create result")
	}

	return created, nil
}
