package nodes

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

// ImportVLESS reads one VLESS inbound from the target 3x-ui panel and merges panel-mapped
// options with any manual client-only options supplied in req.Options.
func (s *Service) ImportVLESS(ctx context.Context, req entity.VLESSImportRequest) (*entity.VLESSSettings, []entity.ProxyOption, error) {
	if req.Port < 1 || req.Port > 65535 {
		return nil, nil, entity.ErrValidationInboundPort
	}

	var (
		target entity.PanelTarget
		prev   *entity.Node
	)

	if req.NodeID > 0 && (req.Token == "" || req.ProxyIDs == nil) {
		var err error

		prev, err = s.nodes.Get(ctx, req.NodeID)
		if err != nil {
			return nil, nil, fmt.Errorf("nodes.Get: %w", err)
		}
	}

	if req.Token == "" && prev != nil {
		// When reusing a stored 3x-ui token, the endpoint must match the stored node
		// (or be omitted to default to it); redirecting the stored token to a different
		// URL or base path is refused.
		if req.PanelBaseURL != "" {
			if !validPanelURL(req.PanelBaseURL) {
				return nil, nil, entity.ErrValidationPanelURL
			}

			if canonicalPanelURL(req.PanelBaseURL) != canonicalPanelURL(prev.PanelBaseURL) {
				return nil, nil, entity.ErrValidationPanelTokenRequired
			}
		}

		if req.PanelBasePath != "" {
			p := req.PanelBasePath
			if !strings.HasPrefix(p, "/") {
				p = "/" + p
			}

			if !validPanelBasePath(p) {
				return nil, nil, entity.ErrValidationBasePath
			}

			if canonicalPanelPath(p) != canonicalPanelPath(prev.PanelBasePath) {
				return nil, nil, entity.ErrValidationPanelTokenRequired
			}
		}

		target = entity.PanelTarget{BaseURL: prev.PanelBaseURL, BasePath: prev.PanelBasePath, Token: prev.Token}
	} else {
		if !validPanelURL(req.PanelBaseURL) {
			return nil, nil, entity.ErrValidationPanelURL
		}

		if req.PanelBasePath == "" {
			return nil, nil, entity.ErrValidationBasePath
		}

		if !strings.HasPrefix(req.PanelBasePath, "/") {
			req.PanelBasePath = "/" + req.PanelBasePath
		}

		if !validPanelBasePath(req.PanelBasePath) {
			return nil, nil, entity.ErrValidationBasePath
		}

		target = entity.PanelTarget{BaseURL: req.PanelBaseURL, BasePath: req.PanelBasePath, Token: req.Token}
	}

	if req.ProxyIDs == nil && prev != nil {
		target.ProxyURLs = prev.ProxyURLs
	}

	if req.ProxyIDs != nil && s.proxies != nil {
		urls, err := s.proxies.EnabledURLsByIDs(ctx, req.ProxyIDs)
		if err != nil {
			return nil, nil, fmt.Errorf("proxies.EnabledURLsByIDs: %w", err)
		}

		target.ProxyURLs = urls
	}

	readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	rows, err := s.panel.ListInbounds(readCtx, target)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: panel.ListInbounds: %w", entity.ErrVLESSImport, err)
	}

	settings, panelOpts, managedKeys, err := importedVLESS(rows, req.Port)
	if err != nil {
		return nil, nil, err
	}

	merged := mergePanelOptions(req.Options, panelOpts, managedKeys)

	return settings, merged, nil
}

// Resolve all imports against the same panel response before starting the node write.
func (s *Service) resolveVLESS(ctx context.Context, n *entity.Node, previous *entity.Node) error {
	var imports []int

	for i := range n.Inbounds {
		in := &n.Inbounds[i]
		if in.Kind != entity.InboundKindVLESS {
			if in.VLESS != nil || in.ImportVLESS {
				return entity.ErrVLESSSettings
			}

			continue
		}

		if in.VLESS != nil {
			if in.ImportVLESS {
				return entity.ErrVLESSSettings
			}

			if err := validateVLESS(in.VLESS); err != nil {
				return err
			}

			continue
		}

		if n.ID > 0 && previous == nil {
			var err error

			previous, err = s.nodes.Get(ctx, n.ID)
			if err != nil {
				return fmt.Errorf("nodes.Get: %w", err)
			}
		}

		if previous != nil && in.ID > 0 && !in.ImportVLESS {
			var matched *entity.Inbound

			for j := range previous.Inbounds {
				if previous.Inbounds[j].ID == in.ID {
					if previous.Inbounds[j].Kind == in.Kind && previous.Inbounds[j].Port == in.Port {
						matched = &previous.Inbounds[j]
					}

					break
				}
			}

			if matched != nil {
				// Preserve stored core VLESS settings while allowing custom options edits.
				if in.Options != nil && matched.VLESS != nil {
					copied := *matched.VLESS
					in.VLESS = &copied
				}

				continue
			}
		}

		imports = append(imports, i)
	}

	if len(imports) == 0 {
		return nil
	}

	target := entity.PanelTarget{BaseURL: n.PanelBaseURL, BasePath: n.PanelBasePath, Token: n.Token, ProxyURLs: n.ProxyURLs}
	if previous != nil {
		if target.Token == "" {
			target.Token = previous.Token
		}

		if n.ProxyIDs == nil && len(target.ProxyURLs) == 0 {
			target.ProxyURLs = previous.ProxyURLs
		}
	}

	readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	rows, err := s.panel.ListInbounds(readCtx, target)
	if err != nil {
		return fmt.Errorf("%w: panel.ListInbounds: %w", entity.ErrVLESSImport, err)
	}

	for _, i := range imports {
		in := &n.Inbounds[i]

		settings, panelOpts, managedKeys, err := importedVLESS(rows, in.Port)
		if err != nil {
			return err
		}

		in.VLESS = settings
		in.ImportVLESS = false

		baseOpts := in.Options
		if baseOpts == nil && previous != nil && in.ID > 0 {
			for _, old := range previous.Inbounds {
				if old.ID == in.ID {
					baseOpts = old.Options
					break
				}
			}
		}

		in.Options = mergePanelOptions(baseOpts, panelOpts, managedKeys)
		if err := validateInboundOptions(in.Options); err != nil {
			return err
		}
	}

	return nil
}

func importedVLESS(rows []entity.PanelInbound, port int) (*entity.VLESSSettings, []entity.ProxyOption, []string, error) {
	for _, row := range rows {
		if row.Port != port || row.Protocol != entity.InboundKindVLESS {
			continue
		}

		stream := row.Stream
		panelOpts := stream.Options
		managedKeys := stream.ManagedOptionKeys
		stream.Options = nil
		stream.ManagedOptionKeys = nil

		v := &entity.VLESSSettings{StreamInfo: stream}
		// Xray's raw transport is called tcp in Mihomo.
		if v.Network == "raw" {
			v.Network = "tcp"
		}

		if v.Security == "" {
			v.Security = "none"
		}

		for i, client := range row.Clients {
			if i > 0 && v.Flow != client.Flow {
				return nil, nil, nil, entity.ErrVLESSFlow
			}

			v.Flow = client.Flow
		}

		if err := validateVLESS(v); err != nil {
			return nil, nil, nil, err
		}

		return v, panelOpts, managedKeys, nil
	}

	return nil, nil, nil, entity.ErrVLESSInbound
}

// mergePanelOptions replaces all panel-managed option keys with the freshly imported values
// while preserving manual client-only options (keys outside managedKeys).
func mergePanelOptions(existing, imported []entity.ProxyOption, managedKeys []string) []entity.ProxyOption {
	managed := make(map[string]bool, len(managedKeys)+len(imported))
	for _, k := range managedKeys {
		managed[k] = true
	}

	out := make([]entity.ProxyOption, 0, len(imported)+len(existing))
	for _, opt := range imported {
		managed[opt.Key] = true
		out = append(out, opt)
	}

	for _, opt := range existing {
		if !managed[opt.Key] {
			out = append(out, opt)
		}
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

func validateVLESS(v *entity.VLESSSettings) error {
	switch v.Network {
	case entity.NetworkXHTTP:
		switch v.XHTTP.Mode {
		case "", "auto", "stream-one", "stream-up", "packet-up":
		default:
			return entity.ErrVLESSSettings
		}
	case "tcp", "ws", "grpc":
	default:
		return entity.ErrVLESSSettings
	}

	switch v.Security {
	case "none":
	case "tls":
		if v.SNI != "" && !isHostOrIP(v.SNI) {
			return entity.ErrVLESSSettings
		}
	case "reality":
		key, err := base64.RawURLEncoding.DecodeString(v.PublicKey)

		short, shortErr := hex.DecodeString(v.ShortID)
		if err != nil || len(key) != 32 || shortErr != nil || len(short) > 8 || !isHostOrIP(v.ServerName) {
			return entity.ErrVLESSSettings
		}
	default:
		return entity.ErrVLESSSettings
	}

	if v.Flow != "" && (v.Flow != "xtls-rprx-vision" || v.Network != "tcp" || v.Security == "none") {
		return entity.ErrVLESSSettings
	}

	return nil
}
