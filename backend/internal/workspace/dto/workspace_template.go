package dto

import (
	"encoding/json"
	"time"
)

// MenuConfigItem 模板菜单配置元素（workspace_templates.menu_config 的数组项）。
//
// Visible 使用指针以区分三种语义（与 v8 方案三态一致）：
//   - 未设置（nil）＝模板默认显示（等价 true）；
//   - false ＝模板默认隐藏（有权限用户可经个人偏好重新开启）；
//   - true ＝模板默认显示。
//
// Path 仅允许引用 routes.tsx 中真实存在的顶层菜单路由，
// 由服务层校验结构、前端按权限白名单过滤。
type MenuConfigItem struct {
	Path     string `json:"path" binding:"required,max=255"`
	Visible  *bool  `json:"visible,omitempty"`
	GroupKey string `json:"group_key" binding:"omitempty,max=32"`
}

// TemplateResponse 模板管理接口的完整响应。
type TemplateResponse struct {
	ID          string          `json:"id"`
	Code        string          `json:"code"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	IsSystem    bool            `json:"is_system"`
	IsActive    bool            `json:"is_active"`
	MenuConfig  json.RawMessage `json:"menu_config"`
	CreatedBy   *string         `json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// CreateTemplateRequest 创建自定义模板（is_system 恒为 false，不自动激活）。
type CreateTemplateRequest struct {
	Code        string           `json:"code" binding:"required,max=50"`
	Name        string           `json:"name" binding:"required,max=100"`
	Description string           `json:"description" binding:"max=255"`
	MenuConfig  []MenuConfigItem `json:"menu_config"`
}

// UpdateTemplateRequest 更新模板。系统模板禁止修改 code（请求体不包含 code 字段）。
type UpdateTemplateRequest struct {
	Name        *string           `json:"name" binding:"omitempty,max=100"`
	Description *string           `json:"description" binding:"omitempty,max=255"`
	MenuConfig  *[]MenuConfigItem `json:"menu_config"`
}

// ListTemplatesRequest 模板分页列表查询。
type ListTemplatesRequest struct {
	Page     int `form:"page" binding:"omitempty,min=1"`
	PageSize int `form:"page_size" binding:"omitempty,min=1,max=100"`
}

// ActiveTemplateResponse 当前激活模板（GET /workspace/templates/active，仅 JWT）。
// 无激活模板时后端返回 data=null，前端回退静态默认菜单。
type ActiveTemplateResponse struct {
	ID         string          `json:"id"`
	Code       string          `json:"code"`
	Name       string          `json:"name"`
	MenuConfig json.RawMessage `json:"menu_config"`
}
