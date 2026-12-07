package nodes

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

// Resolve all imports against the same panel response before starting the node write.
func (s *Service) resolveVLESS(ctx context.Context, n *entity.Node) error {
	var (
		previous *entity.Node
		imports  []int
	)

	for i, in := range n.Inbounds {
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
			keep := false

			for _, old := range previous.Inbounds {
				if old.ID == in.ID {
					keep = old.Kind == in.Kind && old.Port == in.Port
					break
				}
			}

			if keep {
				continue
			}
		}

		imports = append(imports, i)
	}

	if len(imports) == 0 {
		return nil
	}

	target := entity.PanelTarget{BaseURL: n.PanelBaseURL, BasePath: n.PanelBasePath, Token: n.Token}
	if previous != nil && target.Token == "" {
		target.Token = previous.Token
	}

	readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	rows, err := s.panel.ListInbounds(readCtx, target)
	if err != nil {
		return fmt.Errorf("%w: panel.ListInbounds: %w", entity.ErrVLESSImport, err)
	}

	for _, i := range imports {
		in := &n.Inbounds[i]

		settings, err := importedVLESS(rows, in.Port)
		if err != nil {
			return err
		}

		in.VLESS = settings
		in.ImportVLESS = false
	}

	return nil
}

func importedVLESS(rows []entity.PanelInbound, port int) (*entity.VLESSSettings, error) {
	for _, row := range rows {
		if row.Port != port || row.Protocol != entity.InboundKindVLESS {
			continue
		}

		v := &entity.VLESSSettings{StreamInfo: row.Stream}
		// Xray's raw transport is called tcp in Mihomo.
		if v.Network == "raw" {
			v.Network = "tcp"
		}

		if v.Security == "" {
			v.Security = "none"
		}

		for i, client := range row.Clients {
			if i > 0 && v.Flow != client.Flow {
				return nil, entity.ErrVLESSFlow
			}

			v.Flow = client.Flow
		}

		if err := validateVLESS(v); err != nil {
			return nil, err
		}

		return v, nil
	}

	return nil, entity.ErrVLESSInbound
}

func validateVLESS(v *entity.VLESSSettings) error {
	switch v.Network {
	case entity.NetworkXHTTP:
		switch v.XHTTP.Mode {
		case "", "auto", "stream-one", "stream-up", "packet-up":
		default:
			return entity.ErrVLESSSettings
		}

		if !validateXHTTP(v.XHTTP) {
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

	switch v.PacketEncoding {
	case "", "xudp", "packetaddr":
	default:
		return entity.ErrVLESSSettings
	}

	return nil
}

func validateXHTTP(x entity.XHTTPSettings) bool {
	for _, s := range []string{
		x.XPaddingBytes,
		x.Reuse.MaxConcurrency,
		x.Reuse.MaxConnections,
		x.Reuse.CMaxReuseTimes,
		x.Reuse.HMaxRequestTimes,
		x.Reuse.HMaxReusableSecs,
	} {
		if s != "" && !isNonNegIntOrRange(s) {
			return false
		}
	}

	if x.Reuse.HKeepAlivePeriod != "" && !isNonNegInt(x.Reuse.HKeepAlivePeriod) {
		return false
	}

	return true
}

func isNonNegInt(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0
}

func isNonNegIntOrRange(s string) bool {
	loStr, hiStr, ok := strings.Cut(s, "-")
	if !ok {
		return isNonNegInt(s)
	}

	lo, errLo := strconv.Atoi(loStr)
	hi, errHi := strconv.Atoi(hiStr)

	return errLo == nil && errHi == nil && lo >= 0 && hi >= lo
}
