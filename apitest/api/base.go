//go:build apitest

package api

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/postlog/subgen/internal/clients/xui"
	"github.com/postlog/subgen/internal/entity"
)

// Ctx is the shared background context for the direct-panel (xui) probing calls.
var Ctx = context.Background()

// SkipUnlessConfigured skips a panel-dependent suite/test unless the docker panels are
// wired up via env (the Makefile sets these after `docker compose up`). A suite that
// provisions onto a panel calls this in its runner; a test that needs no panel (login
// errors, auth redirects, provider-check content) skips the gate so it runs in plain
// CI.
func SkipUnlessConfigured(t *testing.T) {
	if os.Getenv("SUBGEN_APITEST_PANEL1_URL") == "" {
		t.Skip("apitest: panels not configured — run `make -C subgen/apitest test`")
	}
}

// Panel bundles a panel's API coordinates: the bootstrap creds (url+token) the test
// uses to seed inbounds and probe ground truth, plus the entity.PanelTarget the xui
// client takes.
type Panel struct {
	URL    string
	Token  string
	Target entity.PanelTarget
}

// PanelPair binds an ordered (primary, secondary) pair of configured panels for one pass
// of the symmetric apitest matrix.
type PanelPair struct {
	Name string
	Pan1 Panel
	Pan2 Panel
}

// PanelPairs returns the ordered panel orientations configured via env. When two distinct
// panels are configured (e.g. minimum v3.1.0 and latest v3.x), it returns both
// [(panel1, panel2), (panel2, panel1)] so single-panel and cross-node scenarios run
// identically against both versions.
func PanelPairs(t *testing.T) []PanelPair {
	t.Helper()
	SkipUnlessConfigured(t)

	r := require.New(t)
	p1 := mustPanel(r, "SUBGEN_APITEST_PANEL1_URL", "SUBGEN_APITEST_PANEL1_TOKEN")
	p2 := mustPanel(r, "SUBGEN_APITEST_PANEL2_URL", "SUBGEN_APITEST_PANEL2_TOKEN")
	l1 := panelLabel("SUBGEN_APITEST_PANEL1_VERSION", "panel1")
	l2 := panelLabel("SUBGEN_APITEST_PANEL2_VERSION", "panel2")

	if p1.URL == p2.URL {
		return []PanelPair{{Name: l1, Pan1: p1, Pan2: p2}}
	}

	return []PanelPair{
		{Name: l1 + "_x_" + l2, Pan1: p1, Pan2: p2},
		{Name: l2 + "_x_" + l1, Pan1: p2, Pan2: p1},
	}
}

// RunPanelMatrix runs a panel-dependent suite once per orientation returned by PanelPairs.
func RunPanelMatrix(t *testing.T, newSuite func(PanelPair) suite.TestingSuite) {
	t.Helper()

	for _, pair := range PanelPairs(t) {
		t.Run(pair.Name, func(t *testing.T) {
			suite.Run(t, newSuite(pair))
		})
	}
}

// Base is the shared API-test suite. Area suites embed it (api.Base) to get a running
// subgen server, an authenticated SDK, the two registered nodes, and the probing
// helpers below. Its exported methods/fields are the contract the area packages code
// against.
type Base struct {
	suite.Suite

	pair       PanelPair
	api        *Client // authenticated SDK against the spawned server
	xc         *xui.Client
	pan1, pan2 Panel
	server     *Server
	seq        int
}

// NewBase builds a Base bound to a specific panel orientation from RunPanelMatrix.
func NewBase(pair PanelPair) Base {
	return Base{pair: pair}
}

// SetupSuite brings up the whole black-box stack once per embedding suite: it seeds
// the inbounds on the (docker) panels, builds + starts the subgen server, logs in, and
// registers the two nodes over the API. A failure here fails the suite fast.
func (s *Base) SetupSuite() {
	r := s.Require()

	if s.pair.Pan1.URL != "" {
		s.pan1 = s.pair.Pan1
		s.pan2 = s.pair.Pan2
	} else {
		s.pan1 = mustPanel(r, "SUBGEN_APITEST_PANEL1_URL", "SUBGEN_APITEST_PANEL1_TOKEN")
		s.pan2 = mustPanel(r, "SUBGEN_APITEST_PANEL2_URL", "SUBGEN_APITEST_PANEL2_TOKEN")
	}

	// Seed the inbounds we need on each fresh panel (idempotent).
	r.NoError(EnsureInbound(s.pan1, N1Smart, "smart"))
	r.NoError(EnsureInbound(s.pan1, N1Force, "force"))
	r.NoError(EnsureInbound(s.pan2, N2Smart, "smart"))
	r.NoError(EnsureInbound(s.pan2, N2Force, "force"))

	s.xc = xui.New()

	// Build + start the real server, then sign in.
	s.server = StartServer(s.T())
	s.api = New(s.server.BaseURL())

	res, err := s.api.Login(AdminUser, AdminPass)
	r.NoError(err)
	r.True(res.OK, "admin login must succeed: %s", res.Message())

	// Register the fleet THROUGH THE API — this both wires the nodes for the user/sub
	// scenarios and exercises node creation end to end.
	s.RegisterNode("N1", "n1.test", s.pan1, []InboundSpec{
		{Name: "smart", Port: N1Smart},
		{Name: "force", Port: N1Force},
	})
	s.RegisterNode("N2", "n2.test", s.pan2, []InboundSpec{
		{Name: "smart-alt", Port: N2Smart},
		{Name: "force-alt", Port: N2Force},
	})
}

// API returns the authenticated SDK client against the spawned server.
func (s *Base) API() *Client { return s.api }

// XC returns the direct 3x-ui client used to assert panel ground truth.
func (s *Base) XC() *xui.Client { return s.xc }

// Pan1 / Pan2 return the two docker panels' coordinates.
func (s *Base) Pan1() Panel { return s.pan1 }
func (s *Base) Pan2() Panel { return s.pan2 }

// RegisterNode creates a node over POST /admin/api/nodes/save and asserts success.
func (s *Base) RegisterNode(name, vpnHost string, p Panel, inbounds []InboundSpec) {
	res, err := s.api.SaveNode(NodeSpec{
		Name: name, VPNHost: vpnHost,
		PanelBaseURL: p.URL, PanelBasePath: "/", Token: p.Token,
		Inbounds: inbounds,
	})
	s.Require().NoError(err)
	s.Require().True(res.OK, "register node %s: %s", name, res.Message())
}

// InboundID resolves a (node, inbound) pair to its node_inbounds.id via the API. This
// is what scenarios use to translate "smart on N1" into the id the user endpoints take.
func (s *Base) InboundID(node, inbound string) int64 {
	id, err := s.api.InboundID(node, inbound)
	s.Require().NoError(err)

	return id
}

// UniqueName returns a short, charset-valid, per-suite-unique name with a prefix (e.g.
// "u" for users, "n" for nodes).
func (s *Base) UniqueName(prefix string) string { s.seq++; return fmt.Sprintf("%s%d", prefix, s.seq) }

func panelLabel(envKey, fallback string) string {
	if v := os.Getenv(envKey); v != "" {
		return v
	}

	return fallback
}

// mustPanel reads a panel's url+token from env (failing the require if absent) and
// builds its PanelTarget.
func mustPanel(r *require.Assertions, urlEnv, tokenEnv string) Panel {
	url, token := os.Getenv(urlEnv), os.Getenv(tokenEnv)
	r.NotEmpty(url, urlEnv)
	r.NotEmpty(token, tokenEnv)

	return Panel{URL: url, Token: token, Target: entity.PanelTarget{BaseURL: url, BasePath: "/", Token: token}}
}
