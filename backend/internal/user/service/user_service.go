package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	rbacmodel "github.com/Yogdunana/StarByte/backend/internal/rbac/model"
	"github.com/Yogdunana/StarByte/backend/internal/user/activation"
	"github.com/Yogdunana/StarByte/backend/internal/user/dto"
	"github.com/Yogdunana/StarByte/backend/internal/user/model"
	"github.com/Yogdunana/StarByte/backend/internal/user/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/Yogdunana/StarByte/backend/pkg/logger"
	"github.com/Yogdunana/StarByte/backend/pkg/phone"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/Yogdunana/StarByte/backend/pkg/utils"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// SessionRevoker 窄接口：改密后吊销会话所需的最小能力。
// 用接口隔离，避免 user 包直接依赖 auth 包的具体类型（防止循环依赖）。
// auth 包的 AuthService 已实现该方法，可作为吊销器注入。
type SessionRevoker interface {
	RevokeAllUserSessions(ctx context.Context, userID string) error
}

// UserService 用户服务接口
type UserService interface {
	// 认证相关
	Register(ctx context.Context, req *dto.RegisterRequest, publicOrigin string) (*model.User, error)
	ChangePassword(ctx context.Context, userID string, req *dto.ChangePasswordRequest) error

	// 用户管理
	GetByID(ctx context.Context, id uuid.UUID) (*dto.UserInfoResponse, error)
	GetCurrentUser(ctx context.Context, userID string) (*dto.UserInfoResponse, error)
	List(ctx context.Context, req *dto.ListUserRequest) ([]dto.UserListResponse, int64, error)
	Create(ctx context.Context, req *dto.CreateUserRequest) (*dto.UserInfoResponse, error)
	Update(ctx context.Context, id uuid.UUID, req *dto.UpdateUserRequest) (*dto.UserInfoResponse, error)
	// GetByIDScoped / UpdateScoped 在数据权限范围内读取/更新用户；scope 为 nil 时等同无限制。
	GetByIDScoped(ctx context.Context, viewer, id uuid.UUID, scope *rbacmodel.DataScopeCondition) (*dto.UserInfoResponse, error)
	UpdateScoped(ctx context.Context, viewer, id uuid.UUID, req *dto.UpdateUserRequest, scope *rbacmodel.DataScopeCondition) (*dto.UserInfoResponse, error)
	Delete(ctx context.Context, id uuid.UUID) error
	UpdateProfile(ctx context.Context, userID string, req *dto.UpdateProfileRequest) error
}

type userService struct {
	db        *gorm.DB
	userRepo  repo.UserRepo
	jwtConfig *config.JWTConfig
	activator *activation.Service
	revoker   SessionRevoker
}

// NewUserService 创建用户服务。activator 可为 nil（测试或不发信）。
// revoker 可为 nil（测试或不需改密吊销会话的场景）；为 nil 时 ChangePassword 改密成功后
// 跳过会话吊销（降级：保留旧会话有效，需在报告中说明该降级）。
func NewUserService(db *gorm.DB, userRepo repo.UserRepo, jwtConfig *config.JWTConfig, activator *activation.Service, revoker SessionRevoker) UserService {
	return &userService{
		db:        db,
		userRepo:  userRepo,
		jwtConfig: jwtConfig,
		activator: activator,
		revoker:   revoker,
	}
}

// ========== 认证相关 ==========

func (s *userService) Register(ctx context.Context, req *dto.RegisterRequest, publicOrigin string) (*model.User, error) {
	if strings.TrimSpace(req.Email) == "" {
		return nil, response.NewError(response.CodeBadRequest, "注册需要有效邮箱")
	}
	if req.Gender != 1 && req.Gender != 2 {
		return nil, response.NewError(response.CodeBadRequest, "请选择性别")
	}
	// 检查用户名是否已存在
	existing, err := s.userRepo.GetByUsername(ctx, req.Username)
	if err != nil {
		return nil, fmt.Errorf("check username: %w", err)
	}
	if existing != nil {
		return nil, response.NewError(2001, "用户名已存在")
	}

	// 密码加密
	passwordHash, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &model.User{
		ID:           uuid.New(),
		Username:     req.Username,
		PasswordHash: passwordHash,
		RealName:     req.RealName,
		Email:        req.Email,
		Phone:        req.Phone,
		Gender:       req.Gender,
		Status:       0,
	}

	// Registration grants the non-member User role in the same transaction.
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := s.userRepo.Create(ctx, tx, user); err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		var role rbacmodel.Role
		if err := tx.WithContext(ctx).Where("code = ? AND status = 0", "user").First(&role).Error; err != nil {
			return fmt.Errorf("registration role unavailable: %w", err)
		}
		return tx.WithContext(ctx).Create(&rbacmodel.UserRole{ID: uuid.New(), UserID: user.ID, RoleID: role.ID}).Error
	})

	if err != nil {
		return nil, err
	}

	if s.activator != nil {
		if err := s.activator.Start(ctx, user, publicOrigin); err != nil {
			_ = s.userRepo.HardDelete(ctx, user.ID)
			return nil, err
		}
	}

	return user, nil
}

func (s *userService) ChangePassword(ctx context.Context, userID string, req *dto.ChangePasswordRequest) error {
	uid, err := parseRequiredUUID(userID, "用户ID")
	if err != nil {
		return err
	}
	user, err := s.userRepo.GetByID(ctx, uid)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return response.NewError(response.CodeNotFound, "用户不存在")
	}

	// 校验旧密码
	if !utils.CheckPassword(req.OldPassword, user.PasswordHash) {
		return response.NewError(2009, "原密码错误")
	}

	// 加密新密码
	newHash, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	user.PasswordHash = newHash
	if err := s.userRepo.Update(ctx, nil, user); err != nil {
		return err
	}

	// 改密成功后立即吊销该用户全部在线会话与 refresh token，防止账号被盗后
	// 攻击者凭借旧 refresh token 续期（最长 7 天）继续访问。
	// 与 auth_service.go 的 ChangePassword 保持一致：刻意**不**把吊销失败上报给
	// 调用方（密码已改成功，报错会让用户重试一个已生效的操作而无法用新密码登录），
	// 但吊销失败属安全相关降级（旧 access token 在剩余 TTL 内仍可用），必须记
	// Error 级别日志以便运维告警，不得只记 Warn 或静默吞掉。
	if s.revoker != nil {
		if err := s.revoker.RevokeAllUserSessions(ctx, userID); err != nil {
			logger.Error("change password: sessions were NOT revoked, old tokens remain valid until expiry",
				zap.String("user_id", userID), zap.Error(err))
		}
	}
	return nil
}

// ========== 用户管理 ==========

func (s *userService) GetByID(ctx context.Context, id uuid.UUID) (*dto.UserInfoResponse, error) {
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return nil, response.NewError(response.CodeNotFound, "用户不存在")
	}

	return &dto.UserInfoResponse{
		ID:        user.ID.String(),
		Username:  user.Username,
		RealName:  user.RealName,
		AvatarURL: user.AvatarURL,
		Email:     user.Email,
		Phone:     user.Phone,
		Gender:    user.Gender,
		Status:    user.Status,
		CreatedAt: user.CreatedAt.Format(time.RFC3339),
	}, nil
}

func (s *userService) GetCurrentUser(ctx context.Context, userID string) (*dto.UserInfoResponse, error) {
	uid, err := parseRequiredUUID(userID, "用户ID")
	if err != nil {
		return nil, err
	}
	return s.GetByID(ctx, uid)
}

func (s *userService) List(ctx context.Context, req *dto.ListUserRequest) ([]dto.UserListResponse, int64, error) {
	var deptID uuid.UUID
	if req.DepartmentID != "" {
		parsed, err := parseRequiredUUID(req.DepartmentID, "部门ID")
		if err != nil {
			return nil, 0, err
		}
		deptID = parsed
	}

	users, total, err := s.userRepo.List(ctx, req.Page, req.PageSize, req.Keyword, req.Status, deptID)
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}

	result := make([]dto.UserListResponse, 0, len(users))
	for _, user := range users {
		item := dto.UserListResponse{
			ID:          user.ID.String(),
			Username:    user.Username,
			RealName:    user.RealName,
			AvatarURL:   user.AvatarURL,
			Email:       user.Email,
			Phone:       user.Phone,
			Gender:      user.Gender,
			Status:      user.Status,
			LastLoginAt: formatTimePtr(user.LastLoginAt),
			CreatedAt:   user.CreatedAt.Format(time.RFC3339),
		}
		if user.DepartmentID != nil {
			item.DepartmentID = user.DepartmentID.String()
		}
		if user.PositionID != nil {
			item.PositionID = user.PositionID.String()
		}
		result = append(result, item)
	}

	return result, total, nil
}

func (s *userService) Create(ctx context.Context, req *dto.CreateUserRequest) (*dto.UserInfoResponse, error) {
	// 检查用户名
	existing, err := s.userRepo.GetByUsername(ctx, req.Username)
	if err != nil {
		return nil, fmt.Errorf("check username: %w", err)
	}
	if existing != nil {
		return nil, response.NewError(2001, "用户名已存在")
	}

	passwordHash, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &model.User{
		ID:              uuid.New(),
		Username:        req.Username,
		PasswordHash:    passwordHash,
		RealName:        req.RealName,
		Email:           req.Email,
		Phone:           req.Phone,
		EmailVerifiedAt: timePtr(time.Now()),
	}
	if req.Gender != nil {
		user.Gender = *req.Gender
	}
	deptID, err := parseOptionalUUID(req.DepartmentID, "部门ID")
	if err != nil {
		return nil, err
	}
	user.DepartmentID = deptID
	posID, err := parseOptionalUUID(req.PositionID, "职位ID")
	if err != nil {
		return nil, err
	}
	user.PositionID = posID

	err = s.userRepo.Create(ctx, nil, user)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}

	return s.GetByID(ctx, user.ID)
}

func (s *userService) Update(ctx context.Context, id uuid.UUID, req *dto.UpdateUserRequest) (*dto.UserInfoResponse, error) {
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return nil, response.NewError(response.CodeNotFound, "用户不存在")
	}

	if req.RealName != "" {
		user.RealName = req.RealName
	}
	if req.Email != "" {
		user.Email = req.Email
	}
	if req.Phone != "" {
		user.Phone = req.Phone
	}
	if req.Gender != nil {
		user.Gender = *req.Gender
	}
	if req.Status != nil {
		user.Status = *req.Status
	}
	deptID, parseErr := parseOptionalUUID(req.DepartmentID, "部门ID")
	if parseErr != nil {
		return nil, parseErr
	}
	if deptID != nil {
		user.DepartmentID = deptID
	}
	posID, parseErr := parseOptionalUUID(req.PositionID, "职位ID")
	if parseErr != nil {
		return nil, parseErr
	}
	if posID != nil {
		user.PositionID = posID
	}

	err = s.userRepo.Update(ctx, nil, user)
	if err != nil {
		return nil, fmt.Errorf("update user: %w", err)
	}

	return s.GetByID(ctx, id)
}

// GetByIDScoped 在数据权限范围内读取用户详情。
func (s *userService) GetByIDScoped(ctx context.Context, viewer, id uuid.UUID, scope *rbacmodel.DataScopeCondition) (*dto.UserInfoResponse, error) {
	if err := s.ensureUserInScope(ctx, viewer, id, scope); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, id)
}

// UpdateScoped 在数据权限范围内更新用户。
func (s *userService) UpdateScoped(ctx context.Context, viewer, id uuid.UUID, req *dto.UpdateUserRequest, scope *rbacmodel.DataScopeCondition) (*dto.UserInfoResponse, error) {
	if err := s.ensureUserInScope(ctx, viewer, id, scope); err != nil {
		return nil, err
	}
	return s.Update(ctx, id, req)
}

// ensureUserInScope 校验目标用户是否落在当前操作人的数据权限范围内。
func (s *userService) ensureUserInScope(ctx context.Context, viewer, id uuid.UUID, scope *rbacmodel.DataScopeCondition) error {
	if scope == nil || scope.IsEmpty() {
		return nil
	}
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return response.NewError(response.CodeNotFound, "用户不存在")
	}
	if userInScope(scope, viewer, user) {
		return nil
	}
	return response.NewError(response.CodeForbidden, "无权操作该用户")
}

// userInScope 判定目标用户是否落在数据范围内。
// 条件由 middleware.DataScopeMiddleware 生成，已知形态：空（全量）、IsSelf（仅本人）、
// "1 = 0"（拒绝）、"department_id IN ?"（部门集合）。未知形态一律拒绝（fail-closed）。
func userInScope(scope *rbacmodel.DataScopeCondition, viewer uuid.UUID, user *model.User) bool {
	if scope == nil || scope.IsEmpty() {
		return true
	}
	if scope.IsSelf {
		return user.ID == viewer
	}
	if scope.Query == "1 = 0" {
		return false
	}
	if !strings.HasPrefix(scope.Query, "department_id IN") || user.DepartmentID == nil {
		return false
	}
	for _, arg := range scope.Args {
		switch ids := arg.(type) {
		case []uuid.UUID:
			for _, deptID := range ids {
				if deptID == *user.DepartmentID {
					return true
				}
			}
		case []interface{}:
			for _, item := range ids {
				if deptID, ok := item.(uuid.UUID); ok && deptID == *user.DepartmentID {
					return true
				}
			}
		}
	}
	return false
}

func (s *userService) Delete(ctx context.Context, id uuid.UUID) error {
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return response.NewError(response.CodeNotFound, "用户不存在")
	}

	return s.userRepo.Delete(ctx, id)
}

func (s *userService) UpdateProfile(ctx context.Context, userID string, req *dto.UpdateProfileRequest) error {
	uid, err := parseRequiredUUID(userID, "用户ID")
	if err != nil {
		return err
	}
	user, err := s.userRepo.GetByID(ctx, uid)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return response.NewError(response.CodeNotFound, "用户不存在")
	}

	changes := map[string]interface{}{}
	if req.RealName != "" {
		name := strings.TrimSpace(req.RealName)
		if name == "" {
			return response.NewError(response.CodeBadRequest, "姓名不能为空")
		}
		changes["real_name"] = name
	}
	if req.AvatarURL != "" {
		changes["avatar_url"] = req.AvatarURL
	}
	if req.Email != nil {
		changes["email"] = strings.TrimSpace(*req.Email)
	}
	if req.Phone != nil {
		normalized, err := phone.NormalizeCNOptional(*req.Phone)
		if err != nil {
			return response.NewError(response.CodeBadRequest, "请输入11位中国大陆手机号")
		}
		changes["phone"] = normalized
	}
	if req.Gender != nil {
		changes["gender"] = *req.Gender
	}
	if len(changes) == 0 {
		return nil
	}
	return s.userRepo.UpdateProfile(ctx, uid, changes)
}

// ========== 工具函数 ==========

func formatTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func timePtr(t time.Time) *time.Time { return &t }
