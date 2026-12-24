package repo

import (
	"context"
	"errors"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/workspace/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WorkspaceTemplateLockKey 是 workspace-template 激活/删除共用的事务级
// advisory lock 键（pg_advisory_xact_lock）。
//
// 约定：
//   - 全部激活、删除请求竞争同一把锁，保证串行化；
//   - 该键由 workspace-template 模块统一保留，禁止其他业务模块复用；
//   - 锁在事务 COMMIT/ROLLBACK 时自动释放，无需手动解锁。
const WorkspaceTemplateLockKey int64 = 7000000000000000001

// 事务内保护性错误：DeleteTx 在持有行锁的事务内返回，
// 由服务层映射为 response.CodeWorkspaceTplProtected（35002）。
var (
	ErrSystemTemplateProtected = errors.New("workspace template: system preset cannot be deleted")
	ErrActiveTemplateProtected = errors.New("workspace template: active template cannot be deleted")
)

// WorkspaceTemplateRepository 工作空间模板数据访问。
//
// 说明：
//   - 普通查询未命中一律返回 gorm.ErrRecordNotFound，由服务层映射为
//     response.CodeWorkspaceTplNotFound（35001）；
//   - ActivateTx / DeleteTx 必须传入调用方事务 tx，内部不使用全局 DB；
//     两者均在事务内获取 advisory lock 并对目标行加 FOR UPDATE；
//   - **模板删除必须经过 DeleteTx**，它承载 is_system / is_active 保护与
//     业务审计的事务语义。本接口不提供无保护的单行删除方法，避免绕过。
type WorkspaceTemplateRepository interface {
	Create(ctx context.Context, rec *model.WorkspaceTemplate) error
	GetByID(ctx context.Context, id uuid.UUID) (*model.WorkspaceTemplate, error)
	GetByCode(ctx context.Context, code string) (*model.WorkspaceTemplate, error)
	GetActive(ctx context.Context) (*model.WorkspaceTemplate, error)
	List(ctx context.Context, page, pageSize int) ([]model.WorkspaceTemplate, int64, error)

	// Update 只更新 name / description / menu_config / updated_at，
	// 不会写回 code / is_system / is_active / created_by / created_at。
	Update(ctx context.Context, rec *model.WorkspaceTemplate) error

	// ActivateTx 在事务 tx 内完成「独占激活」：
	//   1. pg_advisory_xact_lock(WorkspaceTemplateLockKey)；
	//   2. 目标行 FOR UPDATE 查询，不存在返回 gorm.ErrRecordNotFound；
	//   3. 目标已激活：不做任何 UPDATE，返回 changed=false；
	//   4. 查询当前激活行（可能不存在）并取消其激活；
	//   5. 激活目标行。
	//
	// 返回值 target / previous 均为「更新前快照」，供服务层构造 before/after
	// 审计；调用方不得依赖其 IsActive 反映更新后的状态。
	ActivateTx(ctx context.Context, tx *gorm.DB, id uuid.UUID) (
		target, previous *model.WorkspaceTemplate, changed bool, err error)

	// DeleteTx 在事务 tx 内完成受保护的删除：
	//   1. pg_advisory_xact_lock(WorkspaceTemplateLockKey)；
	//   2. 目标行 FOR UPDATE 查询，不存在返回 gorm.ErrRecordNotFound；
	//   3. is_system 返回 ErrSystemTemplateProtected；
	//   4. is_active 返回 ErrActiveTemplateProtected；
	//   5. 删除目标行并返回删除前快照。
	DeleteTx(ctx context.Context, tx *gorm.DB, id uuid.UUID) (*model.WorkspaceTemplate, error)
}

type workspaceTemplateRepository struct {
	db *gorm.DB
}

func NewWorkspaceTemplateRepository(db *gorm.DB) WorkspaceTemplateRepository {
	return &workspaceTemplateRepository{db: db}
}

func (r *workspaceTemplateRepository) Create(ctx context.Context, rec *model.WorkspaceTemplate) error {
	return r.db.WithContext(ctx).Create(rec).Error
}

func (r *workspaceTemplateRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.WorkspaceTemplate, error) {
	var rec model.WorkspaceTemplate
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *workspaceTemplateRepository) GetByCode(ctx context.Context, code string) (*model.WorkspaceTemplate, error) {
	var rec model.WorkspaceTemplate
	if err := r.db.WithContext(ctx).Where("code = ?", code).First(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

// GetActive 返回当前激活模板；无激活模板时返回 gorm.ErrRecordNotFound，
// 由服务层转换为 data=null（前端回退静态默认菜单）。
func (r *workspaceTemplateRepository) GetActive(ctx context.Context) (*model.WorkspaceTemplate, error) {
	var rec model.WorkspaceTemplate
	if err := r.db.WithContext(ctx).Where("is_active = ?", true).First(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

// List 管理列表：系统模板优先，其余按创建时间倒序。
func (r *workspaceTemplateRepository) List(ctx context.Context, page, pageSize int) ([]model.WorkspaceTemplate, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	q := r.db.WithContext(ctx).Model(&model.WorkspaceTemplate{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.WorkspaceTemplate
	err := q.Order("is_system DESC, created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error
	return list, total, err
}

// Update 仅更新 name / description / menu_config / updated_at。
//
// 采用列级更新（Select + Updates）而不是 Save 全字段写回：Save 会把调用方
// 读到的旧 is_active / is_system / code 一并写回，与激活事务并发时可能把
// 刚激活的模板改回未激活（阶段 2.1 审查问题 A2）。
// 记录不存在时返回 gorm.ErrRecordNotFound。
func (r *workspaceTemplateRepository) Update(ctx context.Context, rec *model.WorkspaceTemplate) error {
	res := r.db.WithContext(ctx).
		Model(rec).
		Select("name", "description", "menu_config", "updated_at").
		Updates(rec)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// lockTx 获取事务级 advisory lock，全部激活/删除请求串行化。
func (r *workspaceTemplateRepository) lockTx(ctx context.Context, tx *gorm.DB) error {
	return tx.WithContext(ctx).Exec(`SELECT pg_advisory_xact_lock(?)`, WorkspaceTemplateLockKey).Error
}

// getByIDForUpdateTx 在事务内对目标行加 FOR UPDATE 行锁。
func (r *workspaceTemplateRepository) getByIDForUpdateTx(ctx context.Context, tx *gorm.DB, id uuid.UUID) (*model.WorkspaceTemplate, error) {
	var rec model.WorkspaceTemplate
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&rec).Error
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// getActiveForUpdateTx 在事务内查询并锁定当前激活行；
// 没有激活模板时返回 gorm.ErrRecordNotFound。
func (r *workspaceTemplateRepository) getActiveForUpdateTx(ctx context.Context, tx *gorm.DB) (*model.WorkspaceTemplate, error) {
	var rec model.WorkspaceTemplate
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("is_active = ?", true).
		First(&rec).Error
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *workspaceTemplateRepository) ActivateTx(ctx context.Context, tx *gorm.DB, id uuid.UUID) (
	*model.WorkspaceTemplate, *model.WorkspaceTemplate, bool, error) {
	if tx == nil {
		return nil, nil, false, gorm.ErrInvalidDB
	}
	if err := r.lockTx(ctx, tx); err != nil {
		return nil, nil, false, err
	}

	target, err := r.getByIDForUpdateTx(ctx, tx, id)
	if err != nil {
		return nil, nil, false, err
	}
	// 幂等：目标已是激活模板，不做任何 UPDATE（服务层据此跳过业务审计）。
	if target.IsActive {
		return target, nil, false, nil
	}

	previous, err := r.getActiveForUpdateTx(ctx, tx)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, false, err
	}

	if previous != nil {
		if err := tx.WithContext(ctx).
			Model(&model.WorkspaceTemplate{}).
			Where("id = ?", previous.ID).
			Update("is_active", false).Error; err != nil {
			return nil, nil, false, err
		}
	}

	if err := tx.WithContext(ctx).
		Model(&model.WorkspaceTemplate{}).
		Where("id = ?", target.ID).
		Updates(map[string]any{"is_active": true, "updated_at": time.Now()}).Error; err != nil {
		return nil, nil, false, err
	}

	// 返回更新前快照：target.IsActive 仍为 false、previous.IsActive 仍为 true。
	return target, previous, true, nil
}

func (r *workspaceTemplateRepository) DeleteTx(ctx context.Context, tx *gorm.DB, id uuid.UUID) (*model.WorkspaceTemplate, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}
	if err := r.lockTx(ctx, tx); err != nil {
		return nil, err
	}

	rec, err := r.getByIDForUpdateTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if rec.IsSystem {
		return nil, ErrSystemTemplateProtected
	}
	if rec.IsActive {
		return nil, ErrActiveTemplateProtected
	}

	if err := tx.WithContext(ctx).
		Where("id = ?", id).
		Delete(&model.WorkspaceTemplate{}).Error; err != nil {
		return nil, err
	}
	return rec, nil
}
