package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/workspace/dto"
	"github.com/Yogdunana/StarByte/backend/internal/workspace/model"
	"github.com/Yogdunana/StarByte/backend/internal/workspace/repo"
	"github.com/Yogdunana/StarByte/backend/internal/workspace/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// testPrefix 本文件创建的模板编码与审计 RequestID 的统一前缀
// （连字符无 LIKE 通配语义），清理时只删除此前缀的数据，
// 不触碰系统预置模板、已有用户或其他测试的审计记录。
const testPrefix = "utwsvc-"

func setupWorkspaceService(t *testing.T) (service.WorkspaceTemplateService, *gorm.DB, uuid.UUID) {
	t.Helper()
	db := testutil.OpenPostgres(t)

	var tables int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM information_schema.tables
		WHERE table_name IN ('workspace_templates', 'audit_logs', 'users')`).Scan(&tables).Error)
	if tables < 3 {
		t.Skip("workspace_templates / audit_logs / users 表不齐全（本地未执行迁移 up），跳过 DB 集成测试")
	}

	// audit_logs.user_id 存在指向 users(id) 的外键，
	// 因此这里创建一条本测试专用的真实用户，测试结束后删除。
	userID := uuid.New()
	username := testPrefix + "user_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	require.NoError(t, db.Exec(
		`INSERT INTO users (id, username, password_hash) VALUES (?, ?, ?)`,
		userID, username, "utwsvc-placeholder-not-a-real-hash").Error)

	var original uuid.UUID
	var active model.WorkspaceTemplate
	if err := db.Where("is_active = true").First(&active).Error; err == nil {
		original = active.ID
	}

	require.NoError(t, db.Exec(`UPDATE workspace_templates SET is_active = false WHERE code LIKE ?`,
		testPrefix+"%").Error)
	require.NoError(t, db.Where("code LIKE ?", testPrefix+"%").
		Delete(&model.WorkspaceTemplate{}).Error)

	t.Cleanup(func() {
		// 逐条收集清理错误，全部步骤执行完毕后统一报告：
		// 单步失败不中断后续清理（避免留下更多残留），但测试必然失败。
		var cleanupErrs []error
		if err := db.Exec(`UPDATE workspace_templates SET is_active = false WHERE code LIKE ?`,
			testPrefix+"%").Error; err != nil {
			cleanupErrs = append(cleanupErrs, fmt.Errorf("停用测试模板: %w", err))
		}
		if err := db.Where("code LIKE ?", testPrefix+"%").
			Delete(&model.WorkspaceTemplate{}).Error; err != nil {
			cleanupErrs = append(cleanupErrs, fmt.Errorf("删除测试模板: %w", err))
		}
		if original != uuid.Nil {
			if err := db.Exec(`UPDATE workspace_templates SET is_active = true
				WHERE id = ? AND NOT EXISTS (SELECT 1 FROM workspace_templates WHERE is_active = true)`,
				original).Error; err != nil {
				cleanupErrs = append(cleanupErrs, fmt.Errorf("恢复原激活模板: %w", err))
			}
		}
		// 先删本测试写入的审计记录，再删测试用户（audit_logs.user_id
		// 为 ON DELETE SET NULL，顺序颠倒会留下无法识别的空用户审计行）。
		if err := db.Exec(`DELETE FROM audit_logs WHERE request_id LIKE ?`,
			testPrefix+"%").Error; err != nil {
			cleanupErrs = append(cleanupErrs, fmt.Errorf("删除测试审计记录: %w", err))
		}
		if err := db.Exec(`DELETE FROM users WHERE id = ?`, userID).Error; err != nil {
			cleanupErrs = append(cleanupErrs, fmt.Errorf("删除测试用户: %w", err))
		}
		require.NoError(t, errors.Join(cleanupErrs...), "测试数据清理失败，可能残留数据")
	})

	return service.NewWorkspaceTemplateService(db, repo.NewWorkspaceTemplateRepository(db)), db, userID
}

func errorCode(t *testing.T, err error) int {
	t.Helper()
	var appErr *response.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return 0
}

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	require.NoError(t, err)
	return id
}

func testAudit(tag string, userID uuid.UUID) service.AuditInfo {
	return service.AuditInfo{
		UserID:    &userID,
		Username:  "utwsvc_tester",
		RequestID: testPrefix + tag + "-" + uuid.NewString(),
		IP:        "127.0.0.1",
		Method:    "PUT",
		Path:      "/api/v1/system/workspace-templates/ut/activate",
	}
}

func createTemplate(t *testing.T, svc service.WorkspaceTemplateService, code string) *dto.TemplateResponse {
	t.Helper()
	out, err := svc.Create(context.Background(), &dto.CreateTemplateRequest{
		Code:        code,
		Name:        "集成测试模板",
		Description: "utwsvc 集成测试数据",
		MenuConfig: []dto.MenuConfigItem{
			{Path: "/dashboard", GroupKey: "work"},
			{Path: "/task", GroupKey: "collab"},
		},
	}, nil)
	require.NoError(t, err)
	return out
}

func countAuditByRID(t *testing.T, db *gorm.DB, requestID string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, db.Model(&middleware.AuditLogEntry{}).Where("request_id = ?", requestID).Count(&n).Error)
	return n
}

func activeCount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var n int64
	require.NoError(t, db.Model(&model.WorkspaceTemplate{}).Where("is_active = true").Count(&n).Error)
	return n
}

func TestServiceCreateGetUpdateDelete(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	ctx := context.Background()
	code := testPrefix + uuid.NewString()[:8]

	created := createTemplate(t, svc, code)
	assert.False(t, created.IsSystem, "自定义模板 is_system 必须为 false")
	assert.False(t, created.IsActive, "创建后不得自动激活")

	id := mustUUID(t, created.ID)
	got, err := svc.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, code, got.Code)
	assert.True(t, json.Valid(got.MenuConfig))

	name := "更新后的模板名称"
	hidden := false
	payload := []dto.MenuConfigItem{{Path: "/interview", Visible: &hidden, GroupKey: "recruit"}}
	updated, err := svc.Update(ctx, id, &dto.UpdateTemplateRequest{Name: &name, MenuConfig: &payload})
	require.NoError(t, err)
	assert.Equal(t, name, updated.Name)
	assert.Contains(t, string(updated.MenuConfig), `"visible":false`)

	list, total, err := svc.List(ctx, 1, 100)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, int64(1))
	found := false
	for _, item := range list {
		if item.Code == code {
			found = true
		}
	}
	assert.True(t, found)

	info := testAudit("delete", userID)
	audited, err := svc.Delete(ctx, id, info)
	require.NoError(t, err)
	assert.True(t, audited, "删除成功应在事务内写入业务审计")
	assert.Equal(t, int64(1), countAuditByRID(t, db, info.RequestID))

	_, err = svc.Get(ctx, id)
	assert.Equal(t, response.CodeWorkspaceTplNotFound, errorCode(t, err))

	var entry middleware.AuditLogEntry
	require.NoError(t, db.Where("request_id = ?", info.RequestID).First(&entry).Error)
	assert.Equal(t, "DELETE", entry.Action)
	assert.Equal(t, "workspace", entry.Module)
	assert.Equal(t, "workspace_template", entry.EntityType)
	assert.Equal(t, id.String(), entry.EntityID)
	assert.Contains(t, entry.BeforeJSON, code, "删除审计应保留 before 快照")
	assert.Equal(t, "delete", entry.ComplianceFlags)
	require.NotNil(t, entry.UserID)
	assert.Equal(t, userID, *entry.UserID, "审计必须记录真实操作者 ID")
	assert.Equal(t, "utwsvc_tester", entry.Username)
}

func TestServiceCreateDuplicateCode(t *testing.T) {
	svc, _, _ := setupWorkspaceService(t)
	code := testPrefix + uuid.NewString()[:8]
	createTemplate(t, svc, code)

	_, err := svc.Create(context.Background(), &dto.CreateTemplateRequest{
		Code: code, Name: "重复编码",
	}, nil)
	require.Error(t, err)
	assert.Equal(t, response.CodeWorkspaceTplCodeExists, errorCode(t, err))
}

func TestServiceCreateInvalidMenuConfig(t *testing.T) {
	svc, _, _ := setupWorkspaceService(t)
	_, err := svc.Create(context.Background(), &dto.CreateTemplateRequest{
		Code:       testPrefix + uuid.NewString()[:8],
		Name:       "非法配置",
		MenuConfig: []dto.MenuConfigItem{{Path: "task"}},
	}, nil)
	require.Error(t, err)
	assert.Equal(t, response.CodeWorkspaceCfgInvalid, errorCode(t, err))
}

func TestServiceGetNotFound(t *testing.T) {
	svc, _, _ := setupWorkspaceService(t)
	_, err := svc.Get(context.Background(), uuid.New())
	require.Error(t, err)
	assert.Equal(t, response.CodeWorkspaceTplNotFound, errorCode(t, err))
}

func TestServiceDeleteSystemTemplateProtected(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	ctx := context.Background()

	var system model.WorkspaceTemplate
	err := db.Where("is_system = true").First(&system).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		t.Skip("库中没有系统预置模板（迁移种子未写入），跳过")
	}
	require.NoError(t, err)

	info := testAudit("del-system", userID)
	audited, err := svc.Delete(ctx, system.ID, info)

	require.Error(t, err)
	assert.Equal(t, response.CodeWorkspaceTplProtected, errorCode(t, err))
	assert.False(t, audited, "失败操作不得标记业务审计")
	assert.Equal(t, int64(0), countAuditByRID(t, db, info.RequestID), "失败操作不得写入业务审计")

	var cnt int64
	require.NoError(t, db.Model(&model.WorkspaceTemplate{}).Where("id = ?", system.ID).Count(&cnt).Error)
	assert.Equal(t, int64(1), cnt, "系统模板必须仍然存在")
}

func TestServiceDeleteActiveTemplateProtected(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	ctx := context.Background()
	code := testPrefix + uuid.NewString()[:8]
	created := createTemplate(t, svc, code)
	id := mustUUID(t, created.ID)

	_, err := svc.Activate(ctx, id, testAudit("act-for-del", userID))
	require.NoError(t, err)

	info := testAudit("del-active", userID)
	audited, err := svc.Delete(ctx, id, info)

	require.Error(t, err)
	assert.Equal(t, response.CodeWorkspaceTplProtected, errorCode(t, err))
	assert.False(t, audited)
	assert.Equal(t, int64(0), countAuditByRID(t, db, info.RequestID))

	var rec model.WorkspaceTemplate
	require.NoError(t, db.Where("id = ?", id).First(&rec).Error)
	assert.True(t, rec.IsActive, "激活状态不得因删除失败而改变")
}

func TestServiceActivateSuccess(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	ctx := context.Background()
	code := testPrefix + uuid.NewString()[:8]
	created := createTemplate(t, svc, code)
	id := mustUUID(t, created.ID)

	info := testAudit("activate", userID)
	audited, err := svc.Activate(ctx, id, info)
	require.NoError(t, err)
	assert.True(t, audited, "激活成功应在事务内写入业务审计")

	assert.Equal(t, int64(1), activeCount(t, db), "全系统只能有一个激活模板")

	active, err := svc.GetActive(ctx)
	require.NoError(t, err)
	require.NotNil(t, active)
	assert.Equal(t, code, active.Code)

	var entry middleware.AuditLogEntry
	require.NoError(t, db.Where("request_id = ?", info.RequestID).First(&entry).Error)
	assert.Equal(t, "ACTIVATE", entry.Action)
	assert.Equal(t, "workspace_template", entry.EntityType)
	assert.Equal(t, id.String(), entry.EntityID)
	assert.Contains(t, entry.BeforeJSON, "previous_active", "before 快照应包含旧激活模板")
	assert.Contains(t, entry.AfterJSON, `"is_active":true`, "after 快照应包含激活后状态")
	assert.NotEmpty(t, entry.DiffJSON)
	require.NotNil(t, entry.UserID)
	assert.Equal(t, userID, *entry.UserID)
}

// TestServiceUpdateKeepsActivationState 回归 A2（服务层）：
// 模板激活后再执行普通更新，必须保持激活状态不被覆盖。
func TestServiceUpdateKeepsActivationState(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	ctx := context.Background()
	code := testPrefix + uuid.NewString()[:8]
	created := createTemplate(t, svc, code)
	id := mustUUID(t, created.ID)

	_, err := svc.Activate(ctx, id, testAudit("act-before-update", userID))
	require.NoError(t, err)

	name := "激活后更新名称"
	_, err = svc.Update(ctx, id, &dto.UpdateTemplateRequest{Name: &name})
	require.NoError(t, err)

	var rec model.WorkspaceTemplate
	require.NoError(t, db.Where("id = ?", id).First(&rec).Error)
	assert.True(t, rec.IsActive, "普通更新不得撤销已发生的激活")
	assert.Equal(t, name, rec.Name, "白名单列应正常更新")
	assert.Equal(t, code, rec.Code, "普通更新不得修改 code")
	assert.False(t, rec.IsSystem)
}

func TestServiceActivateIdempotent(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	ctx := context.Background()
	code := testPrefix + uuid.NewString()[:8]
	created := createTemplate(t, svc, code)
	id := mustUUID(t, created.ID)

	_, err := svc.Activate(ctx, id, testAudit("activate-1", userID))
	require.NoError(t, err)

	var before time.Time
	require.NoError(t, db.Raw(`SELECT updated_at FROM workspace_templates WHERE id = ?`, id).Scan(&before).Error)

	info := testAudit("activate-2", userID)
	audited, err := svc.Activate(ctx, id, info)
	require.NoError(t, err)
	assert.False(t, audited, "重复激活当前模板不得产生业务审计")
	assert.Equal(t, int64(0), countAuditByRID(t, db, info.RequestID))

	var after time.Time
	require.NoError(t, db.Raw(`SELECT updated_at FROM workspace_templates WHERE id = ?`, id).Scan(&after).Error)
	assert.True(t, before.Equal(after), "重复激活不得执行 UPDATE（updated_at 不应变化）")
	assert.Equal(t, int64(1), activeCount(t, db))
}

func TestServiceActivateNotFound(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	info := testAudit("activate-missing", userID)

	audited, err := svc.Activate(context.Background(), uuid.New(), info)
	require.Error(t, err)
	assert.Equal(t, response.CodeWorkspaceTplNotFound, errorCode(t, err))
	assert.False(t, audited)
	assert.Equal(t, int64(0), countAuditByRID(t, db, info.RequestID))
}

// TestServiceActivateConcurrent 5 个并发激活请求（目标均存在、权限正常）
// 应全部成功，且最终只有一个激活模板。
func TestServiceActivateConcurrent(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	ctx := context.Background()

	const n = 5
	ids := make([]uuid.UUID, 0, n)
	for i := 0; i < n; i++ {
		created := createTemplate(t, svc, testPrefix+uuid.NewString()[:8])
		ids = append(ids, mustUUID(t, created.ID))
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, n)
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id uuid.UUID) {
			defer wg.Done()
			<-start
			_, errs[i] = svc.Activate(ctx, id, testAudit("conc", userID))
		}(i, id)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		require.NoError(t, err, "并发激活请求 %d 应成功", i)
	}
	assert.Equal(t, int64(1), activeCount(t, db), "最终 is_active=true 的记录数必须等于 1")
}

// TestServiceDeleteConcurrentWithActivate 删除与激活并发：
// 恰好一个成功；若删除成功则模板不存在，否则模板存在且为激活态。
func TestServiceDeleteConcurrentWithActivate(t *testing.T) {
	svc, db, userID := setupWorkspaceService(t)
	ctx := context.Background()
	created := createTemplate(t, svc, testPrefix+uuid.NewString()[:8])
	id := mustUUID(t, created.ID)

	var wg sync.WaitGroup
	start := make(chan struct{})
	var delErr, actErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, delErr = svc.Delete(ctx, id, testAudit("race-del", userID))
	}()
	go func() {
		defer wg.Done()
		<-start
		_, actErr = svc.Activate(ctx, id, testAudit("race-act", userID))
	}()
	close(start)
	wg.Wait()

	assert.NotEqual(t, delErr == nil, actErr == nil,
		"删除与激活并发时必须恰好一个成功: delErr=%v actErr=%v", delErr, actErr)

	var cnt int64
	require.NoError(t, db.Model(&model.WorkspaceTemplate{}).Where("id = ?", id).Count(&cnt).Error)
	if delErr == nil {
		assert.Equal(t, int64(0), cnt, "删除成功时模板应不存在")
	} else {
		require.Equal(t, int64(1), cnt, "删除失败时模板应保留")
		var rec model.WorkspaceTemplate
		require.NoError(t, db.Where("id = ?", id).First(&rec).Error)
		assert.True(t, rec.IsActive, "激活成功时模板应为激活态")
	}
	assert.Equal(t, int64(1), activeCount(t, db), "任何情况下激活模板数量恒为 1")
}

// TestTxRollbackKeepsDataAndAuditConsistent 验证业务变更与业务审计同事务：
// 审计写入失败时，删除也必须回滚。
func TestTxRollbackKeepsDataAndAuditConsistent(t *testing.T) {
	_, db, _ := setupWorkspaceService(t)
	ctx := context.Background()
	r := repo.NewWorkspaceTemplateRepository(db)

	code := testPrefix + uuid.NewString()[:8]
	rec := &model.WorkspaceTemplate{
		ID:         uuid.New(),
		Code:       code,
		Name:       "事务回滚测试",
		MenuConfig: json.RawMessage(`[]`),
	}
	require.NoError(t, db.Create(rec).Error)

	rid := testPrefix + "rollback-" + uuid.NewString()
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := r.DeleteTx(ctx, tx, rec.ID); err != nil {
			return err
		}
		// 故意让审计写入失败（operation 超过 varchar(100) 上限）
		entry := &middleware.AuditLogEntry{
			ID:         uuid.New(),
			Operation:  strings.Repeat("x", 200),
			Module:     "workspace",
			Action:     "DELETE",
			RequestID:  rid,
			EntityType: "workspace_template",
			EntityID:   rec.ID.String(),
			CreatedAt:  time.Now(),
		}
		return tx.Create(entry).Error
	})
	require.Error(t, err, "审计写入失败应导致事务回滚")

	var cnt int64
	require.NoError(t, db.Model(&model.WorkspaceTemplate{}).Where("id = ?", rec.ID).Count(&cnt).Error)
	assert.Equal(t, int64(1), cnt, "事务回滚后业务数据必须保留")
	assert.Equal(t, int64(0), countAuditByRID(t, db, rid), "审计必须与业务变更一同回滚")
}
