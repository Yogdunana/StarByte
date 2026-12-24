package model

import (
	"time"

	"github.com/google/uuid"
)

// UserMenuPreference 个人菜单偏好覆盖（user_menu_preferences，迁移 000081）。
//
// 约束（由迁移保证，本模块不做 AutoMigrate）：
//   - (user_id, menu_code) 唯一（ux_user_menu_preferences_user_menu），
//     一个用户对同一菜单只保留一条覆盖记录；
//   - menu_code 取值为 routes.tsx 中真实存在的顶层菜单 path（如 /task），
//     与 workspace_templates.menu_config.path 同一取值域；
//   - version 为用户级配置版本（同一用户的全部行共用同一值），
//     无记录时视为 0，用于乐观锁；
//   - 行随用户删除级联清理（ON DELETE CASCADE）。
type UserMenuPreference struct {
	ID       uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	UserID   uuid.UUID `gorm:"type:uuid;not null" json:"user_id"`
	MenuCode string    `gorm:"type:varchar(100);not null" json:"menu_code"`
	// 注意：Enabled 不能带 gorm default 标签——GORM 会把 false 当作零值
	// 替换为数据库默认值 true，导致「个人隐藏菜单」永远写不进去。
	Enabled   bool      `gorm:"not null" json:"enabled"`
	SortOrder int       `gorm:"not null" json:"sort_order"`
	Version   int64     `gorm:"not null" json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (UserMenuPreference) TableName() string { return "user_menu_preferences" }
