package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/dto"
	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/audit"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	// maxAuditJSONLen 事务内审计快照的 JSON 截断长度（与 workspace-template 一致）。
	maxAuditJSONLen = 4096
	// auditModule 审计模块名。
	auditModule = "menu_prefs"
)

// AuditInfo 事务内业务审计所需的请求上下文信息。
//
// 由 handler 从 gin.Context 提取后传入，服务层不直接依赖 gin。
type AuditInfo struct {
	UserID    *uuid.UUID
	Username  string
	RequestID string
	IP        string
	UserAgent string
	Method    string
	Path      string
}

// MenuPreferenceService 个人菜单偏好业务逻辑（menu-prefs）。
//
// 边界（PRD §6.3）：只读写「当前登录用户自己」的偏好，
// 不创建菜单、不修改权限、不修改模板、不修改其他用户数据。
type MenuPreferenceService interface {
	// Get 返回该用户的版本号与偏好列表；无偏好时 preferences 为空数组。
	Get(ctx context.Context, userID uuid.UUID) (*dto.MenuPreferencesResponse, error)

	// Save 整体替换该用户的偏好，返回新版本号与业务审计是否已写入。
	Save(ctx context.Context, userID uuid.UUID, req *dto.UpdateMenuPreferencesRequest, info AuditInfo) (version int64, audited bool, err error)

	// Reset 恢复默认（删除该用户的偏好行），返回删除后的版本号。
	Reset(ctx context.Context, userID uuid.UUID, info AuditInfo) (version int64, audited bool, err error)
}

type menuPreferenceService struct {
	db    *gorm.DB
	repo  repo.UserMenuPreferenceRepository
	paths MenuPathSource
}

func NewMenuPreferenceService(db *gorm.DB, r repo.UserMenuPreferenceRepository) MenuPreferenceService {
	return &menuPreferenceService{db: db, repo: r, paths: &dbMenuPathSource{db: db}}
}

// MenuPathSource 提供「当前激活模板允许的菜单 path 集合」。
//
// 抽成接口是为了让服务层单测无需真实数据库即可覆盖校验分支；
// 生产实现直接读取 workspace_templates，不跨包依赖 workspace 模块。
type MenuPathSource interface {
	// ActiveMenuPaths 返回允许的 path 集合；nil 表示没有激活模板（不限制）。
	ActiveMenuPaths(ctx context.Context) (map[string]struct{}, error)
}

type dbMenuPathSource struct {
	db *gorm.DB
}

func (s *dbMenuPathSource) ActiveMenuPaths(ctx context.Context) (map[string]struct{}, error) {
	var raw []byte
	err := s.db.WithContext(ctx).
		Raw(`SELECT menu_config FROM workspace_templates WHERE is_active = true LIMIT 1`).
		Row().Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []struct {
		Path string `json:"path"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
	}
	allowed := make(map[string]struct{}, len(items))
	for _, item := range items {
		if item.Path != "" {
			allowed[item.Path] = struct{}{}
		}
	}
	return allowed, nil
}

func (s *menuPreferenceService) Get(ctx context.Context, userID uuid.UUID) (*dto.MenuPreferencesResponse, error) {
	if userID == uuid.Nil {
		return nil, ErrUnauthenticated
	}
	rows, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	version, err := s.repo.CurrentVersion(ctx, userID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	items := make([]dto.MenuPreferenceResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, dto.MenuPreferenceResponse{
			MenuCode:  row.MenuCode,
			Enabled:   row.Enabled,
			SortOrder: row.SortOrder,
		})
	}
	return &dto.MenuPreferencesResponse{Version: version, Preferences: items}, nil
}

func (s *menuPreferenceService) Save(ctx context.Context, userID uuid.UUID, req *dto.UpdateMenuPreferencesRequest,
	info AuditInfo) (int64, bool, error) {
	if userID == uuid.Nil {
		return 0, false, ErrUnauthenticated
	}
	if req == nil || len(req.Preferences) == 0 {
		return 0, false, response.NewError(response.CodeBadRequest, "至少需要保留一条菜单偏好")
	}

	// 菜单合法性：偏好里的 menu_code 必须存在于当前激活模板的菜单配置中，
	// 防止客户端伪造任意 path 写入（PRD §7.4 BIZZ_404_MENU_NOT_FOUND）。
	// 无激活模板时不做限制（此时最终菜单回退到静态菜单）。
	allowed, err := s.paths.ActiveMenuPaths(ctx)
	if err != nil {
		return 0, false, err
	}

	entries := make([]repo.PreferenceEntry, 0, len(req.Preferences))
	for _, item := range req.Preferences {
		if allowed != nil {
			if _, ok := allowed[item.MenuCode]; !ok {
				return 0, false, menuNotFound(item.MenuCode)
			}
		}
		entries = append(entries, repo.PreferenceEntry{
			MenuCode:  item.MenuCode,
			Enabled:   item.Enabled,
			SortOrder: item.SortOrder,
		})
	}

	var newVersion int64
	audited := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		version, err := s.repo.SaveTx(ctx, tx, userID, req.ExpectedVersion, entries)
		if err != nil {
			return mapRepoError(err)
		}
		newVersion = version

		entry := newAuditEntry(info, "SAVE", "user_menu_preference", userID.String())
		entry.AfterJSON = audit.CompactJSON(map[string]any{
			"version":     version,
			"preferences": entries,
		}, maxAuditJSONLen)
		if err := tx.WithContext(ctx).Create(entry).Error; err != nil {
			return err
		}
		audited = true
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return newVersion, audited, nil
}

func (s *menuPreferenceService) Reset(ctx context.Context, userID uuid.UUID, info AuditInfo) (int64, bool, error) {
	if userID == uuid.Nil {
		return 0, false, ErrUnauthenticated
	}
	var newVersion int64
	audited := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		deleted, version, err := s.repo.ResetTx(ctx, tx, userID)
		if err != nil {
			return mapRepoError(err)
		}
		newVersion = version

		entry := newAuditEntry(info, "RESET", "user_menu_preference", userID.String())
		entry.BeforeJSON = audit.CompactJSON(map[string]any{"deleted_rows": deleted}, maxAuditJSONLen)
		entry.AfterJSON = audit.CompactJSON(map[string]any{"version": version}, maxAuditJSONLen)
		if err := tx.WithContext(ctx).Create(entry).Error; err != nil {
			return err
		}
		audited = true
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return newVersion, audited, nil
}

// newAuditEntry 构造事务内业务审计记录（字段对齐中间件 AuditLogEntry）。
func newAuditEntry(info AuditInfo, action, entityType, entityID string) *middleware.AuditLogEntry {
	operation := action + " " + entityType
	if info.Method != "" && info.Path != "" {
		operation = info.Method + " " + info.Path
	}
	return &middleware.AuditLogEntry{
		ID:         uuid.New(),
		UserID:     info.UserID,
		Username:   info.Username,
		Operation:  operation,
		Method:     info.Method,
		Path:       info.Path,
		Module:     auditModule,
		Action:     action,
		IP:         info.IP,
		UserAgent:  info.UserAgent,
		RequestID:  info.RequestID,
		EntityType: entityType,
		EntityID:   entityID,
		CreatedAt:  time.Now(),
	}
}
