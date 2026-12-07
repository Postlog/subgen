package sublinks

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/token"
)

func TestService_Links(t *testing.T) {
	const (
		secret = "secret"
		base   = "http://base/" // trailing slash trimmed by New
	)

	targetErr := errors.New("db down")

	// rawURL/clashmi rebuild the expected values from the same primitives the service
	// uses, so a case asserts the full assembly (token, path, escaping, name) end to end.
	subURL := func(subID string) string {
		return "http://base/sub/mihomo/" + token.Make(secret, subID)
	}
	clashmi := func(subID, name string) string {
		return "clashmi://install-config?url=" + url.QueryEscape(subURL(subID)) +
			"&name=" + url.QueryEscape(name) + "&overwrite=false&xhwid=true"
	}

	tt := []struct {
		name             string
		users            []entity.User
		buildRoutingMock func(p *MockroutingRepo)
		result           map[int64][]entity.SubLink
		err              error
	}{
		{
			name:   "empty",
			users:  nil,
			result: map[int64][]entity.SubLink{},
		},
		{
			name:  "success.base_only",
			users: []entity.User{{ID: 7, Name: "alice", SubID: "s7"}},
			buildRoutingMock: func(p *MockroutingRepo) {
				p.EXPECT().ProfileTitles(gomock.Any(), entity.ConfigKindMihomo, []int64{7}).Return(map[int64]string{0: "Freedom"}, nil)
			},
			result: map[int64][]entity.SubLink{
				7: {
					{Title: "Mihomo", Value: subURL("s7")},
					{Title: "Clashmi", Value: clashmi("s7", "Freedom alice")},
				},
			},
		},
		{
			name:  "success.custom_overrides_title",
			users: []entity.User{{ID: 7, Name: "alice", SubID: "s7"}, {ID: 8, Name: "bob", SubID: "s8"}},
			buildRoutingMock: func(p *MockroutingRepo) {
				p.EXPECT().ProfileTitles(gomock.Any(), entity.ConfigKindMihomo, []int64{7, 8}).Return(map[int64]string{0: "Freedom", 7: "Freedom Pro"}, nil)
			},
			result: map[int64][]entity.SubLink{
				7: {
					{Title: "Mihomo", Value: subURL("s7")},
					{Title: "Clashmi", Value: clashmi("s7", "Freedom Pro alice")},
				},
				8: {
					{Title: "Mihomo", Value: subURL("s8")},
					{Title: "Clashmi", Value: clashmi("s8", "Freedom bob")},
				},
			},
		},
		{
			name:  "success.no_base_config",
			users: []entity.User{{ID: 7, Name: "alice", SubID: "s7"}},
			buildRoutingMock: func(p *MockroutingRepo) {
				p.EXPECT().ProfileTitles(gomock.Any(), entity.ConfigKindMihomo, []int64{7}).Return(nil, nil)
			},
			result: map[int64][]entity.SubLink{
				7: {
					{Title: "Mihomo", Value: subURL("s7")},
					{Title: "Clashmi", Value: clashmi("s7", "alice")},
				},
			},
		},
		{
			name:  "error.profile_titles",
			users: []entity.User{{ID: 7, Name: "alice", SubID: "s7"}},
			buildRoutingMock: func(p *MockroutingRepo) {
				p.EXPECT().ProfileTitles(gomock.Any(), entity.ConfigKindMihomo, []int64{7}).Return(nil, targetErr)
			},
			err: targetErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			profiles := NewMockroutingRepo(ctrl)
			if tc.buildRoutingMock != nil {
				tc.buildRoutingMock(profiles)
			}

			res, err := New(secret, base, profiles).Links(context.Background(), tc.users)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, res)
		})
	}
}
