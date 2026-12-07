// Package substatus evaluates whether observed subscription clients hold the latest
// rendered subscription for their owner. Clients that recorded a delivered digest are
// compared against the current canonical render digest (covering config, node/inbound
// settings, user bindings/credentials, public base URL, and renderer changes); legacy
// rows without a digest or panel-dependent bindings fall back to (config_id, revision).
package substatus

import (
	"bytes"
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo/render"
	"github.com/postlog/subgen/internal/service/fleet"
)

// Service evaluates subscription client freshness for the admin API.
type Service struct {
	users      usersRepo
	nodes      nodesRepo
	routing    routingRepo
	publicBase string
}

// New builds the service.
func New(users usersRepo, nodes nodesRepo, routing routingRepo, publicBase string) *Service {
	return &Service{
		users:      users,
		nodes:      nodes,
		routing:    routing,
		publicBase: publicBase,
	}
}

// ClientCounts returns observed and up-to-date client counts for each user on a page.
// Users without observations incur no inbound or profile reads; shared base configs
// are loaded and prepared once for the whole batch.
func (s *Service) ClientCounts(ctx context.Context, users []entity.User) (map[int64]entity.SubscriptionClientCounts, error) {
	if len(users) == 0 {
		return map[int64]entity.SubscriptionClientCounts{}, nil
	}

	userByID := make(map[int64]entity.User, len(users))
	ids := make([]int64, len(users))

	for i, u := range users {
		ids[i] = u.ID
		userByID[u.ID] = u
	}

	deliveries, err := s.users.SubscriptionClientDeliveries(ctx, entity.ConfigKindMihomo, ids)
	if err != nil {
		return nil, fmt.Errorf("users.SubscriptionClientDeliveries: %w", err)
	}

	if len(deliveries) == 0 {
		return map[int64]entity.SubscriptionClientCounts{}, nil
	}

	// Only users with at least one digest-bearing observation need expected digests.
	seen := make(map[int64]struct{})

	var digestUserIDs []int64

	for _, d := range deliveries {
		if len(d.DeliveredDigest) == 0 {
			continue
		}

		if _, ok := seen[d.UserID]; ok {
			continue
		}

		seen[d.UserID] = struct{}{}
		digestUserIDs = append(digestUserIDs, d.UserID)
	}

	expectedByUser, err := s.expectedDigests(ctx, digestUserIDs, userByID)
	if err != nil {
		return nil, err
	}

	counts := make(map[int64]entity.SubscriptionClientCounts, len(deliveries))
	for _, d := range deliveries {
		c := counts[d.UserID]
		c.Observed++

		var isCurrent bool
		if expected, ok := expectedByUser[d.UserID]; ok && len(d.DeliveredDigest) > 0 {
			isCurrent = bytes.Equal(d.DeliveredDigest, expected[:])
		} else {
			isCurrent = d.Version == d.Target
		}

		if isCurrent {
			c.Current++
		}

		counts[d.UserID] = c
	}

	return counts, nil
}

// UserClients returns the effective config target and observed client history for one
// user, marking each client current against the rendered subscription digest when
// locally computable.
func (s *Service) UserClients(ctx context.Context, userID int64) (entity.ConfigVersion, []entity.SubscriptionClient, error) {
	history, err := s.users.SubscriptionClients(ctx, userID)
	if err != nil {
		return entity.ConfigVersion{}, nil, fmt.Errorf("users.SubscriptionClients: %w", err)
	}

	hasDigest := false

	for _, c := range history.Clients {
		if len(c.DeliveredDigest) > 0 {
			hasDigest = true
			break
		}
	}

	if !hasDigest {
		return history.Target, history.Clients, nil
	}

	rows, err := s.nodes.SubscriptionInbounds(ctx, userID)
	if err != nil {
		return entity.ConfigVersion{}, nil, fmt.Errorf("nodes.SubscriptionInbounds: %w", err)
	}

	sub, complete, err := fleet.BuildLocalSubscriber(history.SubID, rows)
	if err != nil {
		return entity.ConfigVersion{}, nil, fmt.Errorf("fleet.BuildLocalSubscriber: %w", err)
	}

	if !complete {
		return history.Target, history.Clients, nil
	}

	stored, version, err := s.routing.SubscriptionProfile(ctx, userID)
	if err != nil {
		return entity.ConfigVersion{}, nil, fmt.Errorf("routing.SubscriptionProfile: %w", err)
	}

	prepared, err := render.Prepare(render.OptionsFromProfile(version.ID, stored, s.publicBase))
	if err != nil {
		return entity.ConfigVersion{}, nil, fmt.Errorf("render.Prepare: %w", err)
	}

	p := stored.Profile
	expected := prepared.DeliveryDigest(sub, p.TitleFor(history.UserName), p.FilenameFor(history.UserName), p.UpdateInterval)

	for i := range history.Clients {
		c := &history.Clients[i]
		if len(c.DeliveredDigest) > 0 {
			c.Current = bytes.Equal(c.DeliveredDigest, expected[:])
		} else {
			c.Current = c.Version == version
		}
	}

	return version, history.Clients, nil
}

func (s *Service) expectedDigests(ctx context.Context, userIDs []int64, userByID map[int64]entity.User) (map[int64][32]byte, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}

	inboundsByUser, err := s.nodes.SubscriptionInboundsByUsers(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("nodes.SubscriptionInboundsByUsers: %w", err)
	}

	profilesByConfig, versionByUser, err := s.routing.SubscriptionProfiles(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("routing.SubscriptionProfiles: %w", err)
	}

	preparedByConfig := make(map[int64]*render.Prepared, len(profilesByConfig))
	for cfgID, stored := range profilesByConfig {
		prepared, err := render.Prepare(render.OptionsFromProfile(cfgID, stored, s.publicBase))
		if err != nil {
			return nil, fmt.Errorf("render.Prepare: %w", err)
		}

		preparedByConfig[cfgID] = prepared
	}

	expected := make(map[int64][32]byte, len(userIDs))
	for _, userID := range userIDs {
		u, ok := userByID[userID]
		if !ok {
			continue
		}

		version, ok := versionByUser[userID]
		if !ok {
			continue
		}

		prepared := preparedByConfig[version.ID]
		if prepared == nil {
			continue
		}

		sub, complete, err := fleet.BuildLocalSubscriber(u.SubID, inboundsByUser[userID])
		if err != nil {
			return nil, fmt.Errorf("fleet.BuildLocalSubscriber: %w", err)
		}

		if !complete {
			continue
		}

		p := profilesByConfig[version.ID].Profile
		expected[userID] = prepared.DeliveryDigest(sub, p.TitleFor(u.Name), p.FilenameFor(u.Name), p.UpdateInterval)
	}

	return expected, nil
}
