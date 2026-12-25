package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/dto"
	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testUserID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

// stubService 记录调用次数与收到的用户身份，便于验证「只作用于本人」。
type stubService struct {
	getCalls    int
	saveCalls   int
	resetCalls  int
	lastUserID  uuid.UUID
	saveOut     int64
	saveAudited bool
	saveErr     error
	resetErr    error
}

func (s *stubService) Get(context.Context, uuid.UUID) (*dto.MenuPreferencesResponse, error) {
	s.getCalls++
	return &dto.MenuPreferencesResponse{Version: 0, Preferences: []dto.MenuPreferenceResponse{}}, nil
}

func (s *stubService) Save(_ context.Context, userID uuid.UUID, _ *dto.UpdateMenuPreferencesRequest, _ service.AuditInfo) (int64, bool, error) {
	s.saveCalls++
	s.lastUserID = userID
	return s.saveOut, s.saveAudited, s.saveErr
}

func (s *stubService) Reset(_ context.Context, userID uuid.UUID, _ service.AuditInfo) (int64, bool, error) {
	s.resetCalls++
	s.lastUserID = userID
	return 1, false, s.resetErr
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
func newTestRouter(t *testing.T, svc service.MenuPreferenceService, perms []string, suppressed *bool) *gin.Engine {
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
	RegisterRoutes(protected, NewMenuPreferenceHandler(svc), &stubCache{perms: perms})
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

// TestGetRequiresReadPermission 无 read 权限时 403，且不进入业务层。
func TestGetRequiresReadPermission(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"workspace:read"}, nil)

	w := doRequest(t, r, http.MethodGet, "/api/v1/me/menu-preferences", "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, 0, svc.getCalls, "无权限不得进入 Service")
}

// TestGetWithPermission 有 read 权限时返回个人偏好信封。
func TestGetWithPermission(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"menu-prefs.preference.read"}, nil)

	w := doRequest(t, r, http.MethodGet, "/api/v1/me/menu-preferences", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, svc.getCalls)
}

// TestSaveRequiresUpdatePermission 只有 read 权限时禁止保存（权限点分离）。
func TestSaveRequiresUpdatePermission(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"menu-prefs.preference.read"}, nil)

	body := `{"expected_version":0,"preferences":[{"menu_code":"/task","enabled":true,"sort_order":0}]}`
	w := doRequest(t, r, http.MethodPut, "/api/v1/me/menu-preferences", body)
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, 0, svc.saveCalls)
}

// TestSaveUsesJWTUserAndMarksAudit 保存使用 JWT 用户身份（而非请求体），
// 业务审计已写入时抑制通用审计重复记录。
func TestSaveUsesJWTUserAndMarksAudit(t *testing.T) {
	svc := &stubService{saveOut: 2, saveAudited: true}
	var suppressed bool
	r := newTestRouter(t, svc, []string{"menu-prefs.preference.update"}, &suppressed)

	body := `{"expected_version":1,"preferences":[{"menu_code":"/task","enabled":false,"sort_order":0}],"user_id":"` + uuid.NewString() + `"}`
	w := doRequest(t, r, http.MethodPut, "/api/v1/me/menu-preferences", body)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, svc.saveCalls)
	assert.Equal(t, testUserID, svc.lastUserID, "必须使用 JWT 中的用户，忽略请求体 user_id")
	assert.True(t, suppressed)
	assert.Contains(t, w.Body.String(), `"version":2`)
	assert.Contains(t, w.Body.String(), `"request_id"`)
}

// TestResetRequiresResetPermission 恢复默认需要独立权限点。
func TestResetRequiresResetPermission(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"menu-prefs.preference.read", "menu-prefs.preference.update"}, nil)

	w := doRequest(t, r, http.MethodPost, "/api/v1/me/menu-preferences/reset", "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, 0, svc.resetCalls)

	r2 := newTestRouter(t, svc, []string{"menu-prefs.preference.reset"}, nil)
	w2 := doRequest(t, r2, http.MethodPost, "/api/v1/me/menu-preferences/reset", "")
	assert.Equal(t, http.StatusOK, w2.Code)
	assert.Equal(t, 1, svc.resetCalls)
	assert.Equal(t, testUserID, svc.lastUserID)
}

// TestSaveInvalidBody 请求体缺少 preferences 时返回 400。
func TestSaveInvalidBody(t *testing.T) {
	svc := &stubService{}
	r := newTestRouter(t, svc, []string{"menu-prefs.preference.update"}, nil)

	w := doRequest(t, r, http.MethodPut, "/api/v1/me/menu-preferences", `{"expected_version":0}`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, 0, svc.saveCalls)
}
