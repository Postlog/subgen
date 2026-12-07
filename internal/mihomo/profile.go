package mihomo

import "strings"

// Profile holds the subscription-profile knobs of one config — how the rendered
// subscription is presented to the client: the profile title (Profile-Title header),
// the download filename (Content-Disposition) and the client's auto-update interval in
// hours (Profile-Update-Interval). The values are operator-set and validated on save;
// there are no code defaults — an unconfigured config carries a zero Profile.
type Profile struct {
	HideGlobal          bool
	BlockUnsupportedUDP bool
	Title               string
	Filename            string
	UpdateInterval      int // hours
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
