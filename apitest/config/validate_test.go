//go:build apitest

package config_test

import (
	"encoding/json"
	"net/http"
)

type validateResponse struct {
	Valid    bool           `json:"valid"`
	Errors   []validateDiag `json:"errors"`
	Warnings []validateDiag `json:"warnings"`
	Infos    []validateDiag `json:"infos"`
}

type validateDiag struct {
	Section       string   `json:"section"`
	Code          string   `json:"code"`
	Title         string   `json:"title"`
	Message       string   `json:"message"`
	GroupIdx      *int     `json:"groupIdx,omitempty"`
	MemberIndices []int    `json:"memberIndices,omitempty"`
	RuleIdx       *int     `json:"ruleIdx,omitempty"`
	RuleType      string   `json:"ruleType,omitempty"`
	TargetName    string   `json:"targetName,omitempty"`
	Inbounds      []string `json:"inbounds,omitempty"`
	FallsToDirect bool     `json:"fallsToDirect,omitempty"`
}

func (s *ConfigSuite) postValidate(payload map[string]any) (int, validateResponse) {
	raw, err := json.Marshal(payload)
	s.Require().NoError(err)

	resp, err := s.api.PostRaw("/admin/api/config/mihomo/validate", "application/json", raw)
	s.Require().NoError(err)

	var out validateResponse
	if resp.Status == http.StatusOK {
		s.Require().NoError(json.Unmarshal(resp.Body, &out), "decode validate response: %s", string(resp.Body))
	}

	return resp.Status, out
}

func (s *ConfigSuite) TestValidateEndpoint() {
	s.Run("collects_multi_section_errors_and_match_warning", func() {
		status, out := s.postValidate(map[string]any{
			"profileTitle":          "",
			"filename":              "subgen",
			"profileUpdateInterval": 1,
			"proxiesInterval":       60,
			"baseYAML":              "rules:\n  - MATCH,DIRECT\n",
			"groups": []map[string]any{
				{"name": "", "type": "select", "url": "", "members": []any{}},
			},
			"rules": []map[string]any{
				{"type": "DOMAIN-SUFFIX", "value": "example.com", "target": map[string]any{"kind": "direct"}},
			},
			"providers": []any{},
		})

		s.Equal(http.StatusOK, status)
		s.False(out.Valid)

		errSections := map[string]bool{}
		for _, e := range out.Errors {
			errSections[e.Section] = true
			s.NotEmpty(e.Title, "expected non-empty title for error %s", e.Code)
			s.NotEmpty(e.Message, "expected non-empty message for error %s", e.Code)
		}

		s.True(errSections["profile"], "expected profile error: %+v", out.Errors)
		s.True(errSections["groups"], "expected groups error: %+v", out.Errors)
		s.True(errSections["baseYAML"], "expected baseYAML error: %+v", out.Errors)

		s.Require().Len(out.Warnings, 1)
		s.Equal("rules", out.Warnings[0].Section)
		s.Equal("no_match_rule", out.Warnings[0].Code)
		s.NotEmpty(out.Warnings[0].Title)
		s.NotEmpty(out.Warnings[0].Message)
		s.Empty(out.Infos)
	})

	s.Run("valid_config_with_match_returns_no_errors_or_warnings", func() {
		status, out := s.postValidate(map[string]any{
			"profileTitle":          "Subgen",
			"filename":              "subgen",
			"profileUpdateInterval": 1,
			"proxiesInterval":       60,
			"baseYAML":              "mode: rule\n",
			"groups":                []any{},
			"rules": []map[string]any{
				{"type": "MATCH", "target": map[string]any{"kind": "direct"}},
			},
			"providers": []any{},
		})

		s.Equal(http.StatusOK, status)
		s.True(out.Valid)
		s.Empty(out.Errors)
		s.Empty(out.Warnings)
		s.Empty(out.Infos)
	})

	s.Run("collects_infos_for_hidden_generated_yaml", func() {
		status, out := s.postValidate(map[string]any{
			"profileTitle":          "Subgen",
			"filename":              "subgen",
			"profileUpdateInterval": 1,
			"proxiesInterval":       60,
			"hideGlobal":            true,
			"baseYAML":              "mode: rule\n",
			"groups": []map[string]any{
				{
					"name": "Proxy",
					"type": "select",
					"url":  "",
					"members": []map[string]any{
						{"kind": "direct", "alias": "My Direct"},
					},
				},
			},
			"rules": []map[string]any{
				{"type": "MATCH", "target": map[string]any{"kind": "group", "name": "Proxy"}},
			},
			"providers": []any{},
		})

		s.Equal(http.StatusOK, status)
		s.True(out.Valid)
		s.Empty(out.Errors)
		s.Empty(out.Warnings)
		s.Require().Len(out.Infos, 2)

		infoByCode := map[string]validateDiag{}
		for _, info := range out.Infos {
			infoByCode[info.Code] = info
			s.NotEmpty(info.Title, "expected non-empty title for info %s", info.Code)
			s.NotEmpty(info.Message, "expected non-empty message for info %s", info.Code)
		}

		s.Require().Contains(infoByCode, "info_hidden_global")
		s.Equal("profile", infoByCode["info_hidden_global"].Section)
		s.Equal("Hidden GLOBAL", infoByCode["info_hidden_global"].Title)

		s.Require().Contains(infoByCode, "info_static_alias_wrappers")
		s.Equal("groups", infoByCode["info_static_alias_wrappers"].Section)
		s.Equal("Alias wrapper", infoByCode["info_static_alias_wrappers"].Title)
		s.Require().NotNil(infoByCode["info_static_alias_wrappers"].GroupIdx)
		s.Equal(0, *infoByCode["info_static_alias_wrappers"].GroupIdx)
	})
}
