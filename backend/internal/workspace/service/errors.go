package service

import (
	"errors"

	"github.com/Yogdunana/StarByte/backend/pkg/database"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"gorm.io/gorm"
)

// 业务错误与 pkg/response 错误码的对应关系（35000-35999 workspace-template）：
//
//	35001 工作空间模板不存在
//	35002 系统预置或当前激活的模板禁止删除
//	35003 模板编码已存在
//	35004 menu_config 结构不合法
//	35005 模板激活冲突
var (
	ErrTemplateNotFound   = response.NewError(response.CodeWorkspaceTplNotFound, "工作空间模板不存在")
	ErrTemplateProtected  = response.NewError(response.CodeWorkspaceTplProtected, "系统预置或当前激活的模板禁止删除")
	ErrTemplateCodeExists = response.NewError(response.CodeWorkspaceTplCodeExists, "模板编码已存在")
	ErrActivateConflict   = response.NewError(response.CodeWorkspaceActivateBusy, "模板激活冲突，请刷新后重试")
)

// invalidConfig 构造带具体原因的 35004。
func invalidConfig(reason string) *response.AppError {
	return response.NewError(response.CodeWorkspaceCfgInvalid, "menu_config 结构不合法: "+reason)
}

// invalidRequest 构造通用参数错误（1001），用于 code/name 等字段格式问题。
func invalidRequest(reason string) *response.AppError {
	return response.NewError(response.CodeBadRequest, reason)
}

// mapNotFound 将仓储层未命中转换为 35001。
func mapNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrTemplateNotFound
	}
	return err
}

// mapActivateError 将激活事务错误映射为业务错误：
// 记录不存在 → 35001；唯一索引冲突（23505，兜底）→ 35005。
func mapActivateError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return ErrTemplateNotFound
	case database.IsUniqueViolation(err):
		return ErrActivateConflict
	default:
		return err
	}
}
