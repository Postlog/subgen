package users

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/postlog/subgen/internal/entity"
)

const grantPageSize = 32

// GrantProfileInbound grants a single inbound to the current base audience.
// VLESS uses bounded pages so a disconnect can be resumed from persisted acknowledgements.
func (s *UseCase) GrantProfileInbound(ctx context.Context, inboundID, after int64) (entity.GrantBatch, error) {
	s.profileGrant.Lock()
	defer s.profileGrant.Unlock()

	var result entity.GrantBatch

	t, err := s.nodes.GrantTarget(ctx, inboundID)
	if err != nil {
		return result, fmt.Errorf("nodes.GrantTarget: %w", err)
	}

	if t.Inbound.IsHysteria2() {
		count, err := s.users.GrantHysteria(ctx, entity.ConfigKindMihomo, inboundID)
		if err != nil {
			return result, fmt.Errorf("users.GrantHysteria: %w", err)
		}

		result.Granted = int(count)

		return result, nil
	}

	page, err := s.users.GrantRecipients(ctx, entity.ConfigKindMihomo, t, after, grantPageSize+1)
	if err != nil {
		return result, fmt.Errorf("users.GrantRecipients: %w", err)
	}

	if len(page) == 0 {
		return result, nil
	}

	if len(page) > grantPageSize {
		page = page[:grantPageSize]
		result.Next = page[len(page)-1].ID
	}

	options, err := s.client.InboundOptions(ctx, t.Panel)
	if err != nil {
		return result, fmt.Errorf("client.InboundOptions: %w", err)
	}

	idx := slices.IndexFunc(options, func(i entity.PanelInbound) bool {
		return i.Port == t.Inbound.Port && i.Protocol == entity.InboundKindVLESS
	})
	if idx < 0 {
		return result, entity.ErrVLESSInbound
	}

	flow := ""
	if t.Inbound.VLESS != nil {
		flow = t.Inbound.VLESS.Flow
	}

	return s.grantVLESSPage(ctx, t, page, options[idx].ID, flow, result.Next)
}

// Look up each identity once. The panel service selects the batch strategy for its version.
func (s *UseCase) grantVLESSPage(ctx context.Context, t entity.GrantTarget, page []entity.GrantRecipient, panelID int, flow string, next int64) (entity.GrantBatch, error) {
	result := entity.GrantBatch{Next: next}
	ids := make(map[string]uuid.UUID, len(page))
	confirmed := make(map[string]bool, len(page))

	var (
		create []entity.ClientSpec
		attach []string
	)

	for _, u := range page {
		client, inbounds, err := s.client.ClientBinding(ctx, t.Panel, u.Name)
		if errors.Is(err, entity.ErrPanelClientNotFound) {
			if !u.OnPanel {
				id := s.genUUID()
				ids[u.Name] = id
				create = append(create, entity.ClientSpec{ID: id, Email: u.Name, SubID: u.SubID, Flow: flow})
			}

			continue
		}

		if err != nil {
			return result, fmt.Errorf("client.ClientBinding: %w", err)
		}

		if client.Email != u.Name || client.SubID != u.SubID || client.UUID == uuid.Nil || client.Flow != flow {
			continue
		}

		ids[u.Name] = client.UUID
		if slices.Contains(inbounds, panelID) {
			confirmed[u.Name] = true
		} else if u.OnPanel {
			attach = append(attach, u.Name)
		}
	}

	// A page may recover an existing binding or partially change the panel before failing.
	if len(confirmed) > 0 || len(create) > 0 || len(attach) > 0 {
		defer s.fleet.InvalidateObservations()
	}

	panelErr := s.applyGrantPage(ctx, t.Panel, panelID, create, attach, confirmed)

	var credentials []entity.GrantCredential

	for _, u := range page {
		if confirmed[u.Name] && ids[u.Name] != uuid.Nil {
			credentials = append(credentials, entity.GrantCredential{UserID: u.ID, UUID: ids[u.Name]})
		} else {
			result.Failed = append(result.Failed, u.Name)
		}
	}
	// Once acknowledged by 3x-ui, finish the local write even if the browser disconnects.
	ackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	if err := s.users.AcknowledgeGrants(ackCtx, t.Inbound.ID, flow, credentials); err != nil {
		return result, errors.Join(panelErr, fmt.Errorf("users.AcknowledgeGrants: %w", err))
	}

	result.Granted = len(credentials)

	return result, panelErr
}

// Record each completed panel operation before returning an error from a later one.
func (s *UseCase) applyGrantPage(ctx context.Context, panel entity.PanelTarget, panelID int, create []entity.ClientSpec, attach []string, confirmed map[string]bool) error {
	if len(create) > 0 {
		emails, err := s.client.CreateClients(ctx, panel, create, panelID)
		for _, email := range emails {
			confirmed[email] = true
		}

		if err != nil {
			return fmt.Errorf("client.CreateClients: %w", err)
		}
	}

	if len(attach) > 0 {
		emails, err := s.client.AttachClients(ctx, panel, attach, panelID)
		for _, email := range emails {
			confirmed[email] = true
		}

		if err != nil {
			return fmt.Errorf("client.AttachClients: %w", err)
		}
	}

	return nil
}
