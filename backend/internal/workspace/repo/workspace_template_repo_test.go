package repo

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/workspace/model"
	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 测试数据统一使用 ut_ws_ 前缀，清理时只删除本前缀的行，
// 不触碰迁移种子的系统模板或其他任何数据。
const testCodePrefix = "ut_ws_"

func openRepoDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.OpenPostgres(t)

	var cnt int64
	require.NoError(t, db.Raw(
		`SELECT count(*) FROM information_schema.tables WHERE table_name = 'workspace_templates'`,
	).Scan(&cnt).Error)
	if cnt == 0 {
		t.Skip("workspace_templates 表尚未迁移（本地未执行 migrate up），跳过 DB 测试")
	}

	cleanup := func() {
		require.NoError(t, db.Where("code LIKE ?", testCodePrefix+"%").
			Delete(&model.WorkspaceTemplate{}).Error, "测试数据清理失败，可能残留数据")
	}
	cleanup()
	t.Cleanup(cleanup)
	return db
}

func newTestTemplate(code string) *model.WorkspaceTemplate {
	return &model.WorkspaceTemplate{
		ID:          uuid.New(),
		Code:        code,
		Name:        "阶段1单测模板",
		Description: "workspace repo 单测数据，可安全删除",
		IsSystem:    false,
		IsActive:    false,
		MenuConfig:  json.RawMessage(`[{"path":"/dashboard","visible":true,"group_key":"work"}]`),
	}
}

func TestWorkspaceTemplateRepoCRUD(t *testing.T) {
	db := openRepoDB(t)
	r := NewWorkspaceTemplateRepository(db)
	ctx := context.Background()

	code := testCodePrefix + uuid.NewString()[:8]
	rec := newTestTemplate(code)

	require.NoError(t, r.Create(ctx, rec))

	got, err := r.GetByCode(ctx, code)
	require.NoError(t, err)
	assert.Equal(t, rec.ID, got.ID)
	assert.Equal(t, code, got.Code)
	assert.False(t, got.IsSystem)
	assert.False(t, got.IsActive)
	assert.True(t, json.Valid(got.MenuConfig))

	byID, err := r.GetByID(ctx, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, code, byID.Code)

	byID.Name = "阶段1单测模板-已更新"
	require.NoError(t, r.Update(ctx, byID))
	again, err := r.GetByID(ctx, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, "阶段1单测模板-已更新", again.Name)

	// 删除必须经过 DeleteTx（阶段 2.1 已移除无保护的 Delete 方法）
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		_, err := r.DeleteTx(ctx, tx, rec.ID)
		return err
	}))
	_, err = r.GetByID(ctx, rec.ID)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

// TestWorkspaceTemplateRepoUpdateDoesNotClobberState 回归 A2：
// 用「读出来之后状态已变化」的旧快照调用 Update，
// 不得覆盖 is_active / code / is_system，只允许修改白名单列。
func TestWorkspaceTemplateRepoUpdateDoesNotClobberState(t *testing.T) {
	db := openRepoDB(t)
	r := NewWorkspaceTemplateRepository(db)
	ctx := context.Background()

	// 迁移种子中的 default 模板默认 is_active=true，而 ux_workspace_templates_one_active
	// 只允许一行激活（部分唯一索引）。测试结束时恢复它，避免污染共享测试库。
	var original model.WorkspaceTemplate
	hasOriginal := false
	if err := db.Where("is_active = ?", true).First(&original).Error; err == nil {
		hasOriginal = true
	} else {
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	}
	t.Cleanup(func() {
		// openRepoDB 注册的清理按 LIFO 在本函数之后执行，
		// 因此这里必须先停用测试行，再恢复原激活模板，否则会撞唯一索引。
		require.NoError(t, db.Exec(
			`UPDATE workspace_templates SET is_active = false WHERE code LIKE ?`,
			testCodePrefix+"%").Error, "停用测试模板失败")
		if hasOriginal {
			require.NoError(t, db.Exec(
				`UPDATE workspace_templates SET is_active = true
				  WHERE id = ? AND NOT EXISTS (SELECT 1 FROM workspace_templates WHERE is_active = true)`,
				original.ID).Error, "恢复原激活模板失败")
		}
	})

	code := testCodePrefix + uuid.NewString()[:8]
	rec := newTestTemplate(code)
	require.NoError(t, r.Create(ctx, rec))

	// 旧快照：此时 is_active=false
	stale, err := r.GetByID(ctx, rec.ID)
	require.NoError(t, err)
	require.False(t, stale.IsActive)

	// 模拟快照之后的并发激活：走真实激活事务，由它负责停用原激活模板，
	// 避免直接 UPDATE 触发 ux_workspace_templates_one_active 唯一约束冲突。
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		_, _, _, err := r.ActivateTx(ctx, tx, rec.ID)
		return err
	}))

	// 旧快照被恶意/错误地改成其它状态后执行普通更新
	stale.Name = "旧快照更新"
	stale.Code = "hijacked-code"
	stale.IsSystem = true
	stale.IsActive = false
	require.NoError(t, r.Update(ctx, stale))

	var after model.WorkspaceTemplate
	require.NoError(t, db.Where("id = ?", rec.ID).First(&after).Error)
	assert.Equal(t, "旧快照更新", after.Name, "白名单列应被更新")
	assert.True(t, after.IsActive, "普通更新不得覆盖已发生的激活状态")
	assert.Equal(t, code, after.Code, "普通更新不得修改 code")
	assert.False(t, after.IsSystem, "普通更新不得修改 is_system")
}

// TestWorkspaceTemplateRepoUpdateNotFound 普通更新记录不存在时返回 ErrRecordNotFound。
func TestWorkspaceTemplateRepoUpdateNotFound(t *testing.T) {
	db := openRepoDB(t)
	r := NewWorkspaceTemplateRepository(db)
	ctx := context.Background()

	rec := newTestTemplate(testCodePrefix + uuid.NewString()[:8]) // 未入库
	err := r.Update(ctx, rec)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestWorkspaceTemplateRepoDuplicateCode(t *testing.T) {
	db := openRepoDB(t)
	r := NewWorkspaceTemplateRepository(db)
	ctx := context.Background()

	code := testCodePrefix + uuid.NewString()[:8]
	require.NoError(t, r.Create(ctx, newTestTemplate(code)))
	assert.Error(t, r.Create(ctx, newTestTemplate(code)), "重复 code 应触发 ux_workspace_templates_code 唯一索引冲突")
}

func TestWorkspaceTemplateRepoListPagination(t *testing.T) {
	db := openRepoDB(t)
	r := NewWorkspaceTemplateRepository(db)
	ctx := context.Background()

	code := testCodePrefix + uuid.NewString()[:8]
	require.NoError(t, r.Create(ctx, newTestTemplate(code)))

	list, total, err := r.List(ctx, 1, 50)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, int64(1))

	found := false
	for _, item := range list {
		if item.Code == code {
			found = true
		}
	}
	assert.True(t, found, "第 1 页应包含刚创建的模板")

	// 越界页返回空列表但不报错
	empty, emptyTotal, err := r.List(ctx, 999, 50)
	require.NoError(t, err)
	assert.Equal(t, total, emptyTotal)
	assert.Empty(t, empty)
}

// GetActive 只读断言：存在激活模板时其 code 非空；
// 不存在时返回 gorm.ErrRecordNotFound（不校验是否系统模板，
// 避免与其他包的集成测试并行运行时互相干扰）。
func TestWorkspaceTemplateRepoGetActive(t *testing.T) {
	db := openRepoDB(t)
	r := NewWorkspaceTemplateRepository(db)
	ctx := context.Background()

	active, err := r.GetActive(ctx)
	if err == nil {
		assert.NotEmpty(t, active.Code)
		return
	}
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound, "GetActive 失败时只允许是「无激活模板」")
}
