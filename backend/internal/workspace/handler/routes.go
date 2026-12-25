package handler

import (
	rbacService "github.com/Yogdunana/StarByte/backend/internal/rbac/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/gin-gonic/gin"
)

// withPermission 为路由组挂上「声明权限码 + 校验权限」中间件。
//
// RequirePermission 只把权限码写入 context，PermissionRequired 真正校验；
// 未声明权限码的路由会被 fail-closed 拒绝。
func withPermission(group *gin.RouterGroup, permCode string, cacheService rbacService.PermissionCacheService) *gin.RouterGroup {
	g := group.Group("")
	g.Use(middleware.RequirePermission(permCode))
	g.Use(middleware.PermissionRequired(cacheService))
	return g
}

// RegisterRoutes 注册工作空间模板接口（前缀 /api/v1）。
//
//	GET    /system/workspace-templates              workspace:read
//	GET    /system/workspace-templates/:id          workspace:read
//	POST   /system/workspace-templates              workspace:create
//	PUT    /system/workspace-templates/:id          workspace:update
//	DELETE /system/workspace-templates/:id          workspace:delete
//	PUT    /system/workspace-templates/:id/activate workspace:apply
//	GET    /workspace/templates/active              仅 JWT
func RegisterRoutes(r *gin.RouterGroup, h *WorkspaceTemplateHandler, cacheService rbacService.PermissionCacheService) {
	g := r.Group("/system/workspace-templates")

	read := withPermission(g, "workspace:read", cacheService)
	read.GET("", h.List)
	read.GET("/:id", h.Get)

	create := withPermission(g, "workspace:create", cacheService)
	create.POST("", h.Create)

	update := withPermission(g, "workspace:update", cacheService)
	update.PUT("/:id", h.Update)

	apply := withPermission(g, "workspace:apply", cacheService)
	apply.PUT("/:id/activate", h.Activate)

	del := withPermission(g, "workspace:delete", cacheService)
	del.DELETE("/:id", h.Delete)

	// 当前激活模板：仅需 JWT（protected 组已挂 JWTAuth），不要求管理权限，
	// 普通登录用户也要能拉取默认菜单（PRD §6）。
	r.GET("/workspace/templates/active", h.GetActive)
}
