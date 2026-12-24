package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// 数据层保护性错误，由服务层映射为统一业务错误码
// （版本冲突、参数校验失败）。
var (
	// ErrVersionConflict 乐观锁冲突：提交的 expected_version 与服务端不一致。
	ErrVersionConflict = errors.New("menu preferences: version conflict")
	// ErrEmptyPreferences 保存请求至少需要一条偏好；清空偏好应走 ResetTx。
	ErrEmptyPreferences = errors.New("menu preferences: at least one preference is required")
	// ErrInvalidMenuCode 菜单编码为空或仅含空白。
	ErrInvalidMenuCode = errors.New("menu preferences: menu_code must not be empty")
	// ErrDuplicateMenuCode 同一请求内出现重复菜单编码。
	ErrDuplicateMenuCode = errors.New("menu preferences: duplicate menu_code")
	// ErrInvalidSortOrder 排序位置为负数（与 CHECK 约束 ck_user_menu_preferences_sort_order 一致）。
	ErrInvalidSortOrder = errors.New("menu preferences: sort_order must not be negative")
	// ErrInvalidUserID 缺少用户身份。
	ErrInvalidUserID = errors.New("menu preferences: user id is required")
)

// preferenceLockNamespace 用户级 advisory lock 的命名空间前缀。
//
// 与 workspace-template 的全局锁（7000000000000000001）互不相干：
// 个人偏好按用户粒度加锁即可满足「同一用户并发保存串行化」，
// 避免把不同用户的操作互相阻塞。
const preferenceLockNamespace = "user_menu_preferences:"

// PreferenceEntry 待保存的单条个人菜单偏好。
//
// 不含 user_id / version / 时间戳——这些元数据由 SaveTx 统一生成，
// 防止调用方伪造归属或绕过版本递增。
type PreferenceEntry struct {
	MenuCode  string
	Enabled   bool
	SortOrder int
}

// UserMenuPreferenceRepository 个人菜单偏好数据访问
// （user_menu_preferences，迁移 000081）。
//
// 说明：
//   - 本表只保存「个人覆盖」，读取不到记录属于正常状态（等价于全部使用
//     模板默认值），因此 ListByUser 返回空切片而不是 gorm.ErrRecordNotFound；
//   - SaveTx / ResetTx 必须传入调用方事务 tx，内部不使用全局 DB，
//     便于服务层把偏好写入与审计写入放在同一事务内。
type UserMenuPreferenceRepository interface {
	// ListByUser 返回该用户的全部偏好，按 sort_order 升序、menu_code 升序；
	// 无记录时返回空切片与 nil 错误。
	ListByUser(ctx context.Context, userID uuid.UUID) ([]model.UserMenuPreference, error)

	// CurrentVersion 返回该用户的当前配置版本；无记录时为 0。
	//
	// 版本存放在独立的 user_menu_preference_versions 表（迁移 000082），
	// 因此「恢复默认删除偏好行」不会让版本回退，旧客户端无法用旧版本号覆盖。
	CurrentVersion(ctx context.Context, userID uuid.UUID) (int64, error)

	// SaveTx 在事务 tx 内以「整体替换」语义保存偏好：
	//   1. 校验入参（非空、无重复、编码非空白）；
	//   2. 获取用户级 pg_advisory_xact_lock，串行化同一用户的并发保存；
	//   3. 读取当前版本，与 expectedVersion 不一致则返回 ErrVersionConflict；
	//   4. 删除该用户旧偏好行，写入新行，版本统一为 current+1；
	//   5. 返回新版本号。
	//
	// 调用方负责提交/回滚事务；失败时不得提交。
	SaveTx(ctx context.Context, tx *gorm.DB, userID uuid.UUID,
		expectedVersion int64, entries []PreferenceEntry) (int64, error)

	// ResetTx 在事务 tx 内删除该用户的全部偏好（PRD MP-005 恢复默认），
	// 返回被删除行数与删除后的用户级版本。
	//
	// 只要确实删除了偏好行，版本就 +1 并写入版本表（单调递增，不回退到 0），
	// 使持有旧版本号的客户端在下次保存时收到版本冲突而不是静默覆盖。
	// 无偏好行时为空操作（幂等），版本保持不变。
	ResetTx(ctx context.Context, tx *gorm.DB, userID uuid.UUID) (deleted int64, version int64, err error)
}

type userMenuPreferenceRepository struct {
	db *gorm.DB
}

func NewUserMenuPreferenceRepository(db *gorm.DB) UserMenuPreferenceRepository {
	return &userMenuPreferenceRepository{db: db}
}

func (r *userMenuPreferenceRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]model.UserMenuPreference, error) {
	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}
	rows := make([]model.UserMenuPreference, 0)
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("sort_order ASC, menu_code ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *userMenuPreferenceRepository) CurrentVersion(ctx context.Context, userID uuid.UUID) (int64, error) {
	if userID == uuid.Nil {
		return 0, ErrInvalidUserID
	}
	return currentVersionTx(ctx, r.db, userID)
}

// validateEntries 校验待保存的偏好入参（纯函数，便于无数据库单测）。
func validateEntries(entries []PreferenceEntry) error {
	if len(entries) == 0 {
		return ErrEmptyPreferences
	}
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		code := strings.TrimSpace(entry.MenuCode)
		if code == "" {
			return ErrInvalidMenuCode
		}
		if _, dup := seen[code]; dup {
			return ErrDuplicateMenuCode
		}
		seen[code] = struct{}{}
		if entry.SortOrder < 0 {
			return ErrInvalidSortOrder
		}
	}
	return nil
}

// lockUserTx 获取用户级事务 advisory lock；
// 锁在事务 COMMIT/ROLLBACK 时自动释放，无需手动解锁。
func lockUserTx(ctx context.Context, tx *gorm.DB, userID uuid.UUID) error {
	return tx.WithContext(ctx).
		Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`,
			preferenceLockNamespace+userID.String()).Error
}

// currentVersionTx 读取用户当前配置版本；无记录时返回 0。
//
// 版本独立存放在 user_menu_preference_versions（000082），
// 与偏好行解耦，删除偏好行不会让版本回退。
func currentVersionTx(ctx context.Context, tx *gorm.DB, userID uuid.UUID) (int64, error) {
	var version int64
	err := tx.WithContext(ctx).
		Raw(`SELECT COALESCE((SELECT version FROM user_menu_preference_versions WHERE user_id = ?), 0)`,
			userID).
		Scan(&version).Error
	if err != nil {
		return 0, err
	}
	return version, nil
}

// bumpVersionTx 将用户级版本原子写入为 next 并返回 next。
//
// 使用 UPSERT 保证并发下也只有一个版本行；调用方必须已持有用户级
// advisory lock（lockUserTx），因此这里的并发写入已被串行化。
func bumpVersionTx(ctx context.Context, tx *gorm.DB, userID uuid.UUID, next int64) error {
	return tx.WithContext(ctx).Exec(`
		INSERT INTO user_menu_preference_versions (user_id, version, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id) DO UPDATE
		SET version = EXCLUDED.version, updated_at = CURRENT_TIMESTAMP`,
		userID, next).Error
}

func (r *userMenuPreferenceRepository) SaveTx(ctx context.Context, tx *gorm.DB, userID uuid.UUID,
	expectedVersion int64, entries []PreferenceEntry) (int64, error) {
	if tx == nil {
		return 0, gorm.ErrInvalidDB
	}
	if userID == uuid.Nil {
		return 0, ErrInvalidUserID
	}
	if err := validateEntries(entries); err != nil {
		return 0, err
	}

	// 先加锁再读版本，避免「两个请求同时读到旧版本、双双写入」。
	if err := lockUserTx(ctx, tx, userID); err != nil {
		return 0, err
	}
	current, err := currentVersionTx(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	if current != expectedVersion {
		return 0, ErrVersionConflict
	}

	// 整体替换：删除旧覆盖行，再写入新行（幂等，且不残留已移除的菜单）。
	if err := tx.WithContext(ctx).
		Where("user_id = ?", userID).
		Delete(&model.UserMenuPreference{}).Error; err != nil {
		return 0, err
	}

	next := current + 1
	now := time.Now()
	rows := make([]model.UserMenuPreference, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, model.UserMenuPreference{
			ID:        uuid.New(),
			UserID:    userID,
			MenuCode:  strings.TrimSpace(entry.MenuCode),
			Enabled:   entry.Enabled,
			SortOrder: entry.SortOrder,
			Version:   next,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	if err := tx.WithContext(ctx).Create(&rows).Error; err != nil {
		return 0, err
	}
	// 版本表同步递增：必须在同一事务内，失败则整体回滚，避免
	// 「偏好行已写、版本未变」导致后续乐观锁判断失效。
	if err := bumpVersionTx(ctx, tx, userID, next); err != nil {
		return 0, err
	}
	return next, nil
}

func (r *userMenuPreferenceRepository) ResetTx(ctx context.Context, tx *gorm.DB, userID uuid.UUID) (int64, int64, error) {
	if tx == nil {
		return 0, 0, gorm.ErrInvalidDB
	}
	if userID == uuid.Nil {
		return 0, 0, ErrInvalidUserID
	}
	if err := lockUserTx(ctx, tx, userID); err != nil {
		return 0, 0, err
	}
	current, err := currentVersionTx(ctx, tx, userID)
	if err != nil {
		return 0, 0, err
	}
	res := tx.WithContext(ctx).
		Where("user_id = ?", userID).
		Delete(&model.UserMenuPreference{})
	if res.Error != nil {
		return 0, 0, res.Error
	}
	// 无偏好行时不推进版本，保持幂等。
	if res.RowsAffected > 0 {
		next := current + 1
		if err := bumpVersionTx(ctx, tx, userID, next); err != nil {
			return 0, 0, err
		}
		return res.RowsAffected, next, nil
	}
	return 0, current, nil
}
