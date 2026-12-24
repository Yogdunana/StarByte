package service

import (
	"errors"

	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
)

// 业务错误与 pkg/response 错误码的对应关系（36000-36999 menu-prefs）：
//
//	36001 个人菜单偏好版本冲突（409）
//	36002 菜单不存在、已失效或不在当前模板中（404）
var (
	// ErrVersionConflict 乐观锁冲突（PRD MP-009）：客户端持有的
	// expected_version 与服务端当前版本不一致，拒绝覆盖。
	ErrVersionConflict = response.NewError(response.CodeMenuPrefsVersionConflict, "菜单偏好已被其他设备修改，请刷新后重试")
	// ErrUnauthenticated 缺少登录用户身份。
	ErrUnauthenticated = response.NewUnauthorizedError("用户未认证")
	// ErrInvalidUserID 用户 ID 非法。
	ErrInvalidUserID = response.NewError(response.CodeBadRequest, "无效的用户ID")
)

// menuNotFound 构造带菜单编码的 36002。
func menuNotFound(menuCode string) *response.AppError {
	return response.NewError(response.CodeMenuPrefsMenuNotFound, "菜单不存在或已失效: "+menuCode)
}

// mapRepoError 将仓储层错误映射为业务错误。
//
// 入参校验类错误（空数组、重复编码、负排序）本身即 400，
// 直接带原文返回，便于前端定位；版本冲突单独映射为 36001。
func mapRepoError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repo.ErrVersionConflict):
		return ErrVersionConflict
	case errors.Is(err, repo.ErrInvalidUserID):
		return ErrInvalidUserID
	case errors.Is(err, repo.ErrEmptyPreferences):
		return response.NewError(response.CodeBadRequest, "至少需要保留一条菜单偏好")
	case errors.Is(err, repo.ErrDuplicateMenuCode):
		return response.NewError(response.CodeBadRequest, "菜单编码重复")
	case errors.Is(err, repo.ErrInvalidMenuCode):
		return response.NewError(response.CodeBadRequest, "菜单编码不能为空")
	case errors.Is(err, repo.ErrInvalidSortOrder):
		return response.NewError(response.CodeBadRequest, "排序位置不能为负数")
	default:
		return err
	}
}
