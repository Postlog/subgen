package xuipanel

import (
	"context"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/postlog/subgen/internal/entity"
)

const (
	// MinimumVersion is the first 3x-ui release with multi-inbound client identities.
	MinimumVersion      = "v3.1.0"
	bulkVersion         = "v3.2.0"
	nextUnverifiedMinor = "v3.13.0"
)

// Each field is the implementation of one subgen operation for this panel API.
// PanelVersion is the bootstrap call shared by all supported releases.
// An adapter for an incompatible wire format can replace a single field.
type operations struct {
	listInbounds   func(context.Context, entity.PanelTarget) ([]entity.PanelInbound, error)
	inboundOptions func(context.Context, entity.PanelTarget) ([]entity.PanelInbound, error)
	clientBinding  func(context.Context, entity.PanelTarget, string) (entity.PanelClient, []int, error)
	addClient      func(context.Context, entity.PanelTarget, []int, entity.ClientSpec) error
	delClient      func(context.Context, entity.PanelTarget, string) error
	createClients  func(context.Context, entity.PanelTarget, []entity.ClientSpec, int) ([]string, error)
	attachClients  func(context.Context, entity.PanelTarget, []string, int) ([]string, error)
}

func (s *Service) operationsFor(version string) (operations, error) {
	v := "v" + strings.TrimPrefix(version, "v")

	validRelease := semver.IsValid(v) && semver.Prerelease(v) == "" && semver.Canonical(v) == strings.TrimSuffix(v, semver.Build(v))
	if !validRelease || semver.Compare(v, MinimumVersion) < 0 || semver.Compare(v, nextUnverifiedMinor) >= 0 {
		return operations{}, &entity.PanelVersionError{Reported: version, Minimum: MinimumVersion, Before: nextUnverifiedMinor}
	}

	ops := operations{
		listInbounds:   s.client.ListInbounds,
		inboundOptions: s.client.InboundOptions,
		clientBinding:  s.client.ClientBinding,
		addClient:      s.client.AddClient,
		delClient:      s.client.DelClient,
		createClients:  s.createIndividually,
		attachClients:  s.attachIndividually,
	}
	if semver.Compare(v, bulkVersion) >= 0 {
		ops.createClients = s.client.CreateClients
		ops.attachClients = s.client.AttachClients
	}

	return ops, nil
}
