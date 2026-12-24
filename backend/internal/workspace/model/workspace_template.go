package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// WorkspaceTemplate 工作空间菜单模板（workspace_templates，迁移 000080）。
//
// 约束（由迁移保证，本模块不做 AutoMigrate）：
//   - code 全局唯一（ux_workspace_templates_code），创建后作为稳定标识；
//   - ux_workspace_templates_one_active 部分唯一索引保证全系统
//     同一时刻最多一个 is_active=true 的模板；
//   - menu_config 为 JSONB 数组，元素 {path, visible, group_key}，
//     数组顺序即展示顺序。
type WorkspaceTemplate struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	Code        string          `gorm:"type:varchar(50);not null" json:"code"`
	Name        string          `gorm:"type:varchar(100);not null" json:"name"`
	Description string          `gorm:"type:varchar(255)" json:"description"`
	IsSystem    bool            `gorm:"not null;default:false" json:"is_system"`
	IsActive    bool            `gorm:"not null;default:false" json:"is_active"`
	MenuConfig  json.RawMessage `gorm:"type:jsonb;not null;default:'[]'" json:"menu_config"`
	CreatedBy   *uuid.UUID      `gorm:"type:uuid" json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func (WorkspaceTemplate) TableName() string { return "workspace_templates" }
