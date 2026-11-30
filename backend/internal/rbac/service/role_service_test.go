package service

import (
	"context"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/rbac/dto"
	"github.com/Yogdunana/StarByte/backend/internal/rbac/model"
	"github.com/Yogdunana/StarByte/backend/internal/rbac/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// stubPermissionCache 是 PermissionCacheService 的测试替身，只关心操作者权限与超管身份。
type stubPermissionCache struct {
	perms       []string
	isSuper     bool
	invalidated []uuid.UUID
}

func (s *stubPermissionCache) GetUserPermissions(context.Context, uuid.UUID) ([]string, error) {
	return s.perms, nil
}

func (s *stubPermissionCache) InvalidateUserPermissions(context.Context, uuid.UUID) error {
	return nil
}

func (s *stubPermissionCache) InvalidateRolePermissions(_ context.Context, roleID uuid.UUID) error {
	s.invalidated = append(s.invalidated, roleID)
	return nil
}

func (s *stubPermissionCache) IsSuperAdmin(context.Context, uuid.UUID) (bool, error) {
	return s.isSuper, nil
}

func (s *stubPermissionCache) GetUserPermissionsAndSuperAdmin(context.Context, uuid.UUID) ([]string, bool, error) {
	return s.perms, s.isSuper, nil
}

func (s *stubPermissionCache) GetUserRoleCodes(context.Context, uuid.UUID) ([]string, error) {
	return nil, nil
}

func requireForbidden(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var appErr *response.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, response.CodeForbidden, appErr.Code)
}

// 普通管理员不能把角色权限扩到自己没有的权限之上（修复前该请求会直接成功）。
func TestAssignPermissions_DeniesPermissionAboveOperator(t *testing.T) {
	ctrl := gomock.NewController(t)
	permissionRepo := repo.NewMockPermissionRepo(ctrl)
	cache := &stubPermissionCache{perms: []string{"announcement:read"}}
	svc := NewRoleService(nil, nil, permissionRepo, cache)

	permID := uuid.New()
	permissionRepo.EXPECT().GetByIDs(gomock.Any(), nil, []uuid.UUID{permID}).
		Return([]model.Permission{{ID: permID, Code: "system:backup"}}, nil)

	err := svc.AssignPermissions(context.Background(), uuid.New(), uuid.New(), &dto.AssignPermissionsRequest{
		PermissionIDs: []string{permID.String()},
	})
	requireForbidden(t, err)
}

// 敏感权限即使操作者自己持有，也不允许转授给角色。
func TestAssignPermissions_DeniesSensitivePermissionEvenIfOwned(t *testing.T) {
	ctrl := gomock.NewController(t)
	permissionRepo := repo.NewMockPermissionRepo(ctrl)
	cache := &stubPermissionCache{perms: []string{"system:backup"}}
	svc := NewRoleService(nil, nil, permissionRepo, cache)

	permID := uuid.New()
	permissionRepo.EXPECT().GetByIDs(gomock.Any(), nil, []uuid.UUID{permID}).
		Return([]model.Permission{{ID: permID, Code: "system:backup"}}, nil)

	err := svc.AssignPermissions(context.Background(), uuid.New(), uuid.New(), &dto.AssignPermissionsRequest{
		PermissionIDs: []string{permID.String()},
	})
	requireForbidden(t, err)
}

// 操作者身份缺失时 fail-closed，不允许继续授权。
func TestAssignPermissions_DeniesMissingOperator(t *testing.T) {
	svc := NewRoleService(nil, nil, nil, &stubPermissionCache{})

	err := svc.AssignPermissions(context.Background(), uuid.Nil, uuid.New(), &dto.AssignPermissionsRequest{})
	requireForbidden(t, err)
}

// 普通管理员不能修改自己所属角色的权限。
func TestAssignPermissions_DeniesSelfOwnedRole(t *testing.T) {
	db := testutil.OpenPostgres(t)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()

	roleID := uuid.New()
	role := model.Role{ID: roleID, Name: "S2 Self Role", Code: "s2_self_" + uuid.NewString()}
	require.NoError(t, tx.Create(&role).Error)

	permID := uuid.New()
	perm := model.Permission{
		ID: permID, Name: "Read Announcement", Code: "announcement:read_" + uuid.NewString(),
		Type: model.PermissionTypeAPI, Status: 0,
	}
	require.NoError(t, tx.Create(&perm).Error)

	operatorID := uuid.New()
	require.NoError(t, tx.Create(&model.UserRole{ID: uuid.New(), UserID: operatorID, RoleID: roleID}).Error)

	cache := &stubPermissionCache{perms: []string{perm.Code}}
	svc := NewRoleService(tx, repo.NewRoleRepo(tx), repo.NewPermissionRepo(tx), cache)

	err := svc.AssignPermissions(context.Background(), operatorID, roleID, &dto.AssignPermissionsRequest{
		PermissionIDs: []string{permID.String()},
	})
	requireForbidden(t, err)

	var grants []model.RolePermission
	require.NoError(t, tx.Where("role_id = ?", roleID).Find(&grants).Error)
	assert.Empty(t, grants)
}

// 超级管理员不受授权上限限制。
func TestAssignPermissions_SuperAdminBypassesGrantCap(t *testing.T) {
	db := testutil.OpenPostgres(t)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()

	roleID := uuid.New()
	role := model.Role{ID: roleID, Name: "S2 Super Role", Code: "s2_super_" + uuid.NewString()}
	require.NoError(t, tx.Create(&role).Error)

	permID := uuid.New()
	perm := model.Permission{
		ID: permID, Name: "Backup System", Code: "system:backup_" + uuid.NewString(),
		Type: model.PermissionTypeAPI, Status: 0,
	}
	require.NoError(t, tx.Create(&perm).Error)

	cache := &stubPermissionCache{isSuper: true}
	svc := NewRoleService(tx, repo.NewRoleRepo(tx), repo.NewPermissionRepo(tx), cache)

	err := svc.AssignPermissions(context.Background(), uuid.New(), roleID, &dto.AssignPermissionsRequest{
		PermissionIDs: []string{permID.String()},
	})
	require.NoError(t, err)

	var grants []model.RolePermission
	require.NoError(t, tx.Where("role_id = ?", roleID).Find(&grants).Error)
	require.Len(t, grants, 1)
	assert.Equal(t, permID, grants[0].PermissionID)
	assert.Equal(t, []uuid.UUID{roleID}, cache.invalidated)
}
