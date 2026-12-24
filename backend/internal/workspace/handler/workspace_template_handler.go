package handler

import (
	"github.com/Yogdunana/StarByte/backend/internal/workspace/dto"
	"github.com/Yogdunana/StarByte/backend/internal/workspace/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// WorkspaceTemplateHandler 工作空间模板管理接口。
//
// 权限校验全部由 RegisterRoutes 中的 PermissionRequired 中间件完成（fail-closed），
// handler 不做任何用户名/角色名特判。
type WorkspaceTemplateHandler struct {
	svc service.WorkspaceTemplateService
}

func NewWorkspaceTemplateHandler(svc service.WorkspaceTemplateService) *WorkspaceTemplateHandler {
	return &WorkspaceTemplateHandler{svc: svc}
}

// List 模板列表
// @Summary 工作空间模板列表
// @Description 分页列出工作空间模板，系统预置模板优先
// @Tags 工作空间模板
// @Produce json
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Success 200 {object} response.Response
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Router /system/workspace-templates [get]
// @Security BearerAuth
func (h *WorkspaceTemplateHandler) List(c *gin.Context) {
	var q dto.ListTemplatesRequest
	if err := c.ShouldBindQuery(&q); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	page, pageSize := q.Page, q.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	list, total, err := h.svc.List(c.Request.Context(), page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Page(c, list, total, page, pageSize)
}

// Get 模板详情
// @Summary 工作空间模板详情
// @Description 按 ID 获取模板详情
// @Tags 工作空间模板
// @Produce json
// @Param id path string true "模板 ID"
// @Success 200 {object} response.Response{data=dto.TemplateResponse}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Router /system/workspace-templates/{id} [get]
// @Security BearerAuth
func (h *WorkspaceTemplateHandler) Get(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	out, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Create 创建自定义模板
// @Summary 创建工作空间模板
// @Description 创建自定义模板（is_system 恒为 false，不自动激活）
// @Tags 工作空间模板
// @Accept json
// @Produce json
// @Param request body dto.CreateTemplateRequest true "模板内容"
// @Success 200 {object} response.Response{data=dto.TemplateResponse}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Router /system/workspace-templates [post]
// @Security BearerAuth
func (h *WorkspaceTemplateHandler) Create(c *gin.Context) {
	var req dto.CreateTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	userID, err := currentUserID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	out, err := h.svc.Create(c.Request.Context(), &req, &userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Update 更新模板
// @Summary 更新工作空间模板
// @Description 更新名称/描述/菜单配置；code 不可修改，系统预置模板同样可编辑
// @Tags 工作空间模板
// @Accept json
// @Produce json
// @Param id path string true "模板 ID"
// @Param request body dto.UpdateTemplateRequest true "更新内容"
// @Success 200 {object} response.Response{data=dto.TemplateResponse}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Router /system/workspace-templates/{id} [put]
// @Security BearerAuth
func (h *WorkspaceTemplateHandler) Update(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	var req dto.UpdateTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 通用审计中间件记录本次写操作；这里补写变更前快照（PRD §8）。
	before, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	middleware.SetAuditSnapshot(c, "workspace_template", id.String(), before)

	out, err := h.svc.Update(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Delete 删除模板
// @Summary 删除工作空间模板
// @Description 删除自定义模板；系统预置模板与当前激活模板禁止删除（后端强制）
// @Tags 工作空间模板
// @Produce json
// @Param id path string true "模板 ID"
// @Success 200 {object} response.Response
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Router /system/workspace-templates/{id} [delete]
// @Security BearerAuth
func (h *WorkspaceTemplateHandler) Delete(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	audited, err := h.svc.Delete(c.Request.Context(), id, auditInfo(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	// 业务审计已随事务提交写入，抑制通用审计中间件重复记录。
	if audited {
		middleware.MarkBusinessAudited(c)
	}
	response.OKWithoutData(c)
}

// Activate 激活模板
// @Summary 激活工作空间模板
// @Description 将模板设为全系统唯一激活模板；重复激活幂等成功且不产生业务审计
// @Tags 工作空间模板
// @Produce json
// @Param id path string true "模板 ID"
// @Success 200 {object} response.Response
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Router /system/workspace-templates/{id}/activate [put]
// @Security BearerAuth
func (h *WorkspaceTemplateHandler) Activate(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	audited, err := h.svc.Activate(c.Request.Context(), id, auditInfo(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	// 幂等激活（audited=false）不抑制：通用中间件会留下一条无状态变化的请求日志，
	// 但不会产生重复的「业务审计」记录（PRD §3.5）。
	if audited {
		middleware.MarkBusinessAudited(c)
	}
	response.OKWithoutData(c)
}

// GetActive 当前激活模板
// @Summary 获取当前激活模板
// @Description 返回全系统当前激活模板；无激活模板时 data=null，前端回退静态默认菜单
// @Tags 工作空间模板
// @Produce json
// @Success 200 {object} response.Response{data=dto.ActiveTemplateResponse}
// @Failure 401 {object} response.Response
// @Router /workspace/templates/active [get]
// @Security BearerAuth
func (h *WorkspaceTemplateHandler) GetActive(c *gin.Context) {
	out, err := h.svc.GetActive(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	// 无激活模板时按 data=null 返回，前端据此回退静态菜单。
	response.OK(c, out)
}

// parseID 解析路径参数中的模板 ID。
func parseID(c *gin.Context) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return uuid.Nil, response.NewError(response.CodeBadRequest, "无效的ID")
	}
	return id, nil
}

// currentUserID 取当前登录用户 ID（由 JWTAuth 中间件写入 context）。
func currentUserID(c *gin.Context) (uuid.UUID, error) {
	raw := auth.GetUserID(c)
	if raw == "" {
		return uuid.Nil, response.NewUnauthorizedError("用户未认证")
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, response.NewError(response.CodeBadRequest, "无效的用户ID")
	}
	return id, nil
}

// auditInfo 从 gin.Context 提取事务内业务审计所需的上下文。
func auditInfo(c *gin.Context) service.AuditInfo {
	info := service.AuditInfo{
		Username:  auth.GetUsername(c),
		RequestID: c.GetString("request_id"),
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
