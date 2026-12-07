package node_import_vless

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_NodeImportVless(t *testing.T) {
	t.Parallel()

	internalErr := errors.New("db boom")

	req := func() *oas.NodeImportVlessReq {
		return &oas.NodeImportVlessReq{
			NodeId:        oas.NewOptInt64(5),
			PanelBaseURL:  "https://p.example:8443",
			PanelBasePath: "/secret/",
			Port:          443,
			Options: []oas.ProxyOption{
				{Key: "packet-encoding", Type: oas.NewOptProxyOptionType(oas.ProxyOptionTypeString), Value: "xudp"},
			},
		}
	}

	wantReq := entity.VLESSImportRequest{
		NodeID:        5,
		PanelBaseURL:  "https://p.example:8443",
		PanelBasePath: "/secret/",
		Port:          443,
		Options: []entity.ProxyOption{
			{Key: "packet-encoding", Type: entity.ProxyOptionString, Value: "xudp"},
		},
	}

	importedVLESS := &entity.VLESSSettings{
		StreamInfo: entity.StreamInfo{
			Network:     entity.NetworkXHTTP,
			Security:    "reality",
			PublicKey:   "PK",
			ShortID:     "ab",
			ServerName:  "yandex.ru",
			Fingerprint: "firefox",
			XHTTP:       entity.XHTTPSettings{Path: "/cart", Mode: "auto"},
		},
	}

	mergedOpts := []entity.ProxyOption{
		{Key: "xhttp-opts.x-padding-bytes", Type: entity.ProxyOptionString, Value: "100-1000"},
		{Key: "packet-encoding", Type: entity.ProxyOptionString, Value: "xudp"},
	}

	tt := []struct {
		name    string
		svcErr  error
		wantRes oas.NodeImportVlessRes
		wantErr error
	}{
		{
			name: "success",
			wantRes: &oas.NodeImportVlessOK{
				Vless: oas.VlessSettings{
					Network:     entity.NetworkXHTTP,
					Security:    "reality",
					Flow:        oas.NewOptString(""),
					PublicKey:   oas.NewOptString("PK"),
					ShortId:     oas.NewOptString("ab"),
					ServerName:  oas.NewOptString("yandex.ru"),
					Fingerprint: oas.NewOptString("firefox"),
					Sni:         oas.NewOptString(""),
					WsPath:      oas.NewOptString(""),
					WsHost:      oas.NewOptString(""),
					GrpcService: oas.NewOptString(""),
					XhttpPath:   oas.NewOptString("/cart"),
					XhttpHost:   oas.NewOptString(""),
					XhttpMode:   oas.NewOptString("auto"),
				},
				Options: []oas.ProxyOption{
					{Key: "xhttp-opts.x-padding-bytes", Type: oas.NewOptProxyOptionType(oas.ProxyOptionTypeString), Value: "100-1000"},
					{Key: "packet-encoding", Type: oas.NewOptProxyOptionType(oas.ProxyOptionTypeString), Value: "xudp"},
				},
			},
		},
		{name: "error.panel_url", svcErr: entity.ErrValidationPanelURL, wantRes: &oas.NodeImportVlessBadRequest{ErrMessage: MsgPanelURL}},
		{name: "error.base_path", svcErr: entity.ErrValidationBasePath, wantRes: &oas.NodeImportVlessBadRequest{ErrMessage: MsgBasePath}},
		{name: "error.port", svcErr: entity.ErrValidationInboundPort, wantRes: &oas.NodeImportVlessBadRequest{ErrMessage: MsgInboundPort}},
		{name: "error.panel_unreachable", svcErr: entity.ErrVLESSImport, wantRes: &oas.NodeImportVlessBadGateway{ErrMessage: MsgVLESSImport}},
		{name: "error.no_inbound", svcErr: entity.ErrVLESSInbound, wantRes: &oas.NodeImportVlessBadRequest{ErrMessage: MsgVLESSInbound}},
		{name: "error.flow", svcErr: entity.ErrVLESSFlow, wantRes: &oas.NodeImportVlessBadRequest{ErrMessage: MsgVLESSFlow}},
		{name: "error.vless_settings", svcErr: entity.ErrVLESSSettings, wantRes: &oas.NodeImportVlessBadRequest{ErrMessage: MsgVLESSSettings}},
		{name: "error.internal", svcErr: internalErr, wantErr: internalErr},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			svc := NewMocknodesService(ctrl)

			if tc.svcErr != nil {
				svc.EXPECT().ImportVLESS(gomock.Any(), wantReq).Return(nil, nil, tc.svcErr)
			} else {
				svc.EXPECT().ImportVLESS(gomock.Any(), wantReq).Return(importedVLESS, mergedOpts, nil)
			}

			res, err := New(svc).NodeImportVless(context.Background(), req())
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantRes, res)
		})
	}
}
