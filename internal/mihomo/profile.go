package mihomo

import "strings"

// DefaultProxiesInterval is the default core-level refresh cadence (seconds) for
// generated Mihomo proxy-providers when not explicitly supplied.
const DefaultProxiesInterval = 3600

// Profile holds the subscription-profile knobs of one config — how the rendered
// subscription is presented to the client: the profile title (Profile-Title header),
// the download filename (Content-Disposition), the client app's auto-update interval in
// hours (Profile-Update-Interval), and ProxiesInterval in seconds (core-level refresh
// cadence for generated proxy-providers while the tunnel is up).
type Profile struct {
	HideGlobal          bool
	BlockUnsupportedUDP bool
	Title               string
	Filename            string
	UpdateInterval      int // hours (app-level Profile-Update-Interval)
	ProxiesInterval     int // seconds (core-level proxy-provider refresh interval)
}

// TitleFor is shared by the subscription header and the installation deeplink.
func (p Profile) TitleFor(username string) string { return strings.TrimSpace(p.Title + " " + username) }

// FilenameFor treats every character in the configured prefix as literal.
func (p Profile) FilenameFor(username string) string {
	if p.Filename == "" {
		return username + ".yaml"
	}

	return p.Filename + "_" + username + ".yaml"
}
