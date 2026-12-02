package render

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// ruleProviders renders the mihomo rule-providers block. Mirrored providers point
// at subgen's own /rules/<name><ext> endpoint; others use the upstream URL.
func ruleProviders(o Options) map[string]any {
	if len(o.Providers) == 0 {
		return nil
	}

	base := strings.TrimRight(o.PublicBase, "/")
	out := map[string]any{}

	for _, rp := range o.Providers {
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

		out[rp.Name] = entry
	}

	return out
}
