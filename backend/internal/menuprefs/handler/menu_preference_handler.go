package handler

import (
	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/dto"
	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// MenuPreferenceHandler 个人菜单偏好接口。
//
// 权限校验全部由 RegisterRoutes 中的 PermissionRequired 中间件完成，
// handler 不做任何角色名特判；用户身份一律取自 JWT（不接受请求体传 user_id）。
type MenuPreferenceHandler struct {
	svc service.MenuPreferenceService
}

func NewMenuPreferenceHandler(svc service.MenuPreferenceService) *MenuPreferenceHandler {
	return &MenuPreferenceHandler{svc: svc}
}

// Get 获取个人菜单偏好
// @Summary 获取个人菜单偏好
// @Description 返回当前登录用户的菜单显隐与排序偏好；无偏好时 version=0 且 preferences 为空数组
// @Tags 菜单设置
// @Produce json
// @Success 200 {object} response.Response{data=dto.MenuPreferencesResponse}
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Router /me/menu-preferences [get]
// @Security BearerAuth
func (h *MenuPreferenceHandler) Get(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	out, err := h.svc.Get(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Save 保存个人菜单偏好
// @Summary 保存个人菜单偏好
// @Description 整体替换当前用户的菜单偏好；expected_version 用于乐观锁，不一致返回 36001
// @Tags 菜单设置
// @Accept json
// @Produce json
// @Param request body dto.UpdateMenuPreferencesRequest true "偏好内容"
// @Success 200 {object} response.Response{data=dto.SaveMenuPreferencesResponse}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 409 {object} response.Response
// @Router /me/menu-preferences [put]
// @Security BearerAuth
func (h *MenuPreferenceHandler) Save(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	var req dto.UpdateMenuPreferencesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	version, audited, err := h.svc.Save(c.Request.Context(), userID, &req, auditInfo(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	if audited {
		middleware.MarkBusinessAudited(c)
	}
	response.OK(c, dto.SaveMenuPreferencesResponse{Version: version, RequestID: requestID(c)})
}

// Reset 恢复默认菜单配置
// @Summary 恢复默认菜单配置
// @Description 删除当前用户的全部个人偏好，恢复为当前工作空间模板默认菜单
// @Tags 菜单设置
// @Produce json
// @Success 200 {object} response.Response{data=dto.SaveMenuPreferencesResponse}
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Router /me/menu-preferences/reset [post]
// @Security BearerAuth
func (h *MenuPreferenceHandler) Reset(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	version, audited, err := h.svc.Reset(c.Request.Context(), userID, auditInfo(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	if audited {
		middleware.MarkBusinessAudited(c)
	}
	response.OK(c, dto.SaveMenuPreferencesResponse{Version: version, RequestID: requestID(c)})
}

// currentUserID 取当前登录用户 ID（由 JWTAuth 中间件写入 context）。
func currentUserID(c *gin.Context) (uuid.UUID, error) {
	raw := auth.GetUserID(c)
	if raw == "" {
		return uuid.Nil, service.ErrUnauthenticated
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, service.ErrInvalidUserID
	}
	return id, nil
}

// requestID 返回本次请求的追踪 ID（写入响应，便于与审计日志对齐）。
func requestID(c *gin.Context) string {
	if id := c.GetString("request_id"); id != "" {
		return id
	}
	if id := c.GetHeader("X-Request-ID"); id != "" {
		return id
	}
	return uuid.NewString()
}

// auditInfo 从 gin.Context 提取事务内业务审计所需的上下文。
func auditInfo(c *gin.Context) service.AuditInfo {
	info := service.AuditInfo{
		Username:  auth.GetUsername(c),
		RequestID: requestID(c),
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		Method:    c.Request.Method,
		Path:      c.Request.URL.Path,
	}
	if raw := auth.GetUserID(c); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			info.UserID = &id
		}
	}
	return info
}
