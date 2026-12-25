package handler

import (
	rbacService "github.com/Yogdunana/StarByte/backend/internal/rbac/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/gin-gonic/gin"
)

// withPermission 为路由组挂上「声明权限码 + 校验权限」中间件。
// 未声明权限码的路由会被 PermissionRequired 以 fail-closed 方式拒绝。
func withPermission(group *gin.RouterGroup, permCode string, cacheService rbacService.PermissionCacheService) *gin.RouterGroup {
	g := group.Group("")
	g.Use(middleware.RequirePermission(permCode))
	g.Use(middleware.PermissionRequired(cacheService))
	return g
}

// RegisterRoutes 注册个人菜单偏好接口（前缀 /api/v1）。
//
//	GET  /me/menu-preferences         menu-prefs.preference.read
//	PUT  /me/menu-preferences         menu-prefs.preference.update
//	POST /me/menu-preferences/reset   menu-prefs.preference.reset
//
// 三个权限码均只作用于「当前登录用户自己」的偏好，
// 不存在按 user_id 操作的接口，因此管理员也无法代改他人偏好（PRD §6.2）。
func RegisterRoutes(r *gin.RouterGroup, h *MenuPreferenceHandler, cacheService rbacService.PermissionCacheService) {
	g := r.Group("/me/menu-preferences")

	read := withPermission(g, "menu-prefs.preference.read", cacheService)
	read.GET("", h.Get)

	update := withPermission(g, "menu-prefs.preference.update", cacheService)
	update.PUT("", h.Save)

	reset := withPermission(g, "menu-prefs.preference.reset", cacheService)
	reset.POST("/reset", h.Reset)
}
