package service

import (
	"context"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/dto"
	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/model"
	"github.com/Yogdunana/StarByte/backend/internal/menuprefs/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// stubRepo 只实现服务层用到的仓储能力，避免单测依赖数据库。
type stubRepo struct {
	rows         []model.UserMenuPreference
	version      int64
	saveErr      error
	saveVersion  int64
	resetErr     error
	resetVersion int64
	resetDeleted int64
	saveCalled   bool
	resetCalled  bool
}

func (s *stubRepo) ListByUser(context.Context, uuid.UUID) ([]model.UserMenuPreference, error) {
	return s.rows, nil
}

func (s *stubRepo) CurrentVersion(context.Context, uuid.UUID) (int64, error) {
	return s.version, nil
}

func (s *stubRepo) SaveTx(context.Context, *gorm.DB, uuid.UUID, int64, []repo.PreferenceEntry) (int64, error) {
	return s.saveVersion, s.saveErr
}

func (s *stubRepo) ResetTx(context.Context, *gorm.DB, uuid.UUID) (int64, int64, error) {
	return s.resetDeleted, s.resetVersion, s.resetErr
}

// stubPaths 固定返回激活模板允许的菜单 path 集合；nil 表示无激活模板。
type stubPaths struct {
	paths map[string]struct{}
}

func (s stubPaths) ActiveMenuPaths(context.Context) (map[string]struct{}, error) {
	return s.paths, nil
}

// TestGetRejectsNilUser 未认证用户不得读取偏好。
func TestGetRejectsNilUser(t *testing.T) {
	svc := &menuPreferenceService{repo: &stubRepo{}}
	_, err := svc.Get(context.Background(), uuid.Nil)
	assert.Equal(t, ErrUnauthenticated, err)
}

// TestGetMapsRowsAndVersion 读取结果按仓储返回映射为 DTO，
// 无偏好时返回空数组而不是 nil（前端据此判断「全部使用模板默认」）。
func TestGetMapsRowsAndVersion(t *testing.T) {
	svc := &menuPreferenceService{repo: &stubRepo{
		version: 3,
		rows: []model.UserMenuPreference{
			{MenuCode: "/task", Enabled: false, SortOrder: 2},
		},
	}}
	out, err := svc.Get(context.Background(), uuid.New())
	require.NoError(t, err)
	assert.Equal(t, int64(3), out.Version)
	require.Len(t, out.Preferences, 1)
	assert.Equal(t, "/task", out.Preferences[0].MenuCode)
	assert.False(t, out.Preferences[0].Enabled)

	empty, err := (&menuPreferenceService{repo: &stubRepo{}}).Get(context.Background(), uuid.New())
	require.NoError(t, err)
	assert.NotNil(t, empty.Preferences, "无偏好时应返回空数组")
	assert.Empty(t, empty.Preferences)
}

// TestSaveRejectsEmptyPreferences 空偏好应返回 400，且不进入事务。
func TestSaveRejectsEmptyPreferences(t *testing.T) {
	svc := &menuPreferenceService{repo: &stubRepo{}, paths: stubPaths{}}
	_, _, err := svc.Save(context.Background(), uuid.New(), &dto.UpdateMenuPreferencesRequest{}, AuditInfo{})
	require.Error(t, err)
	appErr, ok := err.(*response.AppError)
	require.True(t, ok)
	assert.Equal(t, response.CodeBadRequest, appErr.Code)
}

// TestSaveRejectsMenuNotInActiveTemplate 菜单不在当前激活模板中时返回 36002，
// 防止客户端伪造任意 path 写入个人偏好。
func TestSaveRejectsMenuNotInActiveTemplate(t *testing.T) {
	svc := &menuPreferenceService{
		repo:  &stubRepo{},
		paths: stubPaths{paths: map[string]struct{}{"/task": {}}},
	}
	req := &dto.UpdateMenuPreferencesRequest{
		ExpectedVersion: 0,
		Preferences:     []dto.MenuPreferenceItem{{MenuCode: "/unknown", SortOrder: 0}},
	}
	_, _, err := svc.Save(context.Background(), uuid.New(), req, AuditInfo{})
	require.Error(t, err)
	appErr, ok := err.(*response.AppError)
	require.True(t, ok)
	assert.Equal(t, response.CodeMenuPrefsMenuNotFound, appErr.Code)
}

// TestMapRepoError 仓储错误到业务错误码的映射。
func TestMapRepoError(t *testing.T) {
	assert.NoError(t, mapRepoError(nil))
	assert.Equal(t, ErrVersionConflict, mapRepoError(repo.ErrVersionConflict))
	assert.Equal(t, ErrInvalidUserID, mapRepoError(repo.ErrInvalidUserID))

	for _, err := range []error{repo.ErrEmptyPreferences, repo.ErrDuplicateMenuCode, repo.ErrInvalidMenuCode, repo.ErrInvalidSortOrder} {
		appErr, ok := mapRepoError(err).(*response.AppError)
		require.True(t, ok)
		assert.Equal(t, response.CodeBadRequest, appErr.Code)
	}
}

// TestVersionStaysMonotonicAcrossReset 核心回归：
// 恢复默认删除偏好行后，版本必须继续递增，旧客户端（持有旧版本号）
// 不能通过乐观锁覆盖新配置。
func TestVersionStaysMonotonicAcrossReset(t *testing.T) {
	db := testutil.OpenPostgres(t)

	var tables int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM information_schema.tables
		WHERE table_name IN ('user_menu_preferences', 'user_menu_preference_versions', 'users')`).Scan(&tables).Error)
	if tables < 3 {
		t.Skip("menu-prefs 相关表不齐全（本地未执行 migrate 81/82），跳过 DB 测试")
	}

	userID := uuid.New()
	username := "utmp_svc_" + uuid.NewString()[:8]
	require.NoError(t, db.Exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, ?)`,
		userID, username, "utmp-placeholder-not-a-real-hash").Error)
	t.Cleanup(func() {
		require.NoError(t, db.Exec(`DELETE FROM users WHERE id = ?`, userID).Error)
	})

	r := repo.NewUserMenuPreferenceRepository(db)
	svc := NewMenuPreferenceService(db, r)
	ctx := context.Background()
	info := AuditInfo{UserID: &userID, Username: username, RequestID: "test-req", Method: "PUT", Path: "/me/menu-preferences"}

	// 首次保存：0 -> 1
	version, audited, err := svc.Save(ctx, userID, &dto.UpdateMenuPreferencesRequest{
		ExpectedVersion: 0,
		Preferences:     []dto.MenuPreferenceItem{{MenuCode: "/task", Enabled: false, SortOrder: 0}},
	}, info)
	require.NoError(t, err)
	assert.True(t, audited)
	assert.Equal(t, int64(1), version)

	// 恢复默认：删除偏好行，但版本 +1（不回退到 0）
	resetVersion, audited, err := svc.Reset(ctx, userID, info)
	require.NoError(t, err)
	assert.True(t, audited)
	assert.Equal(t, int64(2), resetVersion)

	got, err := svc.Get(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), got.Version)
	assert.Empty(t, got.Preferences)

	// 旧客户端仍持 version=1：必须冲突，不能覆盖
	_, _, err = svc.Save(ctx, userID, &dto.UpdateMenuPreferencesRequest{
		ExpectedVersion: 1,
		Preferences:     []dto.MenuPreferenceItem{{MenuCode: "/task", Enabled: true, SortOrder: 0}},
	}, info)
	assert.Equal(t, ErrVersionConflict, err)

	// 使用最新版本 2 才能保存成功 -> 3
	version, _, err = svc.Save(ctx, userID, &dto.UpdateMenuPreferencesRequest{
		ExpectedVersion: 2,
		Preferences:     []dto.MenuPreferenceItem{{MenuCode: "/task", Enabled: true, SortOrder: 0}},
	}, info)
	require.NoError(t, err)
	assert.Equal(t, int64(3), version)

	// 多次恢复默认幂等：无偏好行时版本不再变化
	third, _, err := svc.Reset(ctx, userID, info)
	require.NoError(t, err)
	fourth, _, err := svc.Reset(ctx, userID, info)
	require.NoError(t, err)
	assert.Equal(t, third, fourth, "无偏好行时恢复默认应幂等")
}
