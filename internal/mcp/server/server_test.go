package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
)

type pingIn struct {
	Msg string `json:"msg"`
}

type pingOut struct {
	Echo string `json:"echo"`
}

func TestNewHTTPHandler_SecurityAndScoping(t *testing.T) {
	t.Parallel()

	srv := NewServer("test")
	AddScopedTool(srv, &mcp.Tool{Name: "read_ping"}, entity.MCPScopeRead,
		func(_ context.Context, _ *mcp.CallToolRequest, in pingIn) (*mcp.CallToolResult, pingOut, error) {
			if in.Msg == "boom" {
				return nil, pingOut{}, errors.New("raw internal db failure")
			}

			if in.Msg == "bad" {
				return nil, pingOut{}, ValidationError("invalid msg", map[string]any{"field": "msg"})
			}

			return nil, pingOut{Echo: in.Msg}, nil
		})
	AddScopedTool(srv, &mcp.Tool{Name: "admin_ping"}, entity.MCPScopeAdmin,
		func(_ context.Context, _ *mcp.CallToolRequest, in pingIn) (*mcp.CallToolResult, pingOut, error) {
			return nil, pingOut{Echo: "admin:" + in.Msg}, nil
		})

	verifier := func(_ context.Context, tok string, _ *http.Request) (*auth.TokenInfo, error) {
		switch tok {
		case "read-tok":
			return &auth.TokenInfo{
				Scopes:     []string{"mcp:read"},
				Expiration: time.Now().Add(time.Hour),
				UserID:     "admin",
				Extra:      map[string]any{"auth_method": "oauth", "client_id": "c1", "family_id": "f1"},
			}, nil
		case "admin-tok":
			return &auth.TokenInfo{
				Scopes:     []string{"mcp:read", "mcp:write", "mcp:admin"},
				Expiration: time.Now().Add(time.Hour),
				UserID:     "admin",
				Extra:      map[string]any{"auth_method": "static_token"},
			}, nil
		default:
			return nil, auth.ErrInvalidToken
		}
	}

	h := NewHTTPHandler(srv, HTTPParams{
		PublicBase:     "https://sub.example.com",
		AllowedOrigins: []string{"https://gemini.google.com"},
		Verifier:       verifier,
	})

	t.Run("unauthenticated_returns_401_with_resource_metadata", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
		req.Host = "sub.example.com"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Contains(t, rec.Header().Get("WWW-Authenticate"), `resource_metadata="https://sub.example.com/.well-known/oauth-protected-resource/mcp"`)
	})

	t.Run("disallowed_origin_returns_403", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
		req.Host = "sub.example.com"
		req.Header.Set("Origin", "https://evil.example")

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("disallowed_host_returns_403", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
		req.Host = "evil.example"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("allowed_origin_preflight_sets_strict_cors", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
		req.Host = "sub.example.com"
		req.Header.Set("Origin", "https://gemini.google.com")

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, "https://gemini.google.com", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))
		assert.Contains(t, rec.Header().Get("Access-Control-Expose-Headers"), "WWW-Authenticate")
	})

	t.Run("get_method_returns_405_in_stateless_mode", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
		req.Host = "sub.example.com"
		req.Header.Set("Authorization", "Bearer read-tok")

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	})

	t.Run("sdk_client_scope_and_error_sanitization", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(NewHTTPHandler(srv, HTTPParams{
			PublicBase: "http://127.0.0.1:0",
			Verifier:   verifier,
		}))
		defer ts.Close()

		callWithToken := func(token, toolName, msg string) *mcp.CallToolResult {
			client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
			tr := &mcp.StreamableClientTransport{
				Endpoint: ts.URL,
				HTTPClient: &http.Client{
					Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						r2 := r.Clone(r.Context())
						r2.Header.Set("Authorization", "Bearer "+token)

						return http.DefaultTransport.RoundTrip(r2)
					}),
				},
			}

			sess, err := client.Connect(t.Context(), tr, nil)
			require.NoError(t, err)

			defer func() { _ = sess.Close() }()

			res, err := sess.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      toolName,
				Arguments: map[string]any{"msg": msg},
			})
			require.NoError(t, err)

			return res
		}

		// Allowed read tool succeeds.
		okRes := callWithToken("read-tok", "read_ping", "hello")
		assert.False(t, okRes.IsError)

		// Read token calling admin tool gets structured forbidden ToolError.
		forbRes := callWithToken("read-tok", "admin_ping", "hi")
		require.True(t, forbRes.IsError)

		var te ToolError
		require.NoError(t, json.Unmarshal([]byte(forbRes.Content[0].(*mcp.TextContent).Text), &te))
		assert.Equal(t, ErrCodeForbidden, te.Code)

		// Validation error preserves code and details.
		valRes := callWithToken("read-tok", "read_ping", "bad")
		require.True(t, valRes.IsError)

		te = ToolError{}
		require.NoError(t, json.Unmarshal([]byte(valRes.Content[0].(*mcp.TextContent).Text), &te))
		assert.Equal(t, ErrCodeValidation, te.Code)
		assert.Equal(t, "msg", te.Details["field"])

		// Raw internal error is sanitized (never leaks raw DB error text).
		intRes := callWithToken("read-tok", "read_ping", "boom")
		require.True(t, intRes.IsError)

		te = ToolError{}
		require.NoError(t, json.Unmarshal([]byte(intRes.Content[0].(*mcp.TextContent).Text), &te))
		assert.Equal(t, ErrCodeInternal, te.Code)
		assert.NotContains(t, te.Message, "db failure")

		// Admin token can invoke admin tool.
		admRes := callWithToken("admin-tok", "admin_ping", "ok")
		assert.False(t, admRes.IsError)
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
