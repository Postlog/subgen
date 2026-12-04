//go:build apitest

package sub_test

import (
	"net/http"
	"net/http/httptest"

	"github.com/postlog/subgen/apitest/api"
)

// TestRulesUnknownFile covers the 404 path on the bare (empty-store) server.
func (s *SubSuite) TestRulesUnknownFile() {
	s.Run("unknown_file", func() {
		resp, err := s.api.Get("/rules/nope.yaml")
		s.Require().NoError(err)
		s.Equal(http.StatusNotFound, resp.Status, "an unmirrored file must 404")
	})

	s.Run("empty_file_path", func() {
		// /rules/ has an empty {file} path segment; the ogen router rejects it as a malformed
		// request → 400 (not 404), independent of any field validation.
		resp, err := s.api.Get("/rules/")
		s.Require().NoError(err)
		s.Equal(http.StatusBadRequest, resp.Status)
	})
}

// TestRulesMirroredPresent verifies catalog edits on an already running server.
func (s *SubSuite) TestRulesMirroredPresent() {
	const providerName = "testmirror"

	body := []byte("payload:\n  - '+.mirrored.example'\n")

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	defer upstream.Close()

	cfg := api.Config{
		Providers: []api.ConfigProvider{{
			Name: providerName, Behavior: "domain", Format: "yaml",
			URL: upstream.URL + "/rule.yaml", Interval: 3600,
			Mirror: true, MirrorInterval: 3600,
		}},
	}
	save, err := s.api.SaveConfig(cfg)
	s.Require().NoError(err)
	s.Require().True(save.OK, "save mirror provider: %s", save.Message())
	resp, err := s.api.Get("/rules/" + providerName + ".yaml")
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, resp.Status, "the mirrored file must be served after save")
	s.Equal(body, resp.Body, "the served bytes must match the upstream file")
	// ogen pins the 200 media type from the spec (application/octet-stream) — the mirror's
	// per-file Content-Type is no longer echoed — but the nosniff guard is still set.
	s.Equal("nosniff", resp.Headers.Get("X-Content-Type-Options"))

	replacement := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("payload: [replacement]\n")) }))
	defer replacement.Close()

	cfg.Providers[0].URL = replacement.URL
	save, err = s.api.SaveConfig(cfg)
	s.Require().NoError(err)
	s.Require().True(save.OK)
	resp, err = s.api.Get("/rules/" + providerName + ".yaml")
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, resp.Status)
	s.Equal("payload: [replacement]\n", string(resp.Body))

	cfg.Providers[0].Mirror = false
	save, err = s.api.SaveConfig(cfg)
	s.Require().NoError(err)
	s.Require().True(save.OK)
	resp, err = s.api.Get("/rules/" + providerName + ".yaml")
	s.Require().NoError(err)
	s.Equal(http.StatusNotFound, resp.Status)
}
