//go:build apitest

package api

// The Config* types and the request bodies here are hand-rolled / plain maps —
// independent of the server's generated types — so the apitest exercises the real wire
// contract (field names, request mapping) as a black box.

// ConfigRef is a PolicyRef on the wire: a built-in kind carries nothing extra; an
// inbound ref carries the (real) inbound id; a group ref carries the INDEX of the
// referenced group in the groups array (ids never leave the backend).
type ConfigRef struct {
	Kind      string `json:"kind"`
	InboundID *int64 `json:"inboundId,omitempty"`
	GroupIdx  *int   `json:"groupIdx,omitempty"`
}

// ConfigChild is a sub-rule of a logical rule (AND/OR/NOT) on the wire, recursive. It is a
// matcher with NO target (a child of a logical rule carries none): a leaf carries its
// payload in Value (or ProviderIdx for RULE-SET); a nested logical child carries its own
// Children. The full rule shape (MihomoRule) also allows a target, but a sub-rule omits it.
type ConfigChild struct {
	NoResolve   bool          `json:"noResolve,omitempty"`
	Type        string        `json:"type"`
	Value       string        `json:"value,omitempty"`
	ProviderIdx *int          `json:"providerIdx,omitempty"`
	Children    []ConfigChild `json:"children,omitempty"`
}

// ConfigRule is one top-level routing rule for read/save. For RULE-SET the rule-provider
// is referenced by ProviderIdx (index into the providers array — ids never leave the
// backend); Value stays empty. Other types carry their payload in Value. A top-level rule
// always carries a Target; a logical rule (AND/OR/NOT) carries its sub-rule tree in Children.
type ConfigRule struct {
	Type        string        `json:"type"`
	Value       string        `json:"value"`
	ProviderIdx *int          `json:"providerIdx,omitempty"`
	NoResolve   bool          `json:"noResolve"`
	Target      ConfigRef     `json:"target"`
	Children    []ConfigChild `json:"children,omitempty"`
}

// ConfigGroup is one proxy-group for read/save. interval/tolerance/lazy are optional
// (sent only for the types that use them; omitted → the server stores NULL).
type ConfigGroup struct {
	Name      string      `json:"name"`
	Type      string      `json:"type"`
	URL       string      `json:"url"`
	Interval  *int        `json:"interval,omitempty"`
	Tolerance *int        `json:"tolerance,omitempty"`
	Lazy      *bool       `json:"lazy,omitempty"`
	Members   []ConfigRef `json:"members"`
}

// ConfigMatcher is one matcher in an authored rule-provider's list on the wire.
type ConfigMatcher struct {
	Type      string          `json:"type"`
	Value     string          `json:"value,omitempty"`
	NoResolve bool            `json:"noResolve,omitempty"`
	Children  []ConfigMatcher `json:"children,omitempty"`
}

// ConfigProvider is one rule-provider for read/save. Source is optional on the wire and
// defaults to "external" on the server when omitted.
type ConfigProvider struct {
	Name           string          `json:"name"`
	Source         string          `json:"source,omitempty"`
	Behavior       string          `json:"behavior"`
	Format         string          `json:"format"`
	URL            string          `json:"url"`
	Interval       int             `json:"interval"`
	Mirror         bool            `json:"mirror"`
	MirrorInterval int             `json:"mirrorInterval"`
	Matchers       []ConfigMatcher `json:"matchers,omitempty"`
}

// Config is the whole mihomo routing config (read via ReadConfig, posted via
// SaveConfig). The profile* fields are required by the save schema, so they are sent
// unconditionally (no omitempty) — a zero value reads back as the server default.
type Config struct {
	HideGlobal            bool             `json:"hideGlobal,omitempty"`
	BlockUnsupportedUDP   bool             `json:"blockUnsupportedUDP,omitempty"`
	Rules                 []ConfigRule     `json:"rules"`
	Groups                []ConfigGroup    `json:"groups"`
	Providers             []ConfigProvider `json:"providers"`
	BaseYAML              string           `json:"baseYAML"`
	ProfileTitle          string           `json:"profileTitle"`
	Filename              string           `json:"filename"`
	ProfileUpdateInterval int              `json:"profileUpdateInterval"`
	ProxiesInterval       int              `json:"proxiesInterval"`
}

// ReadConfig GETs /admin/api/config/mihomo.
func (c *Client) ReadConfig() (Config, error) {
	var cfg Config

	if err := c.getJSON("/admin/api/config/mihomo", &cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// SaveConfig POSTs /admin/api/config/mihomo/save with the whole config document and
// maps the response into a Result. The schema marks groups/rules/providers (and each
// group's members) as required arrays, and the server's decoder rejects a JSON `null`
// for them — which is what a nil Go slice encodes to — so a partially-built config is
// normalised to send empty arrays instead. The profile knobs are likewise defaulted to
// valid values (the server now validates them), so a case not exercising profile
// validation still passes through to the behaviour under test.
func (c *Client) SaveConfig(cfg Config) (Result, error) {
	if cfg.Rules == nil {
		cfg.Rules = []ConfigRule{}
	}

	if cfg.Providers == nil {
		cfg.Providers = []ConfigProvider{}
	}

	groups := make([]ConfigGroup, len(cfg.Groups))
	for i, g := range cfg.Groups {
		if g.Members == nil {
			g.Members = []ConfigRef{}
		}

		groups[i] = g
	}

	cfg.Groups = groups

	if cfg.ProfileTitle == "" {
		cfg.ProfileTitle = "Freedom"
	}

	if cfg.Filename == "" {
		cfg.Filename = "freedom.yaml"
	}

	if cfg.ProfileUpdateInterval <= 0 {
		cfg.ProfileUpdateInterval = 1
	}

	if cfg.ProxiesInterval <= 0 {
		cfg.ProxiesInterval = 3600
	}

	return c.post("/admin/api/config/mihomo/save", cfg)
}

// SaveConfigRaw POSTs an arbitrary JSON body to the save endpoint (for malformed-JSON
// and invalid-base-YAML cases the typed Config can't express). Returns the Result.
func (c *Client) SaveConfigRaw(body []byte) (Result, error) {
	resp, err := c.PostRaw("/admin/api/config/mihomo/save", "application/json", body)
	if err != nil {
		return Result{}, err
	}

	return decodeResult(resp.Body)
}

// Schema is the static mihomo-config UI taxonomy (GET .../schema), decoded as a
// generic map so callers can assert on well-known keys and their ordering.
type Schema map[string]any

// Schema GETs /admin/api/config/mihomo/schema.
func (c *Client) Schema() (Schema, error) {
	var schema Schema

	if err := c.getJSON("/admin/api/config/mihomo/schema", &schema); err != nil {
		return nil, err
	}

	return schema, nil
}

// CheckProvider POSTs /admin/api/config/mihomo/provider/check (a read-only reachability
// probe of a rule-provider URL).
func (c *Client) CheckProvider(url, format string) (Result, error) {
	return c.post("/admin/api/config/mihomo/provider/check", map[string]string{"url": url, "format": format})
}

// CheckProviderRaw POSTs an arbitrary body to the provider-check endpoint (for the
// malformed-JSON case) and returns the Result.
func (c *Client) CheckProviderRaw(body []byte) (Result, error) {
	resp, err := c.PostRaw("/admin/api/config/mihomo/provider/check", "application/json", body)
	if err != nil {
		return Result{}, err
	}

	return decodeResult(resp.Body)
}
