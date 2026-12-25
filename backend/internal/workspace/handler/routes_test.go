package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/workspace/dto"
	"github.com/Yogdunana/StarByte/backend/internal/workspace/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testUserID = uuid.MustParse("11111111-1111-4111-8111-111111111111")

// stubService 记录调用次数并返回预置结果，用于验证 handler 的路由/权限/审计抑制行为。
type stubService struct {
	listCalls     int
	getCalls      int
	createCalls   int
	updateCalls   int
	deleteCalls   int
	activateCalls int
	activeCalls   int

	listOut   []dto.TemplateResponse
	listTotal int64
	listErr   error

	oneOut *dto.TemplateResponse

	deleteAudited bool
	deleteErr     error
	activateAudit bool
	activateErr   error

	activeOut *dto.ActiveTemplateResponse

	lastAudit service.AuditInfo
}

func (s *stubService) List(context.Context, int, int) ([]dto.TemplateResponse, int64, error) {
	s.listCalls++
	return s.listOut, s.listTotal, s.listErr
}

func (s *stubService) Get(context.Context, uuid.UUID) (*dto.TemplateResponse, error) {
	s.getCalls++
	return s.oneOut, nil
}

func (s *stubService) Create(context.Context, *dto.CreateTemplateRequest, *uuid.UUID) (*dto.TemplateResponse, error) {
	s.createCalls++
	return s.oneOut, nil
}

func (s *stubService) Update(context.Context, uuid.UUID, *dto.UpdateTemplateRequest) (*dto.TemplateResponse, error) {
	s.updateCalls++
	return s.oneOut, nil
}

func (s *stubService) Delete(_ context.Context, _ uuid.UUID, info service.AuditInfo) (bool, error) {
	s.deleteCalls++
	s.lastAudit = info
	return s.deleteAudited, s.deleteErr
}

func (s *stubService) Activate(_ context.Context, _ uuid.UUID, info service.AuditInfo) (bool, error) {
	s.activateCalls++
	s.lastAudit = info
	return s.activateAudit, s.activateErr
}

func (s *stubService) GetActive(context.Context) (*dto.ActiveTemplateResponse, error) {
	s.activeCalls++
	return s.activeOut, nil
}

// stubCache 实现 rbacService.PermissionCacheService 的最小集合。
type stubCache struct {
	perms []string
	super bool
}

func (c *stubCache) GetUserPermissions(context.Context, uuid.UUID) ([]string, error) {
	return c.perms, nil
}

func (c *stubCache) InvalidateUserPermissions(context.Context, uuid.UUID) error { return nil }
func (c *stubCache) InvalidateRolePermissions(context.Context, uuid.UUID) error { return nil }
func (c *stubCache) IsSuperAdmin(context.Context, uuid.UUID) (bool, error)      { return c.super, nil }

func (c *stubCache) GetUserPermissionsAndSuperAdmin(context.Context, uuid.UUID) ([]string, bool, error) {
	return c.perms, c.super, nil
}

func (c *stubCache) GetUserRoleCodes(context.Context, uuid.UUID) ([]string, error) {
	return nil, nil
}

// newTestRouter 构造带「伪 JWT + 审计抑制探针」的路由。
// 探针在 c.Next() 之后读取抑制标志，等价于通用审计中间件的判断时机。
func newTestRouter(t *testing.T, svc service.WorkspaceTemplateService, perms []string, suppressed *bool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	protected := r.Group("/api/v1")
	protected.Use(func(c *gin.Context) {
		c.Set(auth.ContextKeyUserID, testUserID.String())
		c.Set(auth.ContextKeyUsername, "tester")
		c.Next()
	})
	protected.Use(func(c *gin.Context) {
		c.Next()
		if suppressed != nil {
			*suppressed = middleware.IsBusinessAudited(c)
		}
	})
	RegisterRoutes(protected, NewWorkspaceTemplateHandler(svc), &stubCache{perms: perms})
	return r
}

func doRequest(t *testing.T, r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// TestListRequiresReadPermission 无 workspace:read 时 403，且不进入业务。
func TestListRequiresReadPermission(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"member:read"}, nil)

	w := doRequest(t, r, http.MethodGet, "/api/v1/system/workspace-templates", "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, 0, svc.listCalls, "无权限不得进入 Service")
}

// TestListWithReadPermission 有权限时返回分页信封。
func TestListWithReadPermission(t *testing.T) {
	svc := &stubService{
		listOut:   []dto.TemplateResponse{{ID: uuid.NewString(), Code: "default", Name: "默认"}},
		listTotal: 1,
	}
	r := newTestRouter(t, svc, []string{"workspace:read"}, nil)

	w := doRequest(t, r, http.MethodGet, "/api/v1/system/workspace-templates?page=1&page_size=10", "")
	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		Code int `json:"code"`
		Data struct {
			List     []dto.TemplateResponse `json:"list"`
			Total    int64                  `json:"total"`
			Page     int                    `json:"page"`
			PageSize int                    `json:"page_size"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 0, resp.Code)
	assert.Len(t, resp.Data.List, 1)
	assert.Equal(t, int64(1), resp.Data.Total)
	assert.Equal(t, 1, resp.Data.Page)
	assert.Equal(t, 10, resp.Data.PageSize)
}

// TestActivateRequiresApplyPermission 只有 read/update 的用户不能激活。
func TestActivateRequiresApplyPermission(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"workspace:read", "workspace:update"}, nil)

	w := doRequest(t, r, http.MethodPut, "/api/v1/system/workspace-templates/"+uuid.NewString()+"/activate", "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, 0, svc.activateCalls, "无 workspace:apply 不得进入 Service")
}

// TestDeleteRequiresDeletePermission 会长类角色无 delete：无权限即 403。
func TestDeleteRequiresDeletePermission(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"workspace:read", "workspace:create", "workspace:update", "workspace:apply"}, nil)

	w := doRequest(t, r, http.MethodDelete, "/api/v1/system/workspace-templates/"+uuid.NewString(), "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, 0, svc.deleteCalls)
}

// TestActivateMarksBusinessAudit 事务内审计提交后，handler 必须抑制通用审计。
func TestActivateMarksBusinessAudit(t *testing.T) {
	svc := &stubService{activateAudit: true}
	var suppressed bool
	r := newTestRouter(t, svc, []string{"workspace:apply"}, &suppressed)

	id := uuid.NewString()
	w := doRequest(t, r, http.MethodPut, "/api/v1/system/workspace-templates/"+id+"/activate", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, suppressed, "业务审计已写入时必须抑制通用中间件重复记录")
	assert.Equal(t, 1, svc.activateCalls)

	// 审计上下文是否正确从 gin.Context 提取
	require.NotNil(t, svc.lastAudit.UserID)
	assert.Equal(t, testUserID, *svc.lastAudit.UserID)
	assert.Equal(t, "tester", svc.lastAudit.Username)
	assert.Equal(t, http.MethodPut, svc.lastAudit.Method)
	assert.Equal(t, "/api/v1/system/workspace-templates/"+id+"/activate", svc.lastAudit.Path)
}

// TestActivateIdempotentNoSuppression 幂等激活（零业务审计）不得抑制通用审计。
func TestActivateIdempotentNoSuppression(t *testing.T) {
	svc := &stubService{activateAudit: false}
	suppressed := true // 置为 true，确认被重置为 false
	r := newTestRouter(t, svc, []string{"workspace:apply"}, &suppressed)

	w := doRequest(t, r, http.MethodPut, "/api/v1/system/workspace-templates/"+uuid.NewString()+"/activate", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.False(t, suppressed, "幂等激活不写业务审计，不应抑制通用审计")
}

// TestDeleteFailureNoSuppression 失败请求不得抑制审计（由中间件正常记录）。
func TestDeleteFailureNoSuppression(t *testing.T) {
	svc := &stubService{deleteErr: response.NewError(response.CodeWorkspaceTplProtected, "系统预置或当前激活的模板禁止删除")}
	suppressed := true
	r := newTestRouter(t, svc, []string{"workspace:delete"}, &suppressed)

	w := doRequest(t, r, http.MethodDelete, "/api/v1/system/workspace-templates/"+uuid.NewString(), "")
	assert.NotEqual(t, http.StatusOK, w.Code)
	assert.False(t, suppressed, "失败请求必须继续由通用审计记录")

	var resp struct {
		Code int `json:"code"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, response.CodeWorkspaceTplProtected, resp.Code)
}

// TestDeleteSuccessMarksAudit 删除成功且业务审计已写入时抑制。
func TestDeleteSuccessMarksAudit(t *testing.T) {
	svc := &stubService{deleteAudited: true}
	var suppressed bool
	r := newTestRouter(t, svc, []string{"workspace:delete"}, &suppressed)

	w := doRequest(t, r, http.MethodDelete, "/api/v1/system/workspace-templates/"+uuid.NewString(), "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, suppressed)
	assert.Equal(t, 1, svc.deleteCalls)
}

// TestGetActiveOnlyJWT 无任何 workspace 权限的普通用户也能读取激活模板（仅 JWT）。
func TestGetActiveOnlyJWT(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"member:read"}, nil)

	w := doRequest(t, r, http.MethodGet, "/api/v1/workspace/templates/active", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, svc.activeCalls)

	var resp struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 0, resp.Code)
	assert.JSONEq(t, "null", string(resp.Data), "无激活模板时 data 必须为 null")
}

// TestSuperAdminBypass 超管（cache 标记 super）无需显式权限码即可访问。
func TestSuperAdminBypass(t *testing.T) {
	svc := &stubService{listTotal: 0, listOut: []dto.TemplateResponse{}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	protected := r.Group("/api/v1")
	protected.Use(func(c *gin.Context) {
		c.Set(auth.ContextKeyUserID, testUserID.String())
		c.Next()
	})
	RegisterRoutes(protected, NewWorkspaceTemplateHandler(svc), &stubCache{super: true})

	w := doRequest(t, r, http.MethodGet, "/api/v1/system/workspace-templates", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, svc.listCalls)
}

// TestInvalidIDRejected 非法 UUID → 400，且不进入 Service。
func TestInvalidIDRejected(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"workspace:read"}, nil)

	w := doRequest(t, r, http.MethodGet, "/api/v1/system/workspace-templates/not-a-uuid", "")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, 0, svc.getCalls)
}

// TestUpdateFetchesBeforeSnapshot 更新前必须读取旧实体作为 before 快照，
// 且更新走通用审计（不抑制）。
func TestUpdateFetchesBeforeSnapshot(t *testing.T) {
	svc := &stubService{oneOut: &dto.TemplateResponse{ID: uuid.NewString(), Code: "default", Name: "旧名称"}}
	var suppressed bool
	r := newTestRouter(t, svc, []string{"workspace:update"}, &suppressed)

	id := uuid.NewString()
	w := doRequest(t, r, http.MethodPut, "/api/v1/system/workspace-templates/"+id, `{"name":"新名称"}`)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, svc.getCalls, "必须读取旧实体以写入 before 快照")
	assert.Equal(t, 1, svc.updateCalls)
	assert.False(t, suppressed, "更新走通用审计，不应抑制")
}
