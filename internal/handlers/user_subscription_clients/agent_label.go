package user_subscription_clients

import (
	"strings"

	"github.com/mileusna/useragent"
)

// Clash Mi advertises its platform as a separate product token. Browser UAs
// use compatibility tokens and need a browser parser to identify their product.
func agentLabel(raw string) string {
	products := strings.Fields(raw)
	if len(products) == 0 {
		return raw
	}

	name, version, ok := strings.Cut(products[0], "/")
	if !ok || version == "" {
		return raw
	}

	if strings.EqualFold(name, "ClashMi") {
		label := "Clash Mi " + version

		for _, product := range products[1:] {
			if platform, found := strings.CutPrefix(product, "platform/"); found && platform != "" {
				return label + " · " + platformLabel(platform)
			}
		}

		return label
	}

	if len(products) == 1 {
		return name + " " + version
	}

	if name != "Mozilla" {
		return raw
	}

	ua := useragent.Parse(raw)
	if ua.Name == "" {
		return raw
	}

	label := strings.TrimSpace(ua.Name + " " + ua.Version)
	if ua.OS != "" {
		label += " · " + strings.TrimSpace(ua.OS+" "+ua.OSVersion)
	}

	return label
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
