package config_validate

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/oas"
	"github.com/postlog/subgen/internal/service/mihomocfg"
	"github.com/postlog/subgen/internal/utils"
)

func buildMihomocfgServiceMock(ctrl *gomock.Controller, setup func(m *MockmihomocfgService)) *MockmihomocfgService {
	m := NewMockmihomocfgService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestHandler_ConfigValidate(t *testing.T) {
	t.Parallel()

	baseReq := func() *oas.ConfigValidateReq {
		return &oas.ConfigValidateReq{
			Groups:                []oas.MihomoGroup{},
			Rules:                 []oas.MihomoRule{},
			Providers:             []oas.MihomoProvider{},
			BaseYAML:              "mode: rule\n",
			ProfileTitle:          "Subgen",
			Filename:              "subgen",
			ProfileUpdateInterval: 1,
			ProxiesInterval:       60,
		}
	}

	t.Run("returns_errors_and_warnings", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildMihomocfgServiceMock(ctrl, func(m *MockmihomocfgService) {
			m.EXPECT().Validate(gomock.Any(), utils.Ptr(int64(9)), gomock.Any()).Return(mihomocfg.ValidationResult{
				Errors: []mihomo.Diagnostic{{
					Section: mihomo.SectionProfile,
					Code:    "profile_title_empty",
					Message: "Subscription profile title prefix is required.",
				}},
				Warnings: []mihomo.Diagnostic{{
					Section:       mihomo.SectionGroups,
					Code:          mihomo.CodeUDPLeakPassGroup,
					Message:       "Group combines PASS with udp=false.",
					GroupIdx:      utils.Ptr(0),
					MemberIndices: []int{1},
					TargetName:    "Work VPN",
					Inbounds:      []string{"RU1-tcp"},
				}},
			}, nil)
		})

		req := baseReq()
		req.UserId.SetTo(9)

		res, err := New(svc).ConfigValidate(t.Context(), req)
		require.NoError(t, err)

		ok, isOK := res.(*oas.ConfigValidateOK)
		require.True(t, isOK)
		assert.False(t, ok.Valid)
		require.Len(t, ok.Errors, 1)
		assert.Equal(t, oas.MihomoDiagnosticSectionProfile, ok.Errors[0].Section)
		require.Len(t, ok.Warnings, 1)
		assert.Equal(t, oas.MihomoDiagnosticSectionGroups, ok.Warnings[0].Section)
		assert.Equal(t, 0, ok.Warnings[0].GroupIdx.Value)
		assert.Equal(t, []int{1}, ok.Warnings[0].MemberIndices)
		assert.Equal(t, []string{"RU1-tcp"}, ok.Warnings[0].Inbounds)
	})

	t.Run("alias_decode_error_returns_aliases_diagnostic", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		req := baseReq()
		req.InboundAliases = []oas.InboundAlias{{InboundId: 1, Name: "bad,name"}}

		res, err := New(buildMihomocfgServiceMock(ctrl, nil)).ConfigValidate(t.Context(), req)
		require.NoError(t, err)

		ok, isOK := res.(*oas.ConfigValidateOK)
		require.True(t, isOK)
		assert.False(t, ok.Valid)
		require.Len(t, ok.Errors, 1)
		assert.Equal(t, oas.MihomoDiagnosticSectionAliases, ok.Errors[0].Section)
	})

	t.Run("missing_user_returns_400", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildMihomocfgServiceMock(ctrl, func(m *MockmihomocfgService) {
			m.EXPECT().Validate(gomock.Any(), utils.Ptr(int64(99)), gomock.Any()).Return(mihomocfg.ValidationResult{}, entity.ErrUserNotFound)
		})

		req := baseReq()
		req.UserId.SetTo(99)

		res, err := New(svc).ConfigValidate(t.Context(), req)
		require.NoError(t, err)

		bad, isBad := res.(*oas.ConfigValidateBadRequest)
		require.True(t, isBad)
		assert.Equal(t, msgUserNotFound, bad.ErrMessage)
	})

	t.Run("infra_error_bubbles_up", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		boom := errors.New("db down")
		svc := buildMihomocfgServiceMock(ctrl, func(m *MockmihomocfgService) {
			m.EXPECT().Validate(gomock.Any(), (*int64)(nil), gomock.Any()).Return(mihomocfg.ValidationResult{}, boom)
		})

		_, err := New(svc).ConfigValidate(t.Context(), baseReq())
		assert.ErrorIs(t, err, boom)
	})
}
