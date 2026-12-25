package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	rbacService "github.com/Yogdunana/StarByte/backend/internal/rbac/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// fakePermissionCache 仅用于权限闸门测试，不访问 Redis。
type fakePermissionCache struct {
	perms []string
	super bool
}

func (f *fakePermissionCache) GetUserPermissions(context.Context, uuid.UUID) ([]string, error) {
	return f.perms, nil
}

func (f *fakePermissionCache) InvalidateUserPermissions(context.Context, uuid.UUID) error { return nil }

func (f *fakePermissionCache) InvalidateRolePermissions(context.Context, uuid.UUID) error { return nil }

func (f *fakePermissionCache) IsSuperAdmin(context.Context, uuid.UUID) (bool, error) {
	return f.super, nil
}

func (f *fakePermissionCache) GetUserPermissionsAndSuperAdmin(context.Context, uuid.UUID) ([]string, bool, error) {
	return f.perms, f.super, nil
}

func (f *fakePermissionCache) GetUserRoleCodes(context.Context, uuid.UUID) ([]string, error) {
	return nil, nil
}

var _ rbacService.PermissionCacheService = (*fakePermissionCache)(nil)

// TestWorkspaceActivatePermissionGate 验证 workspace:apply 由
// PermissionRequired 中间件 fail-closed 校验，权限不足时业务 handler 不被调用。
func TestWorkspaceActivatePermissionGate(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name         string
		perms        []string
		super        bool
		declarePerm  bool
		username     string
		wantStatus   int
		wantBusiness bool
	}{
		{"无权限被拒绝", nil, false, true, "member", http.StatusForbidden, false},
		{"有权限放行", []string{"workspace:apply"}, false, true, "member", http.StatusOK, true},
		{"超级管理员放行", nil, true, true, "anyone", http.StatusOK, true},
		{"未声明权限码 fail-closed", []string{"workspace:apply"}, false, false, "member", http.StatusInternalServerError, false},
		// 禁止按用户名/角色名特判绕过 RBAC
		{"用户名 president 但无权限仍拒绝", nil, false, true, "president", http.StatusForbidden, false},
		{"用户名 super_admin 但无权限仍拒绝", nil, false, true, "super_admin", http.StatusForbidden, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cache := &fakePermissionCache{perms: tc.perms, super: tc.super}
			businessCalled := false
			userID := uuid.New()

			r := gin.New()
			r.Use(func(c *gin.Context) {
				c.Set(auth.ContextKeyUserID, userID.String())
				c.Set(auth.ContextKeyUsername, tc.username)
				c.Next()
			})

			var group *gin.RouterGroup
			if tc.declarePerm {
				group = r.Group("",
					middleware.RequirePermission("workspace:apply"),
					middleware.PermissionRequired(cache))
			} else {
				group = r.Group("", middleware.PermissionRequired(cache))
			}
			group.PUT("/system/workspace-templates/:id/activate", func(c *gin.Context) {
				businessCalled = true
				c.JSON(http.StatusOK, gin.H{"code": 0})
			})

			req := httptest.NewRequest(http.MethodPut,
				"/system/workspace-templates/"+uuid.NewString()+"/activate", nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			assert.Equal(t, tc.wantStatus, w.Code)
			assert.Equal(t, tc.wantBusiness, businessCalled,
				"权限校验失败时不得进入业务修改逻辑")
		})
	}
}
