// Package useragent provides shared User-Agent label parsing and header sanitization
// for subscription delivery records (used by /sub, admin API, and MCP tools).
package useragent

import (
	"strings"
	"unicode"
	"unicode/utf8"

	uaParser "github.com/mileusna/useragent"
)

const (
	// MaxUserAgentBytes bounds stored User-Agent headers from /sub requests.
	MaxUserAgentBytes = 256
	// MaxHWIDBytes bounds stored X-HWID headers from /sub requests.
	MaxHWIDBytes = 128
)

// SanitizeHeader strips control and Unicode format (including BiDi override) runes,
// trims surrounding whitespace, and truncates to at most maxBytes on a UTF-8 rune boundary.
func SanitizeHeader(raw string, maxBytes int) string {
	var b strings.Builder

	trimmed := strings.TrimSpace(raw)
	if maxBytes > 0 && len(trimmed) < maxBytes {
		b.Grow(len(trimmed))
	} else if maxBytes > 0 {
		b.Grow(maxBytes)
	}

	for _, r := range trimmed {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			continue
		}

		rLen := utf8.RuneLen(r)
		if rLen < 0 {
			continue
		}

		if maxBytes > 0 && b.Len()+rLen > maxBytes {
			break
		}

		b.WriteRune(r)
	}

	return strings.TrimSpace(b.String())
}

// Label derives a human-readable client label and platform from a User-Agent string.
// Clash Mi advertises its platform as a separate product token; browser UAs use
// compatibility tokens and are parsed via mileusna/useragent.
func Label(raw string) (label, platform string) {
	products := strings.Fields(raw)
	if len(products) == 0 {
		return raw, ""
	}

	name, version, ok := strings.Cut(products[0], "/")
	if !ok || version == "" {
		return raw, ""
	}

	if strings.EqualFold(name, "ClashMi") {
		label := "Clash Mi " + version

		for _, product := range products[1:] {
			if platform, found := strings.CutPrefix(product, "platform/"); found && platform != "" {
				return label, platformLabel(platform)
			}
		}

		return label, ""
	}

	if len(products) == 1 {
		return name + " " + version, ""
	}

	if name != "Mozilla" {
		return raw, ""
	}

	ua := uaParser.Parse(raw)
	if ua.Name == "" {
		return raw, ""
	}

	return strings.TrimSpace(ua.Name + " " + ua.Version), strings.TrimSpace(ua.OS + " " + ua.OSVersion)
}

func platformLabel(platform string) string {
	switch platform {
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	case "macos":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return platform
	}
}
