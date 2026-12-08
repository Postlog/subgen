package render

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/postlog/subgen/internal/mihomo"
)

// splitRuleProviders partitions the config's rule-providers into subscriber-independent
// external entries (precomputed once in Prepare) and authored providers whose URLs carry
// each subscriber's token (rendered per subscriber in buildSections).
func splitRuleProviders(o Options) (map[string]any, []mihomo.RuleProvider) {
	if len(o.Providers) == 0 {
		return nil, nil
	}

	base := strings.TrimRight(o.PublicBase, "/")

	var (
		external map[string]any
		authored []mihomo.RuleProvider
	)

	for _, rp := range o.Providers {
		if rp.Source == mihomo.RuleProviderAuthored {
			authored = append(authored, rp)
			continue
		}

		if external == nil {
			external = map[string]any{}
		}

		file := rp.File()
		providerURL := rp.URL

		if rp.Mirror && base != "" {
			providerURL = base + "/rules/" + url.PathEscape(file)
			if o.ConfigID != 0 {
				providerURL += "?config=" + strconv.FormatInt(o.ConfigID, 10)
			}
		}

		// Mihomo also caches files on the client. A changed source or parser needs a
		// new local path even if a different profile used the same provider name.
		digest := sha256.Sum256([]byte(rp.URL + "\x00" + rp.Format + "\x00" + rp.Behavior))

		entry := map[string]any{
			"type":     "http",
			"behavior": rp.Behavior,
			"url":      providerURL,
			"path":     fmt.Sprintf("./ruleset/%x%s", digest[:16], path.Ext(file)),
		}
		if rp.Format != "" {
			entry["format"] = rp.Format
		}

		if rp.Interval > 0 {
			entry["interval"] = rp.Interval
		}

		external[rp.Name] = entry
	}

	return external, authored
}

func buildAuthoredRuleProviders(provs []mihomo.RuleProvider, publicBase, token string) map[string]any {
	if len(provs) == 0 {
		return nil
	}

	base := strings.TrimRight(publicBase, "/")
	out := make(map[string]any, len(provs))

	for _, rp := range provs {
		out[rp.Name] = authoredProviderEntry(rp, base, token)
	}

	return out
}

func authoredProviderEntry(rp mihomo.RuleProvider, base, token string) map[string]any {
	providerURL := base + "/sub/mihomo/" + url.PathEscape(token) + "/rules/" + url.PathEscape(rp.Name)
	digest := sha256.Sum256([]byte("authored\x00" + providerURL))

	entry := map[string]any{
		"type":     "http",
		"behavior": "classical",
		"format":   "text",
		"url":      providerURL,
		"path":     fmt.Sprintf("./ruleset/%x.txt", digest[:16]),
	}
	if rp.Interval > 0 {
		entry["interval"] = rp.Interval
	}

	return entry
}
