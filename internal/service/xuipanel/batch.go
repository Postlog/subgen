package xuipanel

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

func (s *Service) createIndividually(ctx context.Context, t entity.PanelTarget, clients []entity.ClientSpec, id int) ([]string, error) {
	var confirmed []string

	for _, client := range clients {
		if err := s.client.AddClient(ctx, t, []int{id}, client); err != nil {
			return confirmed, fmt.Errorf("panel.AddClient: %w", err)
		}

		confirmed = append(confirmed, client.Email)
	}

	return confirmed, nil
}

func (s *Service) attachIndividually(ctx context.Context, t entity.PanelTarget, emails []string, id int) ([]string, error) {
	var confirmed []string

	for _, email := range emails {
		if err := s.client.AttachClient(ctx, t, email, id); err != nil {
			return confirmed, fmt.Errorf("panel.AttachClient: %w", err)
		}

		confirmed = append(confirmed, email)
	}

	return confirmed, nil
}
