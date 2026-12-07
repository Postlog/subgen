package xui

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/postlog/subgen/internal/entity"
)

// panelOptionRule maps one or more 3x-ui streamSettings JSON paths onto a single
// Mihomo proxy option (dot-path key + scalar type). Adding a new panel-synced option
// only requires appending a rule here.
type panelOptionRule struct {
	Network   string                 // "" = any network, or a specific transport (e.g. "xhttp")
	Sources   []string               // dot-paths in 3x-ui streamSettings; later non-empty source wins
	TargetKey string                 // Mihomo proxy option dot-path
	Type      entity.ProxyOptionType // string | int | bool
}

var panelOptionRules = []panelOptionRule{
	{
		Network:   entity.NetworkXHTTP,
		Sources:   []string{"xhttpSettings.xPaddingBytes", "xhttpSettings.extra.xPaddingBytes"},
		TargetKey: "xhttp-opts.x-padding-bytes",
		Type:      entity.ProxyOptionString,
	},
	{
		Network:   entity.NetworkXHTTP,
		Sources:   []string{"xhttpSettings.xmux.maxConcurrency", "xhttpSettings.extra.xmux.maxConcurrency"},
		TargetKey: "xhttp-opts.reuse-settings.max-concurrency",
		Type:      entity.ProxyOptionString,
	},
	{
		Network:   entity.NetworkXHTTP,
		Sources:   []string{"xhttpSettings.xmux.maxConnections", "xhttpSettings.extra.xmux.maxConnections"},
		TargetKey: "xhttp-opts.reuse-settings.max-connections",
		Type:      entity.ProxyOptionString,
	},
	{
		Network:   entity.NetworkXHTTP,
		Sources:   []string{"xhttpSettings.xmux.cMaxReuseTimes", "xhttpSettings.extra.xmux.cMaxReuseTimes"},
		TargetKey: "xhttp-opts.reuse-settings.c-max-reuse-times",
		Type:      entity.ProxyOptionString,
	},
	{
		Network:   entity.NetworkXHTTP,
		Sources:   []string{"xhttpSettings.xmux.hMaxRequestTimes", "xhttpSettings.extra.xmux.hMaxRequestTimes"},
		TargetKey: "xhttp-opts.reuse-settings.h-max-request-times",
		Type:      entity.ProxyOptionString,
	},
	{
		Network:   entity.NetworkXHTTP,
		Sources:   []string{"xhttpSettings.xmux.hMaxReusableSecs", "xhttpSettings.extra.xmux.hMaxReusableSecs"},
		TargetKey: "xhttp-opts.reuse-settings.h-max-reusable-secs",
		Type:      entity.ProxyOptionString,
	},
	{
		Network:   entity.NetworkXHTTP,
		Sources:   []string{"xhttpSettings.xmux.hKeepAlivePeriod", "xhttpSettings.extra.xmux.hKeepAlivePeriod"},
		TargetKey: "xhttp-opts.reuse-settings.h-keep-alive-period",
		Type:      entity.ProxyOptionInt,
	},
}

// managedPanelOptionKeys returns all target keys owned by panelOptionRules.
func managedPanelOptionKeys() []string {
	keys := make([]string, 0, len(panelOptionRules))
	seen := make(map[string]bool, len(panelOptionRules))

	for _, r := range panelOptionRules {
		if !seen[r.TargetKey] {
			seen[r.TargetKey] = true
			keys = append(keys, r.TargetKey)
		}
	}

	return keys
}

// extractPanelOptions reads all panel-mapped options from raw streamSettings JSON.
func extractPanelOptions(network string, rawStream json.RawMessage) []entity.ProxyOption {
	root, ok := decodeJSONMap(rawStream)
	if !ok {
		return nil
	}

	var opts []entity.ProxyOption

	for _, rule := range panelOptionRules {
		if rule.Network != "" && rule.Network != network {
			continue
		}

		var val string

		for _, src := range rule.Sources {
			if found, ok := lookupJSONPath(root, src); ok {
				val = found
			}
		}

		if val == "" {
			continue
		}

		opts = append(opts, entity.ProxyOption{
			Key:   rule.TargetKey,
			Type:  rule.Type,
			Value: val,
		})
	}

	return opts
}

// decodeJSONMap unwraps a JSON object (or JSON-encoded object string) into a map using
// json.Number so integers keep their exact formatting.
func decodeJSONMap(raw json.RawMessage) (map[string]any, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" || string(raw) == `""` {
		return nil, false
	}

	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, false
		}

		s = strings.TrimSpace(s)
		if s == "" {
			return nil, false
		}

		raw = []byte(s)
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return nil, false
	}

	return m, true
}

// lookupJSONPath walks a dot-separated path in a decoded JSON map. If an intermediate
// value is a JSON-encoded string (such as 3x-ui's xhttpSettings.extra), it is unwrapped
// transparently.
func lookupJSONPath(root map[string]any, path string) (string, bool) {
	parts := strings.Split(path, ".")
	cur := any(root)

	for _, part := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			s, isStr := cur.(string)
			if !isStr {
				return "", false
			}

			unwrapped, ok := decodeJSONMap([]byte(s))
			if !ok {
				return "", false
			}

			m = unwrapped
		}

		next, exists := m[part]
		if !exists || next == nil {
			return "", false
		}

		cur = next
	}

	switch v := cur.(type) {
	case string:
		s := strings.TrimSpace(v)
		return s, s != ""
	case json.Number:
		s := strings.TrimSpace(v.String())
		return s, s != ""
	case bool:
		return strconv.FormatBool(v), true
	default:
		return "", false
	}
}
