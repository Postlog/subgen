package sub

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
	"github.com/postlog/subgen/internal/token"
)

const testSecret = "hmac-secret"

func TestHandler_Sub(t *testing.T) {
	internalErr := errors.New("db down")

	matchingToken := token.Make(testSecret, "sub1")

	tt := []struct {
		name   string
		params oas.SubParams

		buildUsersMock    func(m *MockusersRepo)
		buildFleetMock    func(m *MockfleetService)
		buildRendererMock func(m *MockEngineRenderer)

		err error

		assertRes func(t *testing.T, res oas.SubRes)
	}{
		{
			name:   "notfound.unknown_kind",
			params: oas.SubParams{Kind: "nope", Token: "x"},
			assertRes: func(t *testing.T, res oas.SubRes) {
				_, ok := res.(*oas.SubNotFound)
				require.True(t, ok, "want *oas.SubNotFound, got %T", res)
			},
		},
		{
			name:   "notfound.unmatched_token",
			params: oas.SubParams{Kind: "mihomo", Token: "deadbeefdeadbeefdeadbeef"},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().BySubscriptionToken(gomock.Any(), "deadbeefdeadbeefdeadbeef").Return(nil, nil)
			},
			assertRes: func(t *testing.T, res oas.SubRes) {
				_, ok := res.(*oas.SubNotFound)
				require.True(t, ok, "want *oas.SubNotFound, got %T", res)
			},
		},
		{
			name:   "success.recording_failure",
			params: oas.SubParams{Kind: "mihomo", Token: matchingToken, UserAgent: oas.NewOptString("agent"), XHWID: oas.NewOptString("id")},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().RecordSubscriptionClient(gomock.Any(), int64(7), entity.ConfigKindMihomo, gomock.AssignableToTypeOf(entity.SubscriptionClient{})).
					DoAndReturn(func(_ context.Context, _ int64, _ entity.ConfigKind, c entity.SubscriptionClient) error {
						assert.Positive(t, c.FetchedAt)
						c.FetchedAt = 0
						assert.Equal(t, entity.SubscriptionClient{UserAgent: "agent", HWID: "id", Version: entity.ConfigVersion{ID: 3, Revision: 7}, DeliveredDigest: []byte("digest")}, c)

						return internalErr
					})
				m.EXPECT().BySubscriptionToken(gomock.Any(), matchingToken).Return(&entity.User{ID: 7, Name: "alice", SubID: "sub1"}, nil)
			},
			buildFleetMock: func(m *MockfleetService) {
				m.EXPECT().Subscriber(gomock.Any(), entity.User{ID: 7, Name: "alice", SubID: "sub1"}).Return(&entity.Subscriber{SubID: "sub1", Up: 10, Down: 20, Total: 100, Expiry: 5000}, true, nil)
			},
			buildRendererMock: func(m *MockEngineRenderer) {
				m.EXPECT().
					Render(gomock.Any(), &entity.Subscriber{SubID: "sub1", Up: 10, Down: 20, Total: 100, Expiry: 5000}, int64(7), "alice", matchingToken).
					Return([]byte("yaml"), RenderMeta{Version: entity.ConfigVersion{ID: 3, Revision: 7}, Digest: []byte("digest"), Filename: "f.yaml", ProfileTitle: "Profile", UpdateInterval: 300}, nil)
			},
			assertRes: func(t *testing.T, res oas.SubRes) {
				ok, isOK := res.(*oas.SubOKHeaders)
				require.True(t, isOK, "want *oas.SubOKHeaders, got %T", res)

				assert.Equal(t, "300", ok.ProfileUpdateInterval.Value)
				assert.Equal(t, "base64:"+base64.StdEncoding.EncodeToString([]byte("Profile")), ok.ProfileTitle.Value)
				assert.Equal(t, `attachment; filename="f.yaml"`, ok.ContentDisposition.Value)
				assert.Equal(t, "upload=10; download=20; total=100; expire=5", ok.SubscriptionUserinfo.Value)

				body, err := io.ReadAll(ok.Response.Data)
				require.NoError(t, err)
				assert.Equal(t, "yaml", string(body))
			},
		},
		{
			name:   "error.token_lookup",
			params: oas.SubParams{Kind: "mihomo", Token: matchingToken},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().BySubscriptionToken(gomock.Any(), matchingToken).Return(nil, internalErr)
			},
			err: internalErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			users := NewMockusersRepo(ctrl)
			if tc.buildUsersMock != nil {
				tc.buildUsersMock(users)
			}

			fleet := NewMockfleetService(ctrl)
			if tc.buildFleetMock != nil {
				tc.buildFleetMock(fleet)
			}

			renderer := NewMockEngineRenderer(ctrl)
			if tc.buildRendererMock != nil {
				tc.buildRendererMock(renderer)
			}

			renderers := map[entity.ConfigKind]EngineRenderer{entity.ConfigKindMihomo: renderer}

			res, err := New(users, fleet, renderers).
				Sub(context.Background(), tc.params)

			require.ErrorIs(t, err, tc.err)

			if tc.assertRes != nil {
				tc.assertRes(t, res)
				return
			}

			assert.Nil(t, res)
		})
	}
}

func TestHandler_SubRules(t *testing.T) {
	internalErr := errors.New("db down")
	matchingToken := token.Make(testSecret, "sub1")

	tt := []struct {
		name   string
		params oas.SubRulesParams

		buildUsersMock    func(m *MockusersRepo)
		buildRendererMock func(m *MockEngineRenderer)

		err error

		assertRes func(t *testing.T, res oas.SubRulesRes)
	}{
		{
			name:   "notfound.unknown_kind",
			params: oas.SubRulesParams{Kind: "nope", Token: matchingToken, Name: "own"},
			assertRes: func(t *testing.T, res oas.SubRulesRes) {
				_, ok := res.(*oas.SubRulesNotFound)
				require.True(t, ok, "want *oas.SubRulesNotFound, got %T", res)
			},
		},
		{
			name:   "notfound.unmatched_token",
			params: oas.SubRulesParams{Kind: "mihomo", Token: "deadbeef", Name: "own"},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().BySubscriptionToken(gomock.Any(), "deadbeef").Return(nil, nil)
			},
			assertRes: func(t *testing.T, res oas.SubRulesRes) {
				_, ok := res.(*oas.SubRulesNotFound)
				require.True(t, ok, "want *oas.SubRulesNotFound, got %T", res)
			},
		},
		{
			name:   "notfound.provider_missing",
			params: oas.SubRulesParams{Kind: "mihomo", Token: matchingToken, Name: "missing"},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().BySubscriptionToken(gomock.Any(), matchingToken).Return(&entity.User{ID: 7, Name: "alice", SubID: "sub1"}, nil)
			},
			buildRendererMock: func(m *MockEngineRenderer) {
				m.EXPECT().RenderRuleProvider(gomock.Any(), int64(7), "missing").Return(nil, false, nil)
			},
			assertRes: func(t *testing.T, res oas.SubRulesRes) {
				_, ok := res.(*oas.SubRulesNotFound)
				require.True(t, ok, "want *oas.SubRulesNotFound, got %T", res)
			},
		},
		{
			name:   "success",
			params: oas.SubRulesParams{Kind: "mihomo", Token: matchingToken, Name: "own"},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().BySubscriptionToken(gomock.Any(), matchingToken).Return(&entity.User{ID: 7, Name: "alice", SubID: "sub1"}, nil)
			},
			buildRendererMock: func(m *MockEngineRenderer) {
				m.EXPECT().RenderRuleProvider(gomock.Any(), int64(7), "own").Return([]byte("DOMAIN-SUFFIX,example.com\n"), true, nil)
			},
			assertRes: func(t *testing.T, res oas.SubRulesRes) {
				ok, isOK := res.(*oas.SubRulesOKHeaders)
				require.True(t, isOK, "want *oas.SubRulesOKHeaders, got %T", res)
				assert.Equal(t, "nosniff", ok.XContentTypeOptions.Value)

				body, err := io.ReadAll(ok.Response.Data)
				require.NoError(t, err)
				assert.Equal(t, "DOMAIN-SUFFIX,example.com\n", string(body))
			},
		},
		{
			name:   "error.render_failed",
			params: oas.SubRulesParams{Kind: "mihomo", Token: matchingToken, Name: "own"},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().BySubscriptionToken(gomock.Any(), matchingToken).Return(&entity.User{ID: 7, Name: "alice", SubID: "sub1"}, nil)
			},
			buildRendererMock: func(m *MockEngineRenderer) {
				m.EXPECT().RenderRuleProvider(gomock.Any(), int64(7), "own").Return(nil, false, internalErr)
			},
			err: internalErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			users := NewMockusersRepo(ctrl)
			if tc.buildUsersMock != nil {
				tc.buildUsersMock(users)
			}

			fleet := NewMockfleetService(ctrl)

			renderer := NewMockEngineRenderer(ctrl)
			if tc.buildRendererMock != nil {
				tc.buildRendererMock(renderer)
			}

			renderers := map[entity.ConfigKind]EngineRenderer{entity.ConfigKindMihomo: renderer}

			res, err := New(users, fleet, renderers).
				SubRules(context.Background(), tc.params)

			require.ErrorIs(t, err, tc.err)

			if tc.assertRes != nil {
				tc.assertRes(t, res)
				return
			}

			assert.Nil(t, res)
		})
	}
}
