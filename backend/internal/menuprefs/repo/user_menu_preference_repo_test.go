package repo

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/model"
	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// testUserPrefix 本文件创建的用户 username 统一前缀，
// 清理时只删除本前缀的用户，不触碰其他测试与种子数据。
const testUserPrefix = "utmp_"

// openMenuPrefsDB 连接测试库并创建一名本测试专属用户。
//
// 偏好表通过 user_id 外键引用 users(id)，并带 ON DELETE CASCADE，
// 因此清理只需删除用户即可连带清空偏好行。
// 表缺失（本地未执行 migrate up）时跳过，与现有 workspace repo 测试一致。
func openMenuPrefsDB(t *testing.T) (*gorm.DB, uuid.UUID) {
	t.Helper()
	db := testutil.OpenPostgres(t)

	var tables int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM information_schema.tables
		WHERE table_name IN ('user_menu_preferences', 'user_menu_preference_versions', 'users')`).Scan(&tables).Error)
	if tables < 3 {
		t.Skip("user_menu_preferences / user_menu_preference_versions / users 表不齐全（本地未执行 migrate 81/82），跳过 DB 测试")
	}

	userID := uuid.New()
	username := testUserPrefix + uuid.NewString()[:8]
	require.NoError(t, db.Exec(
		`INSERT INTO users (id, username, password_hash) VALUES (?, ?, ?)`,
		userID, username, "utmp-placeholder-not-a-real-hash").Error)

	t.Cleanup(func() {
		require.NoError(t, db.Exec(`DELETE FROM users WHERE id = ?`, userID).Error,
			"测试用户清理失败，可能残留数据")
	})
	return db, userID
}

func savePrefs(t *testing.T, db *gorm.DB, r UserMenuPreferenceRepository,
	userID uuid.UUID, expectedVersion int64, entries []PreferenceEntry) (int64, error) {
	t.Helper()
	var version int64
	err := db.Transaction(func(tx *gorm.DB) error {
		v, err := r.SaveTx(context.Background(), tx, userID, expectedVersion, entries)
		version = v
		return err
	})
	return version, err
}

// ---------------------------------------------------------------
// 纯函数与参数校验（无数据库）
// ---------------------------------------------------------------

func TestValidateEntries(t *testing.T) {
	cases := []struct {
		name    string
		entries []PreferenceEntry
		want    error
	}{
		{"合法输入", []PreferenceEntry{{MenuCode: "/task", SortOrder: 0}, {MenuCode: "/files", SortOrder: 1}}, nil},
		{"空列表", nil, ErrEmptyPreferences},
		{"编码为空白", []PreferenceEntry{{MenuCode: "   "}}, ErrInvalidMenuCode},
		{"重复编码", []PreferenceEntry{{MenuCode: "/task"}, {MenuCode: "/task"}}, ErrDuplicateMenuCode},
		{"去空白后重复", []PreferenceEntry{{MenuCode: "/task"}, {MenuCode: " /task "}}, ErrDuplicateMenuCode},
		{"排序为负", []PreferenceEntry{{MenuCode: "/task", SortOrder: -1}}, ErrInvalidSortOrder},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateEntries(tc.entries)
			if tc.want == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

// SaveTx 在事务/身份缺失时必须直接拒绝，不做任何写操作。
func TestSaveTxRejectsMissingTxAndUser(t *testing.T) {
	r := NewUserMenuPreferenceRepository(nil)
	ctx := context.Background()
	entries := []PreferenceEntry{{MenuCode: "/task"}}

	_, err := r.SaveTx(ctx, nil, uuid.New(), 0, entries)
	assert.ErrorIs(t, err, gorm.ErrInvalidDB)

	_, _, err = r.ResetTx(ctx, nil, uuid.New())
	assert.ErrorIs(t, err, gorm.ErrInvalidDB)

	// userID 为空：即使 tx 非 nil 也必须拒绝。这里只验证校验顺序，
	// 不触发任何 SQL（校验发生在加锁之前）。
	_, err = r.SaveTx(ctx, &gorm.DB{}, uuid.Nil, 0, entries)
	assert.ErrorIs(t, err, ErrInvalidUserID)

	_, _, err = r.ResetTx(ctx, &gorm.DB{}, uuid.Nil)
	assert.ErrorIs(t, err, ErrInvalidUserID)
}

// ---------------------------------------------------------------
// 数据库集成测试（未执行迁移时自动 skip）
// ---------------------------------------------------------------

func TestUserMenuPreferenceRepoSaveAndList(t *testing.T) {
	db, userID := openMenuPrefsDB(t)
	r := NewUserMenuPreferenceRepository(db)
	ctx := context.Background()

	// 初始状态：无记录、版本 0、列表为空切片（不是 nil 也不是 ErrRecordNotFound）
	version, err := r.CurrentVersion(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), version)

	rows, err := r.ListByUser(ctx, userID)
	require.NoError(t, err)
	assert.Empty(t, rows)
	assert.NotNil(t, rows, "无记录时应返回空切片")

	// 首次保存：expected_version=0 → 版本 1
	newVersion, err := savePrefs(t, db, r, userID, 0, []PreferenceEntry{
		{MenuCode: "/files", Enabled: false, SortOrder: 2},
		{MenuCode: "/task", Enabled: true, SortOrder: 1},
		{MenuCode: "/dashboard", Enabled: true, SortOrder: 0},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), newVersion)

	rows, err = r.ListByUser(ctx, userID)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	// 按 sort_order 升序：/dashboard(0) → /task(1) → /files(2)
	assert.Equal(t, "/dashboard", rows[0].MenuCode)
	assert.Equal(t, "/task", rows[1].MenuCode)
	assert.Equal(t, "/files", rows[2].MenuCode)
	assert.False(t, rows[2].Enabled)
	for _, row := range rows {
		assert.Equal(t, userID, row.UserID)
		assert.Equal(t, int64(1), row.Version, "同一用户的全部偏好行共享同一版本")
	}

	version, err = r.CurrentVersion(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), version)
}

// 整体替换语义：第二次保存后旧行（含已被移除的菜单）不得残留。
func TestUserMenuPreferenceRepoReplaceRemovesStaleRows(t *testing.T) {
	db, userID := openMenuPrefsDB(t)
	r := NewUserMenuPreferenceRepository(db)
	ctx := context.Background()

	v1, err := savePrefs(t, db, r, userID, 0, []PreferenceEntry{
		{MenuCode: "/task", Enabled: true, SortOrder: 0},
		{MenuCode: "/files", Enabled: true, SortOrder: 1},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), v1)

	v2, err := savePrefs(t, db, r, userID, v1, []PreferenceEntry{
		{MenuCode: "/task", Enabled: false, SortOrder: 0},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), v2)

	rows, err := r.ListByUser(ctx, userID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "/task", rows[0].MenuCode)
	assert.False(t, rows[0].Enabled)
	assert.Equal(t, int64(2), rows[0].Version)
}

// 乐观锁：版本不一致时拒绝覆盖，且原有数据保持不变。
func TestUserMenuPreferenceRepoVersionConflict(t *testing.T) {
	db, userID := openMenuPrefsDB(t)
	r := NewUserMenuPreferenceRepository(db)
	ctx := context.Background()

	// 首次保存就要求 expected_version=3 → 冲突，且不写入任何行
	_, err := savePrefs(t, db, r, userID, 3, []PreferenceEntry{{MenuCode: "/task"}})
	assert.ErrorIs(t, err, ErrVersionConflict)
	rows, err := r.ListByUser(ctx, userID)
	require.NoError(t, err)
	assert.Empty(t, rows)

	// 正常写入版本 1
	require.NoError(t, func() error {
		_, err := savePrefs(t, db, r, userID, 0, []PreferenceEntry{
			{MenuCode: "/task", Enabled: true, SortOrder: 0},
		})
		return err
	}())

	// 用过期版本 0 再次保存 → 冲突，旧数据保持不变
	_, err = savePrefs(t, db, r, userID, 0, []PreferenceEntry{
		{MenuCode: "/files", Enabled: false, SortOrder: 0},
	})
	assert.ErrorIs(t, err, ErrVersionConflict)

	rows, err = r.ListByUser(ctx, userID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "/task", rows[0].MenuCode, "冲突的保存不得覆盖已有偏好")
	assert.True(t, rows[0].Enabled)

	version, err := r.CurrentVersion(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), version, "冲突的保存不得推进版本号")
}

// 并发保存：同一用户两条并发写入只能有一条成功，另一条返回版本冲突。
func TestUserMenuPreferenceRepoConcurrentSave(t *testing.T) {
	db, userID := openMenuPrefsDB(t)
	r := NewUserMenuPreferenceRepository(db)

	_, err := savePrefs(t, db, r, userID, 0, []PreferenceEntry{{MenuCode: "/task"}})
	require.NoError(t, err)

	entriesA := []PreferenceEntry{{MenuCode: "/task", Enabled: true, SortOrder: 0}}
	entriesB := []PreferenceEntry{{MenuCode: "/files", Enabled: false, SortOrder: 0}}

	var wg sync.WaitGroup
	results := make([]error, 2)
	wg.Add(2)
	for i, entries := range [][]PreferenceEntry{entriesA, entriesB} {
		go func(idx int, items []PreferenceEntry) {
			defer wg.Done()
			_, err := savePrefs(t, db, r, userID, 1, items)
			results[idx] = err
		}(i, entries)
	}
	wg.Wait()

	success, conflict := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrVersionConflict):
			conflict++
		default:
			t.Fatalf("并发保存返回了非预期错误: %v", err)
		}
	}
	assert.Equal(t, 1, success, "并发保存只允许一条成功")
	assert.Equal(t, 1, conflict, "另一条必须返回版本冲突")

	version, err := r.CurrentVersion(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), version)
}

// 恢复默认：删除该用户全部偏好，但版本继续单调递增（不回退到 0）；
// 重复调用安全（无行可删时幂等）。
func TestUserMenuPreferenceRepoReset(t *testing.T) {
	db, userID := openMenuPrefsDB(t)
	r := NewUserMenuPreferenceRepository(db)
	ctx := context.Background()

	_, err := savePrefs(t, db, r, userID, 0, []PreferenceEntry{
		{MenuCode: "/task"}, {MenuCode: "/files"},
	})
	require.NoError(t, err)

	var deleted, resetVersion int64
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		n, v, err := r.ResetTx(ctx, tx, userID)
		deleted, resetVersion = n, v
		return err
	}))
	assert.Equal(t, int64(2), deleted)
	assert.Equal(t, int64(2), resetVersion, "恢复默认也应推进版本（1 -> 2）")

	rows, err := r.ListByUser(ctx, userID)
	require.NoError(t, err)
	assert.Empty(t, rows)

	version, err := r.CurrentVersion(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), version, "恢复默认后版本不得回退到 0")

	// 再次恢复默认：无行可删，返回 0 且版本保持不变（幂等）
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		n, v, err := r.ResetTx(ctx, tx, userID)
		assert.Equal(t, int64(0), n)
		assert.Equal(t, int64(2), v)
		return err
	}))

	// 旧客户端用 expected_version=0 重新保存必须冲突
	_, err = savePrefs(t, db, r, userID, 0, []PreferenceEntry{{MenuCode: "/dashboard"}})
	assert.ErrorIs(t, err, ErrVersionConflict)

	// 使用最新版本 2 才能保存成功 -> 3
	v, err := savePrefs(t, db, r, userID, 2, []PreferenceEntry{{MenuCode: "/dashboard"}})
	require.NoError(t, err)
	assert.Equal(t, int64(3), v)
}

// 数据库层唯一约束兜底：(user_id, menu_code) 不允许重复。
func TestUserMenuPreferenceRepoUniqueConstraint(t *testing.T) {
	db, userID := openMenuPrefsDB(t)

	row := func() *model.UserMenuPreference {
		return &model.UserMenuPreference{
			ID:       uuid.New(),
			UserID:   userID,
			MenuCode: "/task",
			Enabled:  true,
			Version:  1,
		}
	}
	require.NoError(t, db.Create(row()).Error)
	assert.Error(t, db.Create(row()).Error,
		"重复 (user_id, menu_code) 应触发 ux_user_menu_preferences_user_menu 唯一索引冲突")
}

// 排序位置为负时由 repo 校验拒绝（数据库 CHECK 约束作为兜底）。
func TestUserMenuPreferenceRepoNegativeSortOrderRejected(t *testing.T) {
	db, userID := openMenuPrefsDB(t)
	r := NewUserMenuPreferenceRepository(db)

	_, err := savePrefs(t, db, r, userID, 0, []PreferenceEntry{{MenuCode: "/task", SortOrder: -1}})
	assert.ErrorIs(t, err, ErrInvalidSortOrder)
}
