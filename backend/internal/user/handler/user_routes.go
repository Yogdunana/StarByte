package handler

import (
	rbacRepo "github.com/Yogdunana/StarByte/backend/internal/rbac/repo"
	rbacService "github.com/Yogdunana/StarByte/backend/internal/rbac/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterUserRoutes 注册用户路由（需要鉴权）
// db 与 deptRepo 用于计算数据权限范围，缺省时用户详情/更新按无范围处理（保持原有测试可用）。
func RegisterUserRoutes(r *gin.RouterGroup, handler *UserHandler, cache rbacService.PermissionCacheService, db *gorm.DB, deptRepo rbacRepo.DepartmentRepo) {
	user := r.Group("/user")
	{
		user.GET("/me", handler.GetCurrentUser)
		user.PUT("/profile", handler.UpdateProfile)
		user.PUT("/password", handler.ChangePassword)
	}

	users := r.Group("/users")
	{
		users.GET("", middleware.RequirePermission("user:read"), middleware.PermissionRequired(cache), handler.ListUser)
		users.GET("/:id",
			middleware.RequirePermission("user:read"),
			middleware.RequireDataScope("user"),
			middleware.PermissionRequired(cache),
			middleware.DataScopeMiddleware(db, deptRepo, cache),
			handler.GetUser,
		)
		users.POST("", middleware.RequirePermission("user:create"), middleware.PermissionRequired(cache), handler.CreateUser)
		users.PUT("/:id",
			middleware.RequirePermission("user:update"),
			middleware.RequireDataScope("user"),
			middleware.PermissionRequired(cache),
			middleware.DataScopeMiddleware(db, deptRepo, cache),
			handler.UpdateUser,
		)
		users.DELETE("/:id", middleware.RequirePermission("user:delete"), middleware.PermissionRequired(cache), handler.DeleteUser)
	}
}
