// Package api assembles the per-action handlers into the single oas.Handler ogen
// needs: a thin composite that forwards each operation to its own handler (each keeps
// its narrow deps), plus the shared oas.SecurityHandler (admin session cookie) and
// ErrorHandler.
//
// Each operation is explicitly forwarded (the composite does NOT embed
// oas.UnimplementedHandler), so adding an operation to the spec fails to compile until
// a handler is wired here. Per-operation business errors are returned as typed responses
// by the handlers, which log their own failures with context; the central ErrorHandler
// only handles what bypasses the handlers — security and request-decoding failures.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	adminShellHandler "github.com/postlog/subgen/internal/handlers/admin_shell"
	configCustomsHandler "github.com/postlog/subgen/internal/handlers/config_customs"
	configGetHandler "github.com/postlog/subgen/internal/handlers/config_get"
	configSaveHandler "github.com/postlog/subgen/internal/handlers/config_save"
	configSchemaHandler "github.com/postlog/subgen/internal/handlers/config_schema"
	configValidateHandler "github.com/postlog/subgen/internal/handlers/config_validate"
	customCreateHandler "github.com/postlog/subgen/internal/handlers/custom_create"
	customDeleteHandler "github.com/postlog/subgen/internal/handlers/custom_delete"
	deviceNameDeleteHandler "github.com/postlog/subgen/internal/handlers/device_name_delete"
	deviceNameSaveHandler "github.com/postlog/subgen/internal/handlers/device_name_save"
	deviceNamesGetHandler "github.com/postlog/subgen/internal/handlers/device_names_get"
	"github.com/postlog/subgen/internal/handlers/healthz"
	"github.com/postlog/subgen/internal/handlers/login"
	"github.com/postlog/subgen/internal/handlers/logout"
	mcpSessionRevokeHandler "github.com/postlog/subgen/internal/handlers/mcp_session_revoke"
	mcpSessionsGetHandler "github.com/postlog/subgen/internal/handlers/mcp_sessions_get"
	nodeDeleteHandler "github.com/postlog/subgen/internal/handlers/node_delete"
	nodeImportVlessHandler "github.com/postlog/subgen/internal/handlers/node_import_vless"
	nodeSaveHandler "github.com/postlog/subgen/internal/handlers/node_save"
	nodesGetHandler "github.com/postlog/subgen/internal/handlers/nodes_get"
	providerCheckHandler "github.com/postlog/subgen/internal/handlers/provider_check"
	proxiesGetHandler "github.com/postlog/subgen/internal/handlers/proxies_get"
	proxyDeleteHandler "github.com/postlog/subgen/internal/handlers/proxy_delete"
	proxyPasswordHandler "github.com/postlog/subgen/internal/handlers/proxy_password"
	proxyProbeHandler "github.com/postlog/subgen/internal/handlers/proxy_probe"
	proxySaveHandler "github.com/postlog/subgen/internal/handlers/proxy_save"
	"github.com/postlog/subgen/internal/handlers/rules"
	"github.com/postlog/subgen/internal/handlers/sub"
	userCreateHandler "github.com/postlog/subgen/internal/handlers/user_create"
	userDeleteHandler "github.com/postlog/subgen/internal/handlers/user_delete"
	userEditHandler "github.com/postlog/subgen/internal/handlers/user_edit"
	userRecreateHandler "github.com/postlog/subgen/internal/handlers/user_recreate"
	userSubscriptionClientDeleteHandler "github.com/postlog/subgen/internal/handlers/user_subscription_client_delete"
	userSubscriptionClientsHandler "github.com/postlog/subgen/internal/handlers/user_subscription_clients"
	userSubscriptionClientsClearHandler "github.com/postlog/subgen/internal/handlers/user_subscription_clients_clear"
	usersGetHandler "github.com/postlog/subgen/internal/handlers/users_get"
	usersLiveHandler "github.com/postlog/subgen/internal/handlers/users_live"
	"github.com/postlog/subgen/internal/handlers/web"
	"github.com/postlog/subgen/internal/oas"
)

// errUnauthorized is returned by the security handler for an absent/invalid session;
// ErrorHandler maps it (and ogen's own SecurityError) to 401.
var errUnauthorized = errors.New("unauthorized")

// Handlers bundles every per-action handler the composite forwards to. main builds it
// in the composition root; it grows as operations are migrated.
type Handlers struct {
	Healthz *healthz.Handler

	Sub   *sub.Handler
	Rules *rules.Handler

	Login      *login.Handler // also serves the login PAGE (GET /admin/login)
	Logout     *logout.Handler
	AdminShell *adminShellHandler.Handler // GET /admin and /admin/{view}

	DeviceNamesGet               *deviceNamesGetHandler.Handler
	DeviceNameDelete             *deviceNameDeleteHandler.Handler
	DeviceNameSave               *deviceNameSaveHandler.Handler
	UserSubscriptionClientDelete *userSubscriptionClientDeleteHandler.Handler
	UserSubscriptionClientsClear *userSubscriptionClientsClearHandler.Handler
	UserSubscriptionClients      *userSubscriptionClientsHandler.Handler
	UsersGet                     *usersGetHandler.Handler
	UsersLive                    *usersLiveHandler.Handler
	UserCreate                   *userCreateHandler.Handler
	UserEdit                     *userEditHandler.Handler
	UserDelete                   *userDeleteHandler.Handler
	UserRecreate                 *userRecreateHandler.Handler

	NodesGet        *nodesGetHandler.Handler
	NodeSave        *nodeSaveHandler.Handler
	NodeImportVless *nodeImportVlessHandler.Handler
	NodeDelete      *nodeDeleteHandler.Handler

	ProxiesGet    *proxiesGetHandler.Handler
	ProxySave     *proxySaveHandler.Handler
	ProxyDelete   *proxyDeleteHandler.Handler
	ProxyTest     *proxyProbeHandler.Handler
	ProxyPassword *proxyPasswordHandler.Handler

	ConfigGet      *configGetHandler.Handler
	ConfigSchema   *configSchemaHandler.Handler
	ConfigCustoms  *configCustomsHandler.Handler
	ConfigSave     *configSaveHandler.Handler
	ConfigValidate *configValidateHandler.Handler
	CustomCreate   *customCreateHandler.Handler
	CustomDelete   *customDeleteHandler.Handler
	ProviderCheck  *providerCheckHandler.Handler

	McpSessionsGet   *mcpSessionsGetHandler.Handler
	McpSessionRevoke *mcpSessionRevokeHandler.Handler
}

// Server implements oas.Handler (by forwarding to the per-action handlers) and
// oas.SecurityHandler.
type Server struct {
	h       Handlers
	session *web.Session
}

// New builds the composite from the session and the per-action handlers.
func New(session *web.Session, h Handlers) *Server { return &Server{h: h, session: session} }

// ---- forwarded operations -------------------------------------------------------

func (s *Server) Healthz(ctx context.Context) (oas.HealthzOK, error) {
	return s.h.Healthz.Healthz(ctx)
}

func (s *Server) Sub(ctx context.Context, params oas.SubParams) (oas.SubRes, error) {
	return s.h.Sub.Sub(ctx, params)
}

func (s *Server) SubRules(ctx context.Context, params oas.SubRulesParams) (oas.SubRulesRes, error) {
	return s.h.Sub.SubRules(ctx, params)
}

func (s *Server) SubProxies(ctx context.Context, params oas.SubProxiesParams) (oas.SubProxiesRes, error) {
	return s.h.Sub.SubProxies(ctx, params)
}

func (s *Server) SubGroupProxies(ctx context.Context, params oas.SubGroupProxiesParams) (oas.SubGroupProxiesRes, error) {
	return s.h.Sub.SubGroupProxies(ctx, params)
}

func (s *Server) SubInboundProxies(ctx context.Context, params oas.SubInboundProxiesParams) (oas.SubInboundProxiesRes, error) {
	return s.h.Sub.SubInboundProxies(ctx, params)
}

func (s *Server) Rules(ctx context.Context, params oas.RulesParams) (oas.RulesRes, error) {
	return s.h.Rules.Rules(ctx, params)
}

func (s *Server) Login(ctx context.Context, req *oas.LoginReq) (oas.LoginRes, error) {
	return s.h.Login.Login(ctx, req)
}

func (s *Server) LoginPage(ctx context.Context, params oas.LoginPageParams) (oas.LoginPageRes, error) {
	return s.h.Login.LoginPage(ctx, params)
}

func (s *Server) Logout(ctx context.Context) (*oas.LogoutNoContent, error) {
	return s.h.Logout.Logout(ctx)
}

func (s *Server) AdminShell(ctx context.Context, params oas.AdminShellParams) (oas.AdminShellRes, error) {
	return s.h.AdminShell.AdminShell(ctx, params)
}

func (s *Server) AdminShellView(ctx context.Context, params oas.AdminShellViewParams) (oas.AdminShellViewRes, error) {
	return s.h.AdminShell.AdminShellView(ctx, params)
}

func (s *Server) DeviceNamesGet(ctx context.Context, params oas.DeviceNamesGetParams) (oas.DeviceNamesGetRes, error) {
	return s.h.DeviceNamesGet.DeviceNamesGet(ctx, params)
}

func (s *Server) DeviceNameDelete(ctx context.Context, req *oas.DeviceNameDeleteReq, params oas.DeviceNameDeleteParams) (oas.DeviceNameDeleteRes, error) {
	return s.h.DeviceNameDelete.DeviceNameDelete(ctx, req, params)
}

func (s *Server) DeviceNameSave(ctx context.Context, req *oas.DeviceNameSaveReq, params oas.DeviceNameSaveParams) (oas.DeviceNameSaveRes, error) {
	return s.h.DeviceNameSave.DeviceNameSave(ctx, req, params)
}

func (s *Server) UserSubscriptionClientDelete(ctx context.Context, req *oas.UserSubscriptionClientDeleteReq, params oas.UserSubscriptionClientDeleteParams) (oas.UserSubscriptionClientDeleteRes, error) {
	return s.h.UserSubscriptionClientDelete.UserSubscriptionClientDelete(ctx, req, params)
}

func (s *Server) UserSubscriptionClientsClear(ctx context.Context, params oas.UserSubscriptionClientsClearParams) (oas.UserSubscriptionClientsClearRes, error) {
	return s.h.UserSubscriptionClientsClear.UserSubscriptionClientsClear(ctx, params)
}

func (s *Server) UserSubscriptionClients(ctx context.Context, params oas.UserSubscriptionClientsParams) (oas.UserSubscriptionClientsRes, error) {
	return s.h.UserSubscriptionClients.UserSubscriptionClients(ctx, params)
}

func (s *Server) UsersLive(ctx context.Context, params oas.UsersLiveParams) (oas.UsersLiveRes, error) {
	return s.h.UsersLive.UsersLive(ctx, params)
}

func (s *Server) UsersGet(ctx context.Context, params oas.UsersGetParams) (oas.UsersGetRes, error) {
	return s.h.UsersGet.UsersGet(ctx, params)
}

func (s *Server) UserCreate(ctx context.Context, req *oas.UserCreateReq) (oas.UserCreateRes, error) {
	return s.h.UserCreate.UserCreate(ctx, req)
}

func (s *Server) UserEdit(ctx context.Context, req *oas.UserEditReq) (oas.UserEditRes, error) {
	return s.h.UserEdit.UserEdit(ctx, req)
}

func (s *Server) UserDelete(ctx context.Context, req *oas.UserDeleteReq) (oas.UserDeleteRes, error) {
	return s.h.UserDelete.UserDelete(ctx, req)
}

func (s *Server) UserRecreate(ctx context.Context, req *oas.UserRecreateReq) (oas.UserRecreateRes, error) {
	return s.h.UserRecreate.UserRecreate(ctx, req)
}

func (s *Server) NodesGet(ctx context.Context) (oas.NodesGetRes, error) {
	return s.h.NodesGet.NodesGet(ctx)
}

func (s *Server) NodeSave(ctx context.Context, req *oas.NodeSaveReq) (oas.NodeSaveRes, error) {
	return s.h.NodeSave.NodeSave(ctx, req)
}

func (s *Server) NodeImportVless(ctx context.Context, req *oas.NodeImportVlessReq) (oas.NodeImportVlessRes, error) {
	return s.h.NodeImportVless.NodeImportVless(ctx, req)
}

func (s *Server) NodeDelete(ctx context.Context, req *oas.NodeDeleteReq) (oas.NodeDeleteRes, error) {
	return s.h.NodeDelete.NodeDelete(ctx, req)
}

func (s *Server) ProxiesGet(ctx context.Context) (oas.ProxiesGetRes, error) {
	return s.h.ProxiesGet.ProxiesGet(ctx)
}

func (s *Server) ProxySave(ctx context.Context, req *oas.ProxySaveReq) (oas.ProxySaveRes, error) {
	return s.h.ProxySave.ProxySave(ctx, req)
}

func (s *Server) ProxyDelete(ctx context.Context, req *oas.ProxyDeleteReq) (oas.ProxyDeleteRes, error) {
	return s.h.ProxyDelete.ProxyDelete(ctx, req)
}

func (s *Server) ProxyTest(ctx context.Context, req *oas.ProxyTestReq) (oas.ProxyTestRes, error) {
	return s.h.ProxyTest.ProxyTest(ctx, req)
}

func (s *Server) ProxyPassword(ctx context.Context, req *oas.ProxyPasswordReq) (oas.ProxyPasswordRes, error) {
	return s.h.ProxyPassword.ProxyPassword(ctx, req)
}

func (s *Server) ConfigGet(ctx context.Context, params oas.ConfigGetParams) (oas.ConfigGetRes, error) {
	return s.h.ConfigGet.ConfigGet(ctx, params)
}

func (s *Server) ConfigSchema(ctx context.Context) (oas.ConfigSchemaRes, error) {
	return s.h.ConfigSchema.ConfigSchema(ctx)
}

func (s *Server) ConfigCustoms(ctx context.Context, params oas.ConfigCustomsParams) (oas.ConfigCustomsRes, error) {
	return s.h.ConfigCustoms.ConfigCustoms(ctx, params)
}

func (s *Server) ConfigSave(ctx context.Context, req *oas.ConfigSaveReq) (oas.ConfigSaveRes, error) {
	return s.h.ConfigSave.ConfigSave(ctx, req)
}

func (s *Server) ConfigValidate(ctx context.Context, req *oas.ConfigValidateReq) (oas.ConfigValidateRes, error) {
	return s.h.ConfigValidate.ConfigValidate(ctx, req)
}

func (s *Server) CustomCreate(ctx context.Context, req *oas.CustomCreateReq) (oas.CustomCreateRes, error) {
	return s.h.CustomCreate.CustomCreate(ctx, req)
}

func (s *Server) CustomDelete(ctx context.Context, req *oas.CustomDeleteReq) (oas.CustomDeleteRes, error) {
	return s.h.CustomDelete.CustomDelete(ctx, req)
}

func (s *Server) ProviderCheck(ctx context.Context, req *oas.ProviderCheckReq) (oas.ProviderCheckRes, error) {
	return s.h.ProviderCheck.ProviderCheck(ctx, req)
}

func (s *Server) McpSessionsGet(ctx context.Context) (oas.McpSessionsGetRes, error) {
	return s.h.McpSessionsGet.McpSessionsGet(ctx)
}

func (s *Server) McpSessionRevoke(ctx context.Context, req *oas.McpSessionRevokeReq) (oas.McpSessionRevokeRes, error) {
	return s.h.McpSessionRevoke.McpSessionRevoke(ctx, req)
}

// ---- security + errors ----------------------------------------------------------

// HandleAdminSession validates the admin session cookie for the secured operations.
func (s *Server) HandleAdminSession(ctx context.Context, _ oas.OperationName, t oas.AdminSession) (context.Context, error) {
	if s.session.Valid(t.APIKey) {
		return ctx, nil
	}

	return ctx, errUnauthorized
}

// ErrorHandler maps the failures that bypass the operation handlers — an absent/invalid
// session and a malformed request — to an idiomatic 4xx with a generic {errMessage},
// logging each (there is no handler context to log them otherwise). A 500 here is a
// plain error a handler returned; the handler already logged it with its own operation
// context, so it is NOT re-logged generically.
func (s *Server) ErrorHandler(_ context.Context, w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusInternalServerError, "Internal error"

	var secErr *ogenerrors.SecurityError

	switch {
	case errors.Is(err, errUnauthorized), errors.As(err, &secErr):
		status, msg = http.StatusUnauthorized, "Authorization required"

		slog.Warn("api: unauthorized request", "path", r.URL.Path)
	case isBadRequest(err):
		status, msg = http.StatusBadRequest, "Bad request"

		slog.Warn("api: malformed request", "path", r.URL.Path, "err", err)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(oas.ErrorResponse{ErrMessage: msg})
}

// isBadRequest reports whether err is an ogen request/params decode or validation
// failure (client sent something malformed or schema-invalid).
func isBadRequest(err error) bool {
	var dec *ogenerrors.DecodeRequestError

	var par *ogenerrors.DecodeParamsError

	return errors.As(err, &dec) || errors.As(err, &par)
}

// ensure the interfaces are satisfied.
var (
	_ oas.Handler         = (*Server)(nil)
	_ oas.SecurityHandler = (*Server)(nil)
)
