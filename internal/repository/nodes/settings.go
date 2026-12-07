package nodes

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/postlog/subgen/internal/entity"
)

type proxyOptionDTO struct {
	Key   string `json:"key"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

// vlessSettingsDTO is the persistence shape of a VLESS inbound in node_inbounds.settings.
// Field names match the historical untagged entity.VLESSSettings JSON layout so existing
// rows read seamlessly; legacy PR #147 fields (PacketEncoding, XHTTP.XPaddingBytes,
// XHTTP.Reuse) are read-only and migrated into Options on load.
type vlessSettingsDTO struct {
	Network        string                `json:"Network,omitempty"`
	Security       string                `json:"Security,omitempty"`
	PublicKey      string                `json:"PublicKey,omitempty"`
	ShortID        string                `json:"ShortID,omitempty"`
	ServerName     string                `json:"ServerName,omitempty"`
	Fingerprint    string                `json:"Fingerprint,omitempty"`
	SNI            string                `json:"SNI,omitempty"`
	ALPN           []string              `json:"ALPN,omitempty"`
	WSPath         string                `json:"WSPath,omitempty"`
	WSHost         string                `json:"WSHost,omitempty"`
	GRPCService    string                `json:"GRPCService,omitempty"`
	XHTTP          vlessXHTTPSettingsDTO `json:"XHTTP,omitzero"`
	Flow           string                `json:"Flow,omitempty"`
	Options        []proxyOptionDTO      `json:"options,omitempty"`
	PacketEncoding string                `json:"PacketEncoding,omitempty"` // legacy read-compat
}

type vlessXHTTPSettingsDTO struct {
	Path          string                   `json:"Path,omitempty"`
	Host          string                   `json:"Host,omitempty"`
	Mode          string                   `json:"Mode,omitempty"`
	XPaddingBytes string                   `json:"XPaddingBytes,omitempty"` // legacy read-compat
	Reuse         *vlessXHTTPReuseLegacyDO `json:"Reuse,omitempty"`         // legacy read-compat
}

type vlessXHTTPReuseLegacyDO struct {
	MaxConcurrency   string `json:"MaxConcurrency,omitempty"`
	MaxConnections   string `json:"MaxConnections,omitempty"`
	CMaxReuseTimes   string `json:"CMaxReuseTimes,omitempty"`
	HMaxRequestTimes string `json:"HMaxRequestTimes,omitempty"`
	HMaxReusableSecs string `json:"HMaxReusableSecs,omitempty"`
	HKeepAlivePeriod string `json:"HKeepAlivePeriod,omitempty"`
}

// hysteria2SettingsDTO is the persistence shape of a hysteria2 inbound's creds — the JSON
// stored in node_inbounds.settings. It lives here, at the storage boundary, so the entity
// (entity.Hysteria2Settings) carries no serialization tags.
type hysteria2SettingsDTO struct {
	Password     string           `json:"password"`
	Obfs         string           `json:"obfs,omitempty"`
	ObfsPassword string           `json:"obfs_password,omitempty"`
	SNI          string           `json:"sni,omitempty"`
	Up           string           `json:"up,omitempty"`
	Down         string           `json:"down,omitempty"`
	Options      []proxyOptionDTO `json:"options,omitempty"`
}

// inboundKindSettings maps an inbound to its stored columns: its `kind` (passed through —
// callers always set an explicit kind) and its settings blob. Legacy VLESS rows may have no settings.
func inboundKindSettings(in entity.Inbound) (kind string, settings sql.NullString) {
	kind = in.Kind

	if in.Kind == entity.InboundKindVLESS && (in.VLESS != nil || in.Options != nil) {
		dto := vlessSettingsDTO{
			Options: optionsToDTO(in.Options),
		}
		if v := in.VLESS; v != nil {
			dto.Network = v.Network
			dto.Security = v.Security
			dto.PublicKey = v.PublicKey
			dto.ShortID = v.ShortID
			dto.ServerName = v.ServerName
			dto.Fingerprint = v.Fingerprint
			dto.SNI = v.SNI
			dto.ALPN = v.ALPN
			dto.WSPath = v.WSPath
			dto.WSHost = v.WSHost
			dto.GRPCService = v.GRPCService
			dto.XHTTP = vlessXHTTPSettingsDTO{Path: v.XHTTP.Path, Host: v.XHTTP.Host, Mode: v.XHTTP.Mode}
			dto.Flow = v.Flow
		}

		b, _ := json.Marshal(dto)
		settings = sql.NullString{String: string(b), Valid: true}
	}

	if in.Kind == entity.InboundKindHysteria2 && in.Hysteria2 != nil {
		//nolint:gosec // G117: the hysteria2 password is intentionally persisted in the settings blob
		b, _ := json.Marshal(hysteria2SettingsDTO{
			Password: in.Hysteria2.Password, Obfs: in.Hysteria2.Obfs, ObfsPassword: in.Hysteria2.ObfsPassword,
			SNI: in.Hysteria2.SNI, Up: in.Hysteria2.Up, Down: in.Hysteria2.Down,
			Options: optionsToDTO(in.Options),
		})
		settings = sql.NullString{String: string(b), Valid: true}
	}

	return kind, settings
}

// applyKindSettings decodes a stored (kind, settings) pair onto an inbound.
func applyKindSettings(in *entity.Inbound, kind string, settings sql.NullString) error {
	in.Kind = kind
	if kind == entity.InboundKindVLESS && settings.Valid && settings.String != "" {
		var dto vlessSettingsDTO
		if err := json.Unmarshal([]byte(settings.String), &dto); err != nil {
			return fmt.Errorf("json.Unmarshal: %w", err)
		}

		if dto.Network != "" || dto.Security != "" {
			in.VLESS = &entity.VLESSSettings{
				Flow: dto.Flow,
				StreamInfo: entity.StreamInfo{
					Network: dto.Network, Security: dto.Security,
					PublicKey: dto.PublicKey, ShortID: dto.ShortID,
					ServerName: dto.ServerName, Fingerprint: dto.Fingerprint,
					SNI: dto.SNI, ALPN: dto.ALPN,
					WSPath: dto.WSPath, WSHost: dto.WSHost, GRPCService: dto.GRPCService,
					XHTTP: entity.XHTTPSettings{Path: dto.XHTTP.Path, Host: dto.XHTTP.Host, Mode: dto.XHTTP.Mode},
				},
			}
		}

		in.Options = appendLegacyVLESSOptions(optionsFromDTO(dto.Options), dto)
	}

	if kind == entity.InboundKindHysteria2 && settings.Valid && settings.String != "" {
		var dto hysteria2SettingsDTO
		if err := json.Unmarshal([]byte(settings.String), &dto); err != nil {
			return fmt.Errorf("json.Unmarshal: %w", err)
		}

		in.Hysteria2 = &entity.Hysteria2Settings{
			Password: dto.Password, Obfs: dto.Obfs, ObfsPassword: dto.ObfsPassword,
			SNI: dto.SNI, Up: dto.Up, Down: dto.Down,
		}
		in.Options = optionsFromDTO(dto.Options)
	}

	return nil
}

func optionsToDTO(opts []entity.ProxyOption) []proxyOptionDTO {
	if len(opts) == 0 {
		return nil
	}

	out := make([]proxyOptionDTO, len(opts))
	for i, o := range opts {
		t := string(o.Type)
		if t == "" {
			t = string(entity.ProxyOptionString)
		}

		out[i] = proxyOptionDTO{Key: o.Key, Type: t, Value: o.Value}
	}

	return out
}

func optionsFromDTO(dtos []proxyOptionDTO) []entity.ProxyOption {
	if len(dtos) == 0 {
		return nil
	}

	out := make([]entity.ProxyOption, len(dtos))
	for i, d := range dtos {
		t := entity.ProxyOptionType(d.Type)
		if t == "" {
			t = entity.ProxyOptionString
		}

		out[i] = entity.ProxyOption{Key: d.Key, Type: t, Value: d.Value}
	}

	return out
}

// appendLegacyVLESSOptions lifts pre-options PR #147 fields (PacketEncoding,
// XHTTP.XPaddingBytes, XHTTP.Reuse.*) into Options when not already present.
func appendLegacyVLESSOptions(opts []entity.ProxyOption, dto vlessSettingsDTO) []entity.ProxyOption {
	present := make(map[string]bool, len(opts))
	for _, o := range opts {
		present[o.Key] = true
	}

	add := func(key string, typ entity.ProxyOptionType, raw string) {
		val := strings.TrimSpace(raw)
		if val == "" || present[key] {
			return
		}

		present[key] = true
		opts = append(opts, entity.ProxyOption{Key: key, Type: typ, Value: val})
	}

	add("packet-encoding", entity.ProxyOptionString, dto.PacketEncoding)
	add("xhttp-opts.x-padding-bytes", entity.ProxyOptionString, dto.XHTTP.XPaddingBytes)

	if r := dto.XHTTP.Reuse; r != nil {
		add("xhttp-opts.reuse-settings.max-concurrency", entity.ProxyOptionString, r.MaxConcurrency)
		add("xhttp-opts.reuse-settings.max-connections", entity.ProxyOptionString, r.MaxConnections)
		add("xhttp-opts.reuse-settings.c-max-reuse-times", entity.ProxyOptionString, r.CMaxReuseTimes)
		add("xhttp-opts.reuse-settings.h-max-request-times", entity.ProxyOptionString, r.HMaxRequestTimes)
		add("xhttp-opts.reuse-settings.h-max-reusable-secs", entity.ProxyOptionString, r.HMaxReusableSecs)
		add("xhttp-opts.reuse-settings.h-keep-alive-period", entity.ProxyOptionInt, r.HKeepAlivePeriod)
	}

	return opts
}
