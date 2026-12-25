package service

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/workspace/dto"
	"github.com/Yogdunana/StarByte/backend/internal/workspace/model"
	"github.com/Yogdunana/StarByte/backend/internal/workspace/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/audit"
	"github.com/Yogdunana/StarByte/backend/pkg/database"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	// maxMenuConfigItems menu_config 数组上限（PRD §6）。
	maxMenuConfigItems = 200
	// maxAuditJSONLen 事务内审计快照的 JSON 截断长度，与中间件请求体上限一致。
	maxAuditJSONLen = 4096
)

// codePattern 模板编码：字母或数字开头，允许字母、数字、下划线、连字符。
var codePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,49}$`)

// groupKeyPattern 分组稳定 key：小写字母开头，允许小写字母、数字、下划线。
var groupKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// AuditInfo 事务内业务审计所需的请求上下文信息。
//
// 由 handler 从 gin.Context 提取后传入（阶段 3 接入），
// 服务层不直接依赖 gin，便于单元测试。
type AuditInfo struct {
	UserID    *uuid.UUID
	Username  string
	RequestID string
	IP        string
	UserAgent string
	Method    string
	Path      string
}

// WorkspaceTemplateService 工作空间模板业务逻辑。
type WorkspaceTemplateService interface {
	List(ctx context.Context, page, pageSize int) ([]dto.TemplateResponse, int64, error)
	Get(ctx context.Context, id uuid.UUID) (*dto.TemplateResponse, error)
	Create(ctx context.Context, req *dto.CreateTemplateRequest, createdBy *uuid.UUID) (*dto.TemplateResponse, error)
	Update(ctx context.Context, id uuid.UUID, req *dto.UpdateTemplateRequest) (*dto.TemplateResponse, error)

	// Delete 删除模板。返回的 audited 为 true 表示业务审计已在成功提交的
	// 事务内写入，handler 应据此调用 middleware.MarkBusinessAudited(c)，
	// 抑制通用审计中间件重复记录。
	Delete(ctx context.Context, id uuid.UUID, info AuditInfo) (audited bool, err error)

	// Activate 激活模板，语义同 Delete 的 audited 返回值。
	// 目标已是激活模板时为零更新、零业务审计，返回 (false, nil)。
	Activate(ctx context.Context, id uuid.UUID, info AuditInfo) (audited bool, err error)

	GetActive(ctx context.Context) (*dto.ActiveTemplateResponse, error)
}

type workspaceTemplateService struct {
	db   *gorm.DB
	repo repo.WorkspaceTemplateRepository
}

func NewWorkspaceTemplateService(db *gorm.DB, r repo.WorkspaceTemplateRepository) WorkspaceTemplateService {
	return &workspaceTemplateService{db: db, repo: r}
}

func (s *workspaceTemplateService) List(ctx context.Context, page, pageSize int) ([]dto.TemplateResponse, int64, error) {
	rows, total, err := s.repo.List(ctx, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]dto.TemplateResponse, 0, len(rows))
	for i := range rows {
		out = append(out, toTemplateResponse(&rows[i]))
	}
	return out, total, nil
}

func (s *workspaceTemplateService) Get(ctx context.Context, id uuid.UUID) (*dto.TemplateResponse, error) {
	rec, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, mapNotFound(err)
	}
	out := toTemplateResponse(rec)
	return &out, nil
}

func (s *workspaceTemplateService) Create(ctx context.Context, req *dto.CreateTemplateRequest, createdBy *uuid.UUID) (*dto.TemplateResponse, error) {
	if req == nil {
		return nil, invalidRequest("请求体不能为空")
	}

	code := strings.TrimSpace(req.Code)
	if !codePattern.MatchString(code) {
		return nil, invalidRequest("模板编码格式不合法：字母或数字开头，仅允许字母、数字、下划线、连字符，最长 50")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, invalidRequest("模板名称不能为空")
	}
	if len([]rune(name)) > 100 {
		return nil, invalidRequest("模板名称最长 100 个字符")
	}
	description := strings.TrimSpace(req.Description)
	if len([]rune(description)) > 255 {
		return nil, invalidRequest("模板描述最长 255 个字符")
	}
	payload, err := marshalMenuConfig(req.MenuConfig)
	if err != nil {
		return nil, err
	}

	if _, err := s.repo.GetByCode(ctx, code); err == nil {
		return nil, ErrTemplateCodeExists
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	rec := &model.WorkspaceTemplate{
		ID:          uuid.New(),
		Code:        code,
		Name:        name,
		Description: description,
		IsSystem:    false,
		IsActive:    false,
		MenuConfig:  payload,
		CreatedBy:   createdBy,
	}
	if err := s.repo.Create(ctx, rec); err != nil {
		if database.IsUniqueViolation(err) {
			return nil, ErrTemplateCodeExists
		}
		return nil, err
	}
	out := toTemplateResponse(rec)
	return &out, nil
}

func (s *workspaceTemplateService) Update(ctx context.Context, id uuid.UUID, req *dto.UpdateTemplateRequest) (*dto.TemplateResponse, error) {
	if req == nil {
		return nil, invalidRequest("请求体不能为空")
	}
	rec, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, mapNotFound(err)
	}

	// code 不可修改（请求 DTO 不含该字段），系统预置模板同样允许修改
	// name / description / menu_config（PRD §5.2）。
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, invalidRequest("模板名称不能为空")
		}
		if len([]rune(name)) > 100 {
			return nil, invalidRequest("模板名称最长 100 个字符")
		}
		rec.Name = name
	}
	if req.Description != nil {
		description := strings.TrimSpace(*req.Description)
		if len([]rune(description)) > 255 {
			return nil, invalidRequest("模板描述最长 255 个字符")
		}
		rec.Description = description
	}
	if req.MenuConfig != nil {
		payload, err := marshalMenuConfig(*req.MenuConfig)
		if err != nil {
			return nil, err
		}
		rec.MenuConfig = payload
	}

	if err := s.repo.Update(ctx, rec); err != nil {
		return nil, mapNotFound(err)
	}
	out := toTemplateResponse(rec)
	return &out, nil
}

func (s *workspaceTemplateService) Delete(ctx context.Context, id uuid.UUID, info AuditInfo) (bool, error) {
	audited := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rec, err := s.repo.DeleteTx(ctx, tx, id)
		if err != nil {
			switch {
			case errors.Is(err, repo.ErrSystemTemplateProtected),
				errors.Is(err, repo.ErrActiveTemplateProtected):
				return ErrTemplateProtected
			case errors.Is(err, gorm.ErrRecordNotFound):
				return ErrTemplateNotFound
			default:
				return err
			}
		}

		entry := newAuditEntry(info, "DELETE", "workspace_template", rec.ID.String())
		entry.BeforeJSON = audit.CompactJSON(rec, maxAuditJSONLen)
		entry.ComplianceFlags = "delete"
		if err := tx.WithContext(ctx).Create(entry).Error; err != nil {
			return err
		}
		audited = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return audited, nil
}

func (s *workspaceTemplateService) Activate(ctx context.Context, id uuid.UUID, info AuditInfo) (bool, error) {
	audited := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		target, previous, changed, err := s.repo.ActivateTx(ctx, tx, id)
		if err != nil {
			return mapActivateError(err)
		}
		// 幂等：目标已是激活模板，零 UPDATE、零业务审计。
		if !changed {
			return nil
		}

		after := *target
		after.IsActive = true
		before := map[string]any{
			"target":          target,
			"previous_active": previous,
		}
		afterSnapshot := map[string]any{"target": &after}

		entry := newAuditEntry(info, "ACTIVATE", "workspace_template", target.ID.String())
		entry.BeforeJSON = audit.CompactJSON(before, maxAuditJSONLen)
		entry.AfterJSON = audit.CompactJSON(afterSnapshot, maxAuditJSONLen)
		entry.DiffJSON = audit.DiffJSON(entry.BeforeJSON, entry.AfterJSON)
		if err := tx.WithContext(ctx).Create(entry).Error; err != nil {
			return err
		}
		audited = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return audited, nil
}

func (s *workspaceTemplateService) GetActive(ctx context.Context) (*dto.ActiveTemplateResponse, error) {
	rec, err := s.repo.GetActive(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 无激活模板：返回 nil，handler 输出 data=null，前端回退静态菜单。
			return nil, nil
		}
		return nil, err
	}
	return &dto.ActiveTemplateResponse{
		ID:         rec.ID.String(),
		Code:       rec.Code,
		Name:       rec.Name,
		MenuConfig: rec.MenuConfig,
	}, nil
}

// marshalMenuConfig 校验并序列化 menu_config。
//
// 校验规则（PRD §6 + v8 §5.3）：
//   - 数组长度 ≤ 200；
//   - path 非空、以 "/" 开头、不含空白、≤ 255 字符；
//   - path 不允许重复（重复视为结构非法，前端不会收到需要二次去重的数据）；
//   - group_key 可为空，非空时需匹配稳定 key 格式（≤ 32）；
//   - visible 三态由 *bool 表达，nil 表示模板默认显示。
func marshalMenuConfig(items []dto.MenuConfigItem) (json.RawMessage, error) {
	if len(items) > maxMenuConfigItems {
		return nil, invalidConfig("最多 200 项")
	}
	normalized := make([]dto.MenuConfigItem, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		path := strings.TrimSpace(item.Path)
		if path == "" {
			return nil, invalidConfig("path 不能为空")
		}
		if !strings.HasPrefix(path, "/") {
			return nil, invalidConfig("path 必须以 / 开头: " + path)
		}
		if len(path) > 255 {
			return nil, invalidConfig("path 最长 255 个字符: " + path)
		}
		if strings.ContainsAny(path, " \t\r\n") {
			return nil, invalidConfig("path 不能包含空白字符: " + path)
		}
		if _, dup := seen[path]; dup {
			return nil, invalidConfig("path 重复: " + path)
		}
		seen[path] = struct{}{}

		groupKey := strings.TrimSpace(item.GroupKey)
		if groupKey != "" && !groupKeyPattern.MatchString(groupKey) {
			return nil, invalidConfig("group_key 格式不合法: " + groupKey)
		}

		normalized = append(normalized, dto.MenuConfigItem{
			Path:     path,
			Visible:  item.Visible,
			GroupKey: groupKey,
		})
	}

	payload, err := json.Marshal(normalized)
	if err != nil {
		return nil, invalidConfig("无法序列化")
	}
	return payload, nil
}

func toTemplateResponse(rec *model.WorkspaceTemplate) dto.TemplateResponse {
	out := dto.TemplateResponse{
		ID:          rec.ID.String(),
		Code:        rec.Code,
		Name:        rec.Name,
		Description: rec.Description,
		IsSystem:    rec.IsSystem,
		IsActive:    rec.IsActive,
		MenuConfig:  rec.MenuConfig,
		CreatedAt:   rec.CreatedAt,
		UpdatedAt:   rec.UpdatedAt,
	}
	if rec.CreatedBy != nil {
		id := rec.CreatedBy.String()
		out.CreatedBy = &id
	}
	return out
}

// newAuditEntry 构造事务内业务审计记录，字段尽量沿用中间件的 AuditLogEntry。
//
// ResponseStatus / DurationMs 留空：审计写入发生在响应产生之前，
// 无法获得最终 HTTP 状态与耗时（workspace-template 阶段 1 已确认的局限）。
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
		Module:     "workspace",
		Action:     action,
		IP:         info.IP,
		UserAgent:  info.UserAgent,
		RequestID:  info.RequestID,
		EntityType: entityType,
		EntityID:   entityID,
		CreatedAt:  time.Now(),
	}
}
