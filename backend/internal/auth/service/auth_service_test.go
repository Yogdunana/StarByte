package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/auth/dto"
	authmodel "github.com/Yogdunana/StarByte/backend/internal/auth/model"
	"github.com/Yogdunana/StarByte/backend/internal/user/activation"
	"github.com/Yogdunana/StarByte/backend/internal/user/model"
	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/Yogdunana/StarByte/backend/pkg/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// mockUserRepo mocks the user repo for testing.
type mockUserRepo struct {
	mock.Mock
}

func (m *mockUserRepo) Create(ctx context.Context, tx *gorm.DB, user *model.User) error {
	args := m.Called(ctx, tx, user)
	return args.Error(0)
}

func (m *mockUserRepo) GetByID(ctx context.Context, id uuid.UUID) (*model.User, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *mockUserRepo) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	args := m.Called(ctx, username)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *mockUserRepo) Update(ctx context.Context, tx *gorm.DB, user *model.User) error {
	args := m.Called(ctx, tx, user)
	return args.Error(0)
}

func (m *mockUserRepo) Delete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockUserRepo) HardDelete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockUserRepo) List(ctx context.Context, page, pageSize int, keyword string, status *int, deptID uuid.UUID) ([]model.User, int64, error) {
	args := m.Called(ctx, page, pageSize, keyword, status, deptID)
	return args.Get(0).([]model.User), args.Get(1).(int64), args.Error(2)
}

func (m *mockUserRepo) UpdateLastLogin(ctx context.Context, id uuid.UUID, ip string) error {
	args := m.Called(ctx, id, ip)
	return args.Error(0)
}

func (m *mockUserRepo) GetByIdentity(ctx context.Context, identityType, identityValue string) (*model.User, error) {
	args := m.Called(ctx, identityType, identityValue)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *mockUserRepo) CreateIdentity(ctx context.Context, ident *model.UserIdentity) error {
	args := m.Called(ctx, ident)
	return args.Error(0)
}

// mockAuthRepo mocks the auth repo for testing.
type mockAuthRepo struct {
	mock.Mock
}

func (m *mockAuthRepo) StoreRefreshToken(ctx context.Context, token, userID, accessJTI string, ttl time.Duration) error {
	args := m.Called(ctx, token, userID, accessJTI, ttl)
	return args.Error(0)
}

func (m *mockAuthRepo) GetRefreshTokenUserID(ctx context.Context, token string) (string, error) {
	args := m.Called(ctx, token)
	return args.String(0), args.Error(1)
}

func (m *mockAuthRepo) GetRefreshTokenMeta(ctx context.Context, token string) (string, string, error) {
	args := m.Called(ctx, token)
	return args.String(0), args.String(1), args.Error(2)
}

func (m *mockAuthRepo) DeleteRefreshToken(ctx context.Context, token string) error {
	args := m.Called(ctx, token)
	return args.Error(0)
}

func (m *mockAuthRepo) DeleteRefreshTokensByUser(ctx context.Context, userID string) error {
	args := m.Called(ctx, userID)
	return args.Error(0)
}

func (m *mockAuthRepo) DeleteRefreshTokensByJTI(ctx context.Context, userID, jti string) error {
	args := m.Called(ctx, userID, jti)
	return args.Error(0)
}

func (m *mockAuthRepo) BlacklistToken(ctx context.Context, tokenID string, ttl time.Duration) error {
	args := m.Called(ctx, tokenID, ttl)
	return args.Error(0)
}

func (m *mockAuthRepo) IsBlacklisted(ctx context.Context, tokenID string) (bool, error) {
	args := m.Called(ctx, tokenID)
	return args.Bool(0), args.Error(1)
}

func (m *mockAuthRepo) IncrLoginAttempts(ctx context.Context, username string) (int64, error) {
	args := m.Called(ctx, username)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockAuthRepo) GetLoginAttempts(ctx context.Context, username string) (int64, error) {
	args := m.Called(ctx, username)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockAuthRepo) ResetLoginAttempts(ctx context.Context, username string) error {
	args := m.Called(ctx, username)
	return args.Error(0)
}

func (m *mockAuthRepo) SetLockout(ctx context.Context, username string, duration time.Duration) error {
	args := m.Called(ctx, username, duration)
	return args.Error(0)
}

func (m *mockAuthRepo) IsLockedOut(ctx context.Context, username string) (bool, error) {
	args := m.Called(ctx, username)
	return args.Bool(0), args.Error(1)
}

func (m *mockAuthRepo) GetLockoutTTL(ctx context.Context, username string) (time.Duration, error) {
	args := m.Called(ctx, username)
	return args.Get(0).(time.Duration), args.Error(1)
}

func (m *mockAuthRepo) StoreSession(ctx context.Context, userID, tokenID, ip, userAgent string, ttl time.Duration) error {
	args := m.Called(ctx, userID, tokenID, ip, userAgent, ttl)
	return args.Error(0)
}

func (m *mockAuthRepo) DeleteSession(ctx context.Context, tokenID string) error {
	args := m.Called(ctx, tokenID)
	return args.Error(0)
}

func (m *mockAuthRepo) GetSession(ctx context.Context, tokenID string) (*authmodel.Session, error) {
	args := m.Called(ctx, tokenID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authmodel.Session), args.Error(1)
}

func (m *mockAuthRepo) ListSessions(ctx context.Context) ([]authmodel.Session, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]authmodel.Session), args.Error(1)
}

func (m *mockAuthRepo) ListSessionsByUser(ctx context.Context, userID string) ([]authmodel.Session, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]authmodel.Session), args.Error(1)
}

func (m *mockAuthRepo) GenerateRefreshToken() string {
	return "test-refresh-token-uuid"
}

// mockPermCache mocks the permission cache service.
type mockPermCache struct {
	mock.Mock
}

func (m *mockPermCache) GetUserPermissions(ctx context.Context, userID uuid.UUID) ([]string, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]string), args.Error(1)
}

func (m *mockPermCache) InvalidateUserPermissions(ctx context.Context, userID uuid.UUID) error {
	args := m.Called(ctx, userID)
	return args.Error(0)
}

func (m *mockPermCache) InvalidateRolePermissions(ctx context.Context, roleID uuid.UUID) error {
	args := m.Called(ctx, roleID)
	return args.Error(0)
}

func (m *mockPermCache) IsSuperAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, userID)
	return args.Bool(0), args.Error(1)
}

func (m *mockPermCache) GetUserPermissionsAndSuperAdmin(ctx context.Context, userID uuid.UUID) ([]string, bool, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]string), args.Bool(1), args.Error(2)
}

func (m *mockPermCache) GetUserRoleCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]string), args.Error(1)
}

// setup creates a test service with mocks
func setupTestService() (*authService, *mockUserRepo, *mockAuthRepo, *mockPermCache) {
	jwtConfig := &config.JWTConfig{
		Secret:          "test-secret-key-for-testing-only",
		AccessTokenExp:  7200,
		RefreshTokenExp: 604800,
		Issuer:          "starbyte-test",
	}
	userRepo := &mockUserRepo{}
	authRepo := &mockAuthRepo{}
	permCache := &mockPermCache{}
	svc := &authService{
		authRepo:     authRepo,
		userRepo:     userRepo,
		jwtConfig:    jwtConfig,
		permCacheSvc: permCache,
	}
	_ = zap.NewNop() // suppress unused import
	return svc, userRepo, authRepo, permCache
}

// hashPasswordForTest creates a password hash for test users
func hashPasswordForTest(password string) string {
	hash, _ := utils.HashPassword(password)
	return hash
}

func TestLogin_Success(t *testing.T) {
	svc, userRepo, authRepo, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       0,
	}

	authRepo.On("IsLockedOut", ctx, "testuser").Return(false, nil)
	userRepo.On("GetByUsername", ctx, "testuser").Return(user, nil)
	authRepo.On("ResetLoginAttempts", ctx, "testuser").Return(nil)
	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).Return([]string{"user:read"}, false, nil)
	permCache.On("GetUserRoleCodes", ctx, userID).Return([]string{"user"}, nil)
	authRepo.On("StoreRefreshToken", ctx, mock.Anything, userID.String(), mock.Anything, mock.Anything).Return(nil)
	authRepo.On("StoreSession", ctx, userID.String(), mock.Anything, "127.0.0.1", mock.Anything, mock.Anything).Return(nil)
	userRepo.On("UpdateLastLogin", ctx, userID, "127.0.0.1").Return(nil)

	result, err := svc.Login(ctx, &dto.LoginRequest{
		Username: "testuser",
		Password: "password123",
	}, "127.0.0.1", "test-agent")

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.NotEmpty(t, result.AccessToken)
	assert.NotEmpty(t, result.RefreshToken)
	assert.Equal(t, int64(7200), result.ExpiresIn)
	assert.NotNil(t, result.User)
	assert.Equal(t, "testuser", result.User.Username)
	assert.Equal(t, []string{"announcement:read"}, result.User.Permissions)
	assert.Equal(t, []string{"user"}, result.User.Roles)
}

func TestLogin_EmailUnverified(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	svc.activator = activation.New(nil, nil, "")
	ctx := context.Background()
	userID := uuid.New()
	user := &model.User{
		ID:           userID,
		Username:     "pending",
		PasswordHash: hashPasswordForTest("password123"),
		Email:        "pending@example.test",
		Status:       0,
	}
	authRepo.On("IsLockedOut", ctx, "pending").Return(false, nil)
	userRepo.On("GetByUsername", ctx, "pending").Return(user, nil)
	authRepo.On("ResetLoginAttempts", ctx, "pending").Return(nil)

	result, err := svc.Login(ctx, &dto.LoginRequest{Username: "pending", Password: "password123"}, "127.0.0.1", "ua")
	assert.Nil(t, result)
	requireAppCode(t, err, response.CodeEmailUnverified)
}

func TestVerifyEmailAndResendWithoutActivator(t *testing.T) {
	svc, _, _, _ := setupTestService()
	err := svc.VerifyEmail(context.Background(), "token")
	requireAppCode(t, err, response.CodeNotificationEmailFail)
	err = svc.ResendVerification(context.Background(), "user@example.test", "")
	requireAppCode(t, err, response.CodeNotificationEmailFail)
}

func requireAppCode(t *testing.T, err error, code int) {
	t.Helper()
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, code, appErr.Code)
}

func TestLogin_UserNotFound(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	ctx := context.Background()

	authRepo.On("IsLockedOut", ctx, "nonexistent").Return(false, nil)
	userRepo.On("GetByUsername", ctx, "nonexistent").Return((*model.User)(nil), nil)
	authRepo.On("IncrLoginAttempts", ctx, "nonexistent").Return(int64(1), nil)

	result, err := svc.Login(ctx, &dto.LoginRequest{
		Username: "nonexistent",
		Password: "password123",
	}, "127.0.0.1", "test-agent")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeInvalidCredentials, appErr.Code)
}

func TestLogin_WrongPassword(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("correctpass123"),
		Status:       0,
	}

	authRepo.On("IsLockedOut", ctx, "testuser").Return(false, nil)
	userRepo.On("GetByUsername", ctx, "testuser").Return(user, nil)
	authRepo.On("IncrLoginAttempts", ctx, "testuser").Return(int64(1), nil)

	result, err := svc.Login(ctx, &dto.LoginRequest{
		Username: "testuser",
		Password: "wrongpassword",
	}, "127.0.0.1", "test-agent")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeInvalidCredentials, appErr.Code)
}

func TestLogin_DisabledUser(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "disabled",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       1, // disabled
	}

	authRepo.On("IsLockedOut", ctx, "disabled").Return(false, nil)
	userRepo.On("GetByUsername", ctx, "disabled").Return(user, nil)

	result, err := svc.Login(ctx, &dto.LoginRequest{
		Username: "disabled",
		Password: "password123",
	}, "127.0.0.1", "test-agent")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeUserDisabled, appErr.Code)
}

func TestLogin_LockedOutUser(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	authRepo.On("IsLockedOut", ctx, "lockeduser").Return(true, nil)
	authRepo.On("GetLockoutTTL", ctx, "lockeduser").Return(10*time.Minute, nil)

	result, err := svc.Login(ctx, &dto.LoginRequest{
		Username: "lockeduser",
		Password: "password123",
	}, "127.0.0.1", "test-agent")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeAccountLocked, appErr.Code)
}

func TestLogin_LockoutTriggeredAfter5Attempts(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	ctx := context.Background()

	// Simulate 5th failed attempt
	authRepo.On("IsLockedOut", ctx, "testuser").Return(false, nil)
	userRepo.On("GetByUsername", ctx, "testuser").Return((*model.User)(nil), nil)
	authRepo.On("IncrLoginAttempts", ctx, "testuser").Return(int64(5), nil)
	authRepo.On("SetLockout", ctx, "testuser", mock.Anything).Return(nil)

	_, err := svc.Login(ctx, &dto.LoginRequest{
		Username: "testuser",
		Password: "wrongpassword",
	}, "127.0.0.1", "test-agent")

	assert.Error(t, err)
	authRepo.AssertCalled(t, "SetLockout", ctx, "testuser", mock.Anything)
}

func TestRefreshToken_Success(t *testing.T) {
	svc, userRepo, authRepo, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       0,
	}

	authRepo.On("GetRefreshTokenMeta", ctx, "valid-refresh-token").Return(userID.String(), "old-jti", nil)
	authRepo.On("DeleteRefreshToken", ctx, "valid-refresh-token").Return(nil)
	authRepo.On("BlacklistToken", ctx, "old-jti", mock.Anything).Return(nil)
	authRepo.On("DeleteSession", ctx, "old-jti").Return(nil)
	userRepo.On("GetByID", ctx, userID).Return(user, nil)
	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).Return([]string{"user:read"}, false, nil)
	permCache.On("GetUserRoleCodes", ctx, userID).Return([]string{"user"}, nil)
	authRepo.On("StoreRefreshToken", ctx, mock.Anything, userID.String(), mock.Anything, mock.Anything).Return(nil)
	authRepo.On("StoreSession", ctx, userID.String(), mock.Anything, "127.0.0.1", "test-agent", mock.Anything).Return(nil)

	result, err := svc.RefreshToken(ctx, &dto.RefreshTokenRequest{
		RefreshToken: "valid-refresh-token",
	}, "127.0.0.1", "test-agent")

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.NotEmpty(t, result.AccessToken)
	assert.NotEmpty(t, result.RefreshToken)
	assert.Equal(t, int64(7200), result.ExpiresIn)
	// Verify old token was deleted (rotation)
	authRepo.AssertCalled(t, "DeleteRefreshToken", ctx, "valid-refresh-token")
	// Verify new token is different
	assert.NotEqual(t, "valid-refresh-token", result.RefreshToken)
}

func TestRefreshToken_InvalidToken(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	// Redis returns nil for invalid token
	authRepo.On("GetRefreshTokenMeta", ctx, "invalid-token").Return("", "", errors.New("redis: nil"))

	result, err := svc.RefreshToken(ctx, &dto.RefreshTokenRequest{
		RefreshToken: "invalid-token",
	}, "127.0.0.1", "test-agent")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeRefreshTokenInvalid, appErr.Code)
}

func TestRefreshToken_UserDisabled(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       1, // disabled
	}

	authRepo.On("GetRefreshTokenMeta", ctx, "valid-refresh-token").Return(userID.String(), "", nil)
	authRepo.On("DeleteRefreshToken", ctx, "valid-refresh-token").Return(nil)
	userRepo.On("GetByID", ctx, userID).Return(user, nil)

	result, err := svc.RefreshToken(ctx, &dto.RefreshTokenRequest{
		RefreshToken: "valid-refresh-token",
	}, "127.0.0.1", "test-agent")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeUserDisabled, appErr.Code)
}

func TestLogout_Success(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	authRepo.On("BlacklistToken", ctx, "token-jti-123", mock.Anything).Return(nil)
	authRepo.On("DeleteRefreshToken", ctx, "refresh-token-123").Return(nil)
	authRepo.On("DeleteSession", ctx, "token-jti-123").Return(nil)

	err := svc.Logout(ctx, "user-123", "token-jti-123", "refresh-token-123")
	assert.NoError(t, err)

	authRepo.AssertCalled(t, "BlacklistToken", ctx, "token-jti-123", mock.Anything)
	authRepo.AssertCalled(t, "DeleteRefreshToken", ctx, "refresh-token-123")
	authRepo.AssertCalled(t, "DeleteSession", ctx, "token-jti-123")
}

func TestChangePassword_Success(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("oldpass123"),
		Status:       0,
	}

	userRepo.On("GetByID", ctx, userID).Return(user, nil)
	userRepo.On("Update", ctx, mock.Anything, mock.Anything).Return(nil)
	// 改密成功后应吊销全部在线会话与 refresh token（此处用户无在线会话）。
	authRepo.On("ListSessionsByUser", ctx, userID.String()).Return([]authmodel.Session{}, nil)
	authRepo.On("DeleteRefreshTokensByUser", ctx, userID.String()).Return(nil)

	err := svc.ChangePassword(ctx, userID.String(), &dto.ChangePasswordRequest{
		OldPassword: "oldpass123",
		NewPassword: "newpass456",
	})

	assert.NoError(t, err)
	// 验证确实触发了会话吊销
	authRepo.AssertCalled(t, "ListSessionsByUser", ctx, userID.String())
	authRepo.AssertCalled(t, "DeleteRefreshTokensByUser", ctx, userID.String())
}

func TestChangePassword_RevokesActiveSessions(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("oldpass123"),
		Status:       0,
	}

	userRepo.On("GetByID", ctx, userID).Return(user, nil)
	userRepo.On("Update", ctx, mock.Anything, mock.Anything).Return(nil)
	// 模拟该用户有一个在线会话
	authRepo.On("ListSessionsByUser", ctx, userID.String()).Return([]authmodel.Session{
		{TokenID: "jti-active-1", ExpiresAt: time.Now().Add(time.Hour)},
	}, nil)
	authRepo.On("BlacklistToken", ctx, "jti-active-1", mock.Anything).Return(nil)
	authRepo.On("DeleteSession", ctx, "jti-active-1").Return(nil)
	authRepo.On("DeleteRefreshTokensByUser", ctx, userID.String()).Return(nil)

	err := svc.ChangePassword(ctx, userID.String(), &dto.ChangePasswordRequest{
		OldPassword: "oldpass123",
		NewPassword: "newpass456",
	})

	assert.NoError(t, err)
	authRepo.AssertCalled(t, "BlacklistToken", ctx, "jti-active-1", mock.Anything)
	authRepo.AssertCalled(t, "DeleteSession", ctx, "jti-active-1")
	authRepo.AssertCalled(t, "DeleteRefreshTokensByUser", ctx, userID.String())
}

func TestChangePassword_WeakPassword(t *testing.T) {
	svc, _, _, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	err := svc.ChangePassword(ctx, userID.String(), &dto.ChangePasswordRequest{
		OldPassword: "oldpass123",
		NewPassword: "short",
	})

	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodePasswordTooWeak, appErr.Code)
}

func TestChangePassword_WrongOldPassword(t *testing.T) {
	svc, userRepo, _, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("correctpass123"),
		Status:       0,
	}

	userRepo.On("GetByID", ctx, userID).Return(user, nil)

	err := svc.ChangePassword(ctx, userID.String(), &dto.ChangePasswordRequest{
		OldPassword: "wrongoldpass",
		NewPassword: "newpass456",
	})

	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeOldPasswordWrong, appErr.Code)
}

func TestGetCurrentUser_Success(t *testing.T) {
	svc, userRepo, _, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		RealName:     "Test User",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       0,
	}

	userRepo.On("GetByID", ctx, userID).Return(user, nil)
	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).Return([]string{"user:read", "user:write"}, false, nil)
	permCache.On("GetUserRoleCodes", ctx, userID).Return([]string{"user"}, nil)

	result, err := svc.GetCurrentUser(ctx, userID.String())

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "testuser", result.Username)
	assert.Equal(t, "Test User", result.RealName)
	assert.Equal(t, []string{"announcement:read"}, result.Permissions)
	assert.Equal(t, []string{"user"}, result.Roles)
}

func TestGetCurrentUser_UserNotFound(t *testing.T) {
	svc, userRepo, _, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	userRepo.On("GetByID", ctx, userID).Return((*model.User)(nil), nil)

	result, err := svc.GetCurrentUser(ctx, userID.String())

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeUserNotFound, appErr.Code)
}

func TestGetCurrentUser_SuperAdmin(t *testing.T) {
	svc, userRepo, _, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "admin",
		RealName:     "Admin",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       0,
	}

	userRepo.On("GetByID", ctx, userID).Return(user, nil)
	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).Return([]string{}, true, nil)

	result, err := svc.GetCurrentUser(ctx, userID.String())

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, []string{"*"}, result.Permissions)
	assert.Equal(t, []string{"super_admin"}, result.Roles)
}

// ========== Edge case tests ==========

func TestChangePassword_UserNotFound(t *testing.T) {
	svc, userRepo, _, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	userRepo.On("GetByID", ctx, userID).Return((*model.User)(nil), nil)

	err := svc.ChangePassword(ctx, userID.String(), &dto.ChangePasswordRequest{
		OldPassword: "oldpass123",
		NewPassword: "newpass456",
	})

	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeUserNotFound, appErr.Code)
}

func TestChangePassword_InvalidUUID(t *testing.T) {
	svc, _, _, _ := setupTestService()
	ctx := context.Background()

	err := svc.ChangePassword(ctx, "not-a-uuid", &dto.ChangePasswordRequest{
		OldPassword: "oldpass123",
		NewPassword: "newpass456",
	})

	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeTokenInvalid, appErr.Code)
}

func TestGetCurrentUser_InvalidUUID(t *testing.T) {
	svc, _, _, _ := setupTestService()
	ctx := context.Background()

	result, err := svc.GetCurrentUser(ctx, "not-a-uuid")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeTokenInvalid, appErr.Code)
}

func TestRefreshToken_UserNotFound(t *testing.T) {
	svc, userRepo, authRepo, _ := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	authRepo.On("GetRefreshTokenMeta", ctx, "valid-refresh-token").Return(userID.String(), "", nil)
	authRepo.On("DeleteRefreshToken", ctx, "valid-refresh-token").Return(nil)
	userRepo.On("GetByID", ctx, userID).Return((*model.User)(nil), nil)

	result, err := svc.RefreshToken(ctx, &dto.RefreshTokenRequest{
		RefreshToken: "valid-refresh-token",
	}, "127.0.0.1", "test-agent")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeUserNotFound, appErr.Code)
}

func TestRefreshToken_InvalidUserID(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	authRepo.On("GetRefreshTokenMeta", ctx, "valid-refresh-token").Return("not-a-uuid", "", nil)
	authRepo.On("DeleteRefreshToken", ctx, "valid-refresh-token").Return(nil)

	result, err := svc.RefreshToken(ctx, &dto.RefreshTokenRequest{
		RefreshToken: "valid-refresh-token",
	}, "127.0.0.1", "test-agent")

	assert.Nil(t, result)
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, response.CodeTokenInvalid, appErr.Code)
}

func TestLogout_WithEmptyTokens(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	// Neither tokenID nor refreshToken is provided
	err := svc.Logout(ctx, "user-123", "", "")
	assert.NoError(t, err)

	// Verify that no Redis operations were called
	authRepo.AssertNotCalled(t, "BlacklistToken")
	authRepo.AssertNotCalled(t, "DeleteRefreshToken")
	authRepo.AssertNotCalled(t, "DeleteSession")
}

func TestLogout_OnlyAccessToken(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	authRepo.On("BlacklistToken", ctx, "token-jti-456", mock.Anything).Return(nil)
	authRepo.On("DeleteSession", ctx, "token-jti-456").Return(nil)

	err := svc.Logout(ctx, "user-123", "token-jti-456", "")
	assert.NoError(t, err)

	authRepo.AssertCalled(t, "BlacklistToken", ctx, "token-jti-456", mock.Anything)
	authRepo.AssertCalled(t, "DeleteSession", ctx, "token-jti-456")
	authRepo.AssertNotCalled(t, "DeleteRefreshToken")
}

func TestLogout_BlacklistFailure_ReturnsError(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	authRepo.On("BlacklistToken", ctx, "token-jti-err", mock.Anything).Return(errors.New("redis unavailable"))
	authRepo.On("DeleteRefreshToken", ctx, "refresh-token-err").Return(nil)
	authRepo.On("DeleteSession", ctx, "token-jti-err").Return(nil)

	err := svc.Logout(ctx, "user-123", "token-jti-err", "refresh-token-err")

	requireAppCode(t, err, response.CodeInternalError)
	// 关键步骤失败后仍尽力清理其余凭据，避免残留可用的 refresh token
	authRepo.AssertCalled(t, "DeleteRefreshToken", ctx, "refresh-token-err")
	authRepo.AssertCalled(t, "DeleteSession", ctx, "token-jti-err")
}

func TestLogout_DeleteRefreshTokenFailure_ReturnsError(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	authRepo.On("BlacklistToken", ctx, "token-jti-ok", mock.Anything).Return(nil)
	authRepo.On("DeleteRefreshToken", ctx, "refresh-token-err").Return(errors.New("redis unavailable"))
	authRepo.On("DeleteSession", ctx, "token-jti-ok").Return(nil)

	err := svc.Logout(ctx, "user-123", "token-jti-ok", "refresh-token-err")

	requireAppCode(t, err, response.CodeInternalError)
}

func TestLogout_DeleteSessionFailure_NonCritical(t *testing.T) {
	svc, _, authRepo, _ := setupTestService()
	ctx := context.Background()

	authRepo.On("BlacklistToken", ctx, "token-jti-ok", mock.Anything).Return(nil)
	authRepo.On("DeleteRefreshToken", ctx, "refresh-token-ok").Return(nil)
	authRepo.On("DeleteSession", ctx, "token-jti-ok").Return(errors.New("redis unavailable"))

	// 会话元数据删除非关键：access/refresh 均已吊销，登出仍视为成功
	assert.NoError(t, svc.Logout(ctx, "user-123", "token-jti-ok", "refresh-token-ok"))
}

func TestGetUserRolesAndPermissions_CacheErrorFailClosed(t *testing.T) {
	svc, _, _, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	// Even if the cache also claims isSuperAdmin=true, an error must not grant "*".
	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).
		Return([]string{"user:read"}, true, errors.New("perm cache unavailable"))

	roles, permissions, err := svc.getUserRolesAndPermissions(ctx, userID)

	assert.Error(t, err)
	assert.NotContains(t, permissions, "*")
	assert.NotContains(t, roles, "super_admin")
	assert.Empty(t, permissions)
	assert.Empty(t, roles)
}

func TestGetUserRolesAndPermissions_SuperAdminOnlyWhenNoError(t *testing.T) {
	svc, _, _, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).
		Return([]string{}, true, nil)

	roles, permissions, err := svc.getUserRolesAndPermissions(ctx, userID)

	assert.NoError(t, err)
	assert.Equal(t, []string{"super_admin"}, roles)
	assert.Equal(t, []string{"*"}, permissions)
}

func TestGetCurrentUser_PermCacheError_FailClosed(t *testing.T) {
	svc, userRepo, _, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       0,
	}

	userRepo.On("GetByID", ctx, userID).Return(user, nil)
	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).
		Return([]string{}, false, errors.New("redis down"))

	result, err := svc.GetCurrentUser(ctx, userID.String())

	assert.Error(t, err)
	assert.Nil(t, result)
	if result != nil {
		assert.NotContains(t, result.Permissions, "*")
	}
}

func TestLogin_PermCacheError_FailClosed(t *testing.T) {
	svc, userRepo, authRepo, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "testuser",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       0,
	}

	authRepo.On("IsLockedOut", ctx, "testuser").Return(false, nil)
	userRepo.On("GetByUsername", ctx, "testuser").Return(user, nil)
	authRepo.On("ResetLoginAttempts", ctx, "testuser").Return(nil)
	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).
		Return([]string{}, true, errors.New("perm cache error"))

	result, err := svc.Login(ctx, &dto.LoginRequest{
		Username: "testuser",
		Password: "password123",
	}, "127.0.0.1", "test-agent")

	assert.Error(t, err)
	assert.Nil(t, result)
	if result != nil {
		assert.NotContains(t, result.User.Permissions, "*")
	}
}

func TestLogin_SuperAdminRoles(t *testing.T) {
	svc, userRepo, authRepo, permCache := setupTestService()
	ctx := context.Background()
	userID := uuid.New()

	user := &model.User{
		ID:           userID,
		Username:     "admin",
		PasswordHash: hashPasswordForTest("password123"),
		Status:       0,
	}

	authRepo.On("IsLockedOut", ctx, "admin").Return(false, nil)
	userRepo.On("GetByUsername", ctx, "admin").Return(user, nil)
	authRepo.On("ResetLoginAttempts", ctx, "admin").Return(nil)
	// Super admin: isSuperAdmin=true, so GetUserRoleCodes is NOT called
	permCache.On("GetUserPermissionsAndSuperAdmin", ctx, userID).Return([]string{}, true, nil)
	authRepo.On("StoreRefreshToken", ctx, mock.Anything, userID.String(), mock.Anything, mock.Anything).Return(nil)
	authRepo.On("StoreSession", ctx, userID.String(), mock.Anything, "127.0.0.1", mock.Anything, mock.Anything).Return(nil)
	userRepo.On("UpdateLastLogin", ctx, userID, "127.0.0.1").Return(nil)

	result, err := svc.Login(ctx, &dto.LoginRequest{
		Username: "admin",
		Password: "password123",
	}, "127.0.0.1", "test-agent")

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, []string{"super_admin"}, result.User.Roles)
	assert.Equal(t, []string{"*"}, result.User.Permissions)
}

func (m *mockUserRepo) UpdateProfile(ctx context.Context, id uuid.UUID, changes map[string]interface{}) error {
	return m.Called(ctx, id, changes).Error(0)
}
