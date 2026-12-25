package main

import (
	"fmt"

	"gorm.io/gorm"
)

type namedCode struct {
	Name        string
	Code        string
	Description string
	Sort        int
	IsSystem    bool
}

var seedRolesData = []namedCode{
	{Name: "User", Code: "user", Description: "注册账号，尚未入会", Sort: 8, IsSystem: true},
	{Name: "中心主任", Code: "center_director", Description: "中心负责人", Sort: 2, IsSystem: true},
	{Name: "副中心主任", Code: "vice_center_director", Description: "中心副主任，中心范围内的协会职务", Sort: 2, IsSystem: true},
	{Name: "预备干事", Code: "probationary", Description: "干事通道预备期，满一个月后转为正式干事", Sort: 7, IsSystem: true},
	{Name: "系统管理员", Code: "super_admin", Description: "系统内置超管，不是协会会长", Sort: 0, IsSystem: true},
	{Name: "会长", Code: "president", Description: "协会会长", Sort: 1, IsSystem: true},
	{Name: "副会长", Code: "vice_president", Description: "协会副会长", Sort: 2},
	{Name: "部长", Code: "minister", Description: "部门部长", Sort: 3},
	{Name: "副部长", Code: "vice_minister", Description: "部门副部长", Sort: 4},
	{Name: "正式干事", Code: "officer", Description: "部门正式干事", Sort: 5},
	{Name: "会员", Code: "member", Description: "普通会员，不隶属部门", Sort: 6},
	{Name: "指导老师", Code: "advisor", Description: "协会指导老师", Sort: 9, IsSystem: true},
	{Name: "荣誉会员", Code: "honorary", Description: "荣誉会员，不占日常编制", Sort: 10, IsSystem: true},
	{Name: "队长", Code: "captain", Description: "技术团队队长，兼职编制", Sort: 11, IsSystem: true},
	{Name: "队员", Code: "teammate", Description: "技术团队队员，兼职编制", Sort: 12, IsSystem: true},
}

// seedPositionsData 的顺序有意义：level 由下标算（10-i），所以新增项只能挂在末尾，
// 插到中间会把后面所有职位的 level 整体挪位。
var seedPositionsData = []namedCode{
	{Name: "会长", Code: "president", Sort: 1},
	{Name: "副会长", Code: "vice_president", Sort: 2},
	{Name: "部长", Code: "minister", Sort: 3},
	{Name: "副部长", Code: "vice_minister", Sort: 4},
	{Name: "正式干事", Code: "officer", Sort: 5},
	{Name: "副中心主任", Code: "vice_center_director", Sort: 2},
	// 技术运维账号的职位：不是协会职务，不参与投票（vote_weight 0），排在最末。
	{Name: "系统管理员", Code: "system_admin", Sort: 99},
}

type seedPerm struct {
	Name     string
	Code     string
	Resource string
	Action   string
}

func moduleCRUD(resource, label string) []seedPerm {
	return []seedPerm{
		{Name: label + "查看", Code: resource + ":read", Resource: resource, Action: "read"},
		{Name: label + "创建", Code: resource + ":create", Resource: resource, Action: "create"},
		{Name: label + "更新", Code: resource + ":update", Resource: resource, Action: "update"},
		{Name: label + "删除", Code: resource + ":delete", Resource: resource, Action: "delete"},
	}
}

func allSeedPermissions() []seedPerm {
	perms := []seedPerm{}
	perms = append(perms, moduleCRUD("user", "用户")...)
	perms = append(perms, moduleCRUD("role", "角色")...)
	perms = append(perms, moduleCRUD("department", "部门")...)
	perms = append(perms, moduleCRUD("position", "职位")...)
	perms = append(perms, moduleCRUD("member", "会员")...)
	perms = append(perms,
		seedPerm{Name: "会员审核", Code: "member:approve", Resource: "member", Action: "approve"},
		seedPerm{Name: "档案导出", Code: "member:export", Resource: "member", Action: "export"},
		seedPerm{Name: "会员管理", Code: "member:manage", Resource: "member", Action: "manage"},
	)
	perms = append(perms, moduleCRUD("interview", "面试")...)
	perms = append(perms,
		seedPerm{Name: "面试管理", Code: "interview:manage", Resource: "interview", Action: "manage"},
		seedPerm{Name: "面试评分", Code: "interview:evaluate", Resource: "interview", Action: "evaluate"},
	)
	perms = append(perms, moduleCRUD("meeting", "会议")...)
	perms = append(perms, seedPerm{Name: "会议管理", Code: "meeting:manage", Resource: "meeting", Action: "manage"})
	perms = append(perms, moduleCRUD("task", "任务")...)
	perms = append(perms,
		seedPerm{Name: "任务分配", Code: "task:assign", Resource: "task", Action: "assign"},
		seedPerm{Name: "任务转办", Code: "task:transfer", Resource: "task", Action: "transfer"},
		seedPerm{Name: "任务评论", Code: "task:comment", Resource: "task", Action: "comment"},
	)
	perms = append(perms, moduleCRUD("internship", "实习")...)
	perms = append(perms, moduleCRUD("schedule", "日程")...)
	perms = append(perms, seedPerm{Name: "实习评价", Code: "internship:evaluate", Resource: "internship", Action: "evaluate"})
	perms = append(perms, moduleCRUD("workflow", "流程")...)
	perms = append(perms, moduleCRUD("dict", "字典")...)
	perms = append(perms,
		seedPerm{Name: "权限查看", Code: "permission:read", Resource: "permission", Action: "read"},
		seedPerm{Name: "统计查看", Code: "stats:read", Resource: "stats", Action: "read"},
		seedPerm{Name: "统计导出", Code: "stats:export", Resource: "stats", Action: "export"},
		seedPerm{Name: "系统配置", Code: "system:config", Resource: "system", Action: "config"},
		seedPerm{Name: "通知模板查看", Code: "notification:template:read", Resource: "notification", Action: "read"},
		seedPerm{Name: "发送通知", Code: "notification:send", Resource: "notification", Action: "create"},
	)
	perms = append(perms, moduleCRUD("config", "运行时配置")...)
	perms = append(perms,
		seedPerm{Name: "会话查看", Code: "session:read", Resource: "session", Action: "read"},
		seedPerm{Name: "强制下线", Code: "session:delete", Resource: "session", Action: "delete"},
	)
	perms = append(perms,
		seedPerm{Name: "导出Excel", Code: "export:excel", Resource: "export", Action: "excel"},
		seedPerm{Name: "导出CSV", Code: "export:csv", Resource: "export", Action: "csv"},
		seedPerm{Name: "导出PDF", Code: "export:pdf", Resource: "export", Action: "pdf"},
		seedPerm{Name: "导出JSON", Code: "export:json", Resource: "export", Action: "json"},
		seedPerm{Name: "模板打印", Code: "export:template", Resource: "export", Action: "template"},
		seedPerm{Name: "导出查看", Code: "export:read", Resource: "export", Action: "read"},
		seedPerm{Name: "导出下载", Code: "export:download", Resource: "export", Action: "download"},
	)
	perms = append(perms,
		seedPerm{Name: "缓存查看", Code: "cache:read", Resource: "cache", Action: "read"},
		seedPerm{Name: "缓存清除", Code: "cache:delete", Resource: "cache", Action: "delete"},
		seedPerm{Name: "缓存预热", Code: "cache:manage", Resource: "cache", Action: "manage"},
	)
	perms = append(perms,
		seedPerm{Name: "调度查看", Code: "scheduler:read", Resource: "scheduler", Action: "read"},
		seedPerm{Name: "调度创建", Code: "scheduler:create", Resource: "scheduler", Action: "create"},
		seedPerm{Name: "调度更新", Code: "scheduler:update", Resource: "scheduler", Action: "update"},
		seedPerm{Name: "调度删除", Code: "scheduler:delete", Resource: "scheduler", Action: "delete"},
		seedPerm{Name: "调度执行", Code: "scheduler:run", Resource: "scheduler", Action: "run"},
		seedPerm{Name: "调度启停", Code: "scheduler:manage", Resource: "scheduler", Action: "manage"},
	)
	perms = append(perms,
		seedPerm{Name: "统一搜索", Code: "search:read", Resource: "search", Action: "read"},
	)
	perms = append(perms,
		seedPerm{Name: "财务查看", Code: "finance:read", Resource: "finance", Action: "read"},
		seedPerm{Name: "财务创建", Code: "finance:create", Resource: "finance", Action: "create"},
		seedPerm{Name: "财务管理", Code: "finance:manage", Resource: "finance", Action: "manage"},
		seedPerm{Name: "处分查看", Code: "discipline:read", Resource: "discipline", Action: "read"},
		seedPerm{Name: "处分登记", Code: "discipline:create", Resource: "discipline", Action: "create"},
		seedPerm{Name: "处分审批", Code: "discipline:approve", Resource: "discipline", Action: "approve"},
		seedPerm{Name: "处分撤销", Code: "discipline:revoke", Resource: "discipline", Action: "revoke"},
		seedPerm{Name: "合同查看", Code: "contract:read", Resource: "contract", Action: "read"},
		seedPerm{Name: "合同创建", Code: "contract:create", Resource: "contract", Action: "create"},
		seedPerm{Name: "合同管理", Code: "contract:manage", Resource: "contract", Action: "manage"},
	)
	perms = append(perms, moduleCRUD("activity", "活动")...)
	perms = append(perms, seedPerm{Name: "活动管理", Code: "activity:manage", Resource: "activity", Action: "manage"})
	perms = append(perms, moduleCRUD("announcement", "公告")...)
	perms = append(perms,
		seedPerm{Name: "公告发布", Code: "announcement:publish", Resource: "announcement", Action: "publish"},
		seedPerm{Name: "公告管理", Code: "announcement:manage", Resource: "announcement", Action: "manage"},
	)
	perms = append(perms,
		seedPerm{Name: "请假查看", Code: "leave:read", Resource: "leave", Action: "read"},
		seedPerm{Name: "请假审批", Code: "leave:approve", Resource: "leave", Action: "approve"},
	)
	perms = append(perms,
		seedPerm{Name: "监控查看", Code: "monitor:read", Resource: "monitor", Action: "read"},
	)
	perms = append(perms,
		seedPerm{Name: "备份查看", Code: "backup:read", Resource: "backup", Action: "read"},
		seedPerm{Name: "备份创建", Code: "backup:create", Resource: "backup", Action: "create"},
		seedPerm{Name: "备份删除", Code: "backup:delete", Resource: "backup", Action: "delete"},
		seedPerm{Name: "备份恢复", Code: "backup:restore", Resource: "backup", Action: "restore"},
		seedPerm{Name: "备份管理", Code: "backup:manage", Resource: "backup", Action: "manage"},
	)
	perms = append(perms, moduleCRUD("doc", "文档")...)
	perms = append(perms, seedPerm{Name: "文档发布", Code: "doc:publish", Resource: "doc", Action: "publish"})
	perms = append(perms, seedPerm{Name: "文件全量查看", Code: "file:read:all", Resource: "file", Action: "read_all"})
	// 工作空间模板：CRUD + 激活。激活单独成码 workspace:apply，
	// 不并入 moduleCRUD，避免被「resource + action」规则误授给其他角色。
	perms = append(perms, moduleCRUD("workspace", "工作空间模板")...)
	perms = append(perms, seedPerm{Name: "工作空间模板激活", Code: "workspace:apply", Resource: "workspace", Action: "apply"})
	// 菜单设置（menu-prefs）：个人菜单显隐、排序、恢复默认。
	// 权限码沿用 PRD §6.1 的命名；resource 统一记为 menu_prefs，
	// 便于按资源批量授权，也避免与平台级 menu 配置混淆。
	perms = append(perms,
		seedPerm{Name: "查看个人菜单偏好", Code: "menu-prefs.preference.read", Resource: "menu_prefs", Action: "read"},
		seedPerm{Name: "保存个人菜单偏好", Code: "menu-prefs.preference.update", Resource: "menu_prefs", Action: "update"},
		seedPerm{Name: "恢复个人菜单默认", Code: "menu-prefs.preference.reset", Resource: "menu_prefs", Action: "reset"},
	)
	return perms
}

func seedRoles(db *gorm.DB) error {
	for _, r := range seedRolesData {
		if err := db.Exec(`
			INSERT INTO roles (id, name, code, description, sort_order, status, is_system)
			VALUES (uuid_generate_v4(), ?, ?, ?, ?, 0, ?)
			ON CONFLICT (code) DO UPDATE SET
				name = EXCLUDED.name,
				description = EXCLUDED.description,
				sort_order = EXCLUDED.sort_order,
				is_system = EXCLUDED.is_system`,
			r.Name, r.Code, r.Description, r.Sort, r.IsSystem,
		).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedPermissions(db *gorm.DB) error {
	for _, p := range allSeedPermissions() {
		if err := db.Exec(`
			INSERT INTO permissions (id, name, code, resource, action, description, type, is_system, status)
			VALUES (uuid_generate_v4(), ?, ?, ?, ?, ?, 3, true, 0)
			ON CONFLICT (code) DO NOTHING`,
			p.Name, p.Code, p.Resource, p.Action, p.Name,
		).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedPositions(db *gorm.DB) error {
	for i, p := range seedPositionsData {
		if err := db.Exec(`
			INSERT INTO positions (id, name, code, level, vote_weight, sort_order, status)
			VALUES (uuid_generate_v4(), ?, ?, ?, ?, ?, 0)
			ON CONFLICT (code) DO UPDATE SET
				name = EXCLUDED.name,
				sort_order = EXCLUDED.sort_order`,
			p.Name, p.Code, 10-i,
			map[string]float64{
				"president": 2, "vice_president": 1, "center_director": 1, "vice_center_director": 1,
				"minister": 0.5, "vice_minister": 0.5, "officer": 0.25,
				"system_admin": 0,
			}[p.Code], p.Sort,
		).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedRolePermissions(db *gorm.DB) error {
	if err := db.Exec(`INSERT INTO role_permissions(id,role_id,permission_id,data_scope)
 SELECT uuid_generate_v4(),r.id,p.id,'department_and_sub' FROM roles r CROSS JOIN permissions p
 WHERE r.code='center_director' AND (p.resource IN ('member','interview','interview_private','task','workflow','meeting') OR p.code IN ('user:read','department:read','position:read','announcement:read','doc:read','file:read','file:read:all'))
 ON CONFLICT(role_id,permission_id) DO NOTHING`).Error; err != nil {
		return err
	}

	if err := db.Exec(`
		INSERT INTO role_permissions (id, role_id, permission_id, data_scope)
		SELECT uuid_generate_v4(), r.id, p.id, 'all'
		FROM roles r
		CROSS JOIN permissions p
		WHERE r.code IN ('president', 'super_admin')
 AND (r.code = 'president' OR p.resource <> 'interview_private')
 AND (r.code <> 'president' OR (p.resource NOT IN ('role','permission','config','cache','scheduler','monitor','backup','system','session','workspace') AND p.code NOT IN ('user:create','user:update','user:delete')))
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`).Error; err != nil {
		return fmt.Errorf("assign all perms to president: %w", err)
	}

	// 工作空间模板：会长拥有读/建/改/激活，不授予删除（删除仅超管）。
	// workspace 已在上一段 CROSS JOIN 中被排除，这里显式授予，避免越权或漏权。
	if err := assignPermCodes(db, "president", "all", []string{
		"workspace:read", "workspace:create", "workspace:update", "workspace:apply",
	}); err != nil {
		return err
	}

	// 副会长：可读运行时配置，但不能改/删（与 system:config 对齐，避免绕过实习/投票开关）
	if err := db.Exec(`
		INSERT INTO role_permissions (id, role_id, permission_id, data_scope)
		SELECT uuid_generate_v4(), r.id, p.id, CASE WHEN p.resource = 'interview_private' THEN 'department_and_sub' ELSE 'all' END
		FROM roles r CROSS JOIN permissions p
		WHERE r.code = 'vice_president'
		  AND p.resource <> 'workspace'
		  AND p.code NOT IN ('system:config', 'config:create', 'config:update', 'config:delete', 'cache:delete', 'cache:manage', 'scheduler:create', 'scheduler:update', 'scheduler:delete', 'scheduler:run', 'scheduler:manage')
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`).Error; err != nil {
		return fmt.Errorf("assign vice_president perms: %w", err)
	}

	// 工作空间模板：副会长只读。
	if err := assignPermCodes(db, "vice_president", "all", []string{"workspace:read"}); err != nil {
		return err
	}

	// 菜单设置：所有角色都可管理「自己」的菜单偏好（不涉及他人数据，
	// 因此按 all 数据范围授予，语义上仍只作用于当前登录用户）。
	if err := db.Exec(`
		INSERT INTO role_permissions (id, role_id, permission_id, data_scope)
		SELECT uuid_generate_v4(), r.id, p.id, 'all'
		FROM roles r CROSS JOIN permissions p
		WHERE p.code IN ('menu-prefs.preference.read', 'menu-prefs.preference.update', 'menu-prefs.preference.reset')
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`).Error; err != nil {
		return fmt.Errorf("assign menu-prefs perms: %w", err)
	}
	if err := db.Exec(`
		DELETE FROM role_permissions rp
		USING roles r, permissions p
		WHERE rp.role_id = r.id AND rp.permission_id = p.id
		  AND r.code = 'vice_president'
		  AND p.code IN ('config:create', 'config:update', 'config:delete', 'cache:delete', 'cache:manage', 'scheduler:create', 'scheduler:update', 'scheduler:delete', 'scheduler:run', 'scheduler:manage')
	`).Error; err != nil {
		return fmt.Errorf("revoke vice_president config writes: %w", err)
	}

	// 部长：全部 read + 业务 create/update
	if err := db.Exec(`
		INSERT INTO role_permissions (id, role_id, permission_id, data_scope)
		SELECT uuid_generate_v4(), r.id, p.id, 'department'
		FROM roles r CROSS JOIN permissions p
		WHERE r.code = 'minister' AND p.resource <> 'monitor' AND p.resource <> 'backup' AND p.resource <> 'workspace' AND (
			p.action = 'read'
			OR (p.resource IN ('member','interview','meeting','task','internship','schedule','file','workflow','notification','finance','discipline','contract','activity','announcement','doc')
			    AND p.action IN ('create','update'))
			OR (p.resource = 'announcement' AND p.action = 'publish')
			OR (p.resource = 'doc' AND p.action = 'publish')
			OR (p.resource = 'leave' AND p.action IN ('read','approve'))
			OR (p.resource = 'member' AND p.action IN ('approve','export','manage'))
			OR (p.resource = 'interview' AND p.action IN ('manage','evaluate'))
			OR (p.resource = 'meeting' AND p.action = 'manage')
			OR (p.resource = 'activity' AND p.action = 'manage')
			OR (p.resource = 'task' AND p.action IN ('assign','transfer','comment'))
			OR (p.resource = 'internship' AND p.action = 'evaluate')
			OR (p.resource = 'finance' AND p.action = 'manage')
			OR (p.resource = 'discipline' AND p.action IN ('approve','revoke'))
			OR (p.resource = 'contract' AND p.action = 'manage')
			OR (p.resource = 'export' AND p.action IN ('excel','csv','pdf','json','template','download'))
			OR (p.resource = 'stats' AND p.action = 'export')
			OR (p.resource = 'form' AND p.action IN ('write', 'submit'))
		)
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`).Error; err != nil {
		return fmt.Errorf("assign minister perms: %w", err)
	}

	// 副部长：全部 read + 业务 create
	if err := db.Exec(`
		INSERT INTO role_permissions (id, role_id, permission_id, data_scope)
		SELECT uuid_generate_v4(), r.id, p.id, 'department'
		FROM roles r CROSS JOIN permissions p
		WHERE r.code = 'vice_minister' AND p.resource <> 'interview_private' AND p.resource <> 'monitor' AND p.resource <> 'backup' AND p.resource <> 'workspace' AND (
			p.action = 'read'
			OR (p.resource IN ('member','interview','meeting','task','internship','schedule','file','finance','discipline','contract','activity','announcement','doc')
			    AND p.action = 'create')
			OR (p.resource = 'leave' AND p.action = 'read')
			OR (p.resource = 'announcement' AND p.action = 'update')
			OR (p.resource = 'doc' AND p.action = 'update')
			OR (p.resource = 'task' AND p.action IN ('update','comment'))
			OR (p.resource = 'form' AND p.action IN ('write', 'submit'))
		)
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`).Error; err != nil {
		return fmt.Errorf("assign vice_minister perms: %w", err)
	}

	if err := assignPermCodes(db, "officer", "department", officerPermCodes()); err != nil {
		return err
	}
	if err := db.Exec(`
		INSERT INTO role_permissions(id,role_id,permission_id,data_scope)
		SELECT uuid_generate_v4(),r.id,p.id,'department_and_sub' FROM roles r CROSS JOIN permissions p
		WHERE r.code='vice_center_director' AND (p.resource IN ('member','interview','interview_private','task','workflow','meeting') OR p.code IN ('user:read','department:read','position:read','announcement:read','doc:read','file:read'))
		ON CONFLICT(role_id,permission_id) DO NOTHING`).Error; err != nil {
		return fmt.Errorf("assign vice_center_director perms: %w", err)
	}
	if err := assignPermCodes(db, "captain", "self", officerPermCodes()); err != nil {
		return err
	}
	for _, code := range []string{"honorary", "advisor", "teammate", "probationary"} {
		if err := assignPermCodes(db, code, "self", memberPermCodes()); err != nil {
			return err
		}
	}
	return assignPermCodes(db, "member", "self", memberPermCodes())
}

func officerPermCodes() []string {
	return []string{
		"user:read", "member:read", "member:create",
		"interview:read", "interview:evaluate", "meeting:read",
		"activity:read", "activity:create", "activity:update",
		"announcement:read", "leave:read", "doc:read",
		"task:read", "task:create", "task:update", "task:comment",
		"file:read", "file:create",
		"internship:read", "internship:create", "internship:update", "internship:delete",
		"schedule:read", "schedule:create", "schedule:update", "schedule:delete",
		"form:read", "form:submit",
		"discipline:read",
	}
}

func memberPermCodes() []string {
	return []string{
		"user:read", "member:read", "meeting:read", "task:read",
		"activity:read", "announcement:read", "doc:read",
		"file:read", "file:create", "internship:read", "internship:create", "internship:update", "internship:delete",
		"schedule:read", "schedule:create", "schedule:update", "schedule:delete",
		"form:submit", "discipline:read",
	}
}

func vicePresidentExcludedPerms() []string {
	return []string{
		"system:config", "config:create", "config:update", "config:delete",
		"cache:delete", "cache:manage",
		"scheduler:create", "scheduler:update", "scheduler:delete", "scheduler:run", "scheduler:manage",
	}
}

func assignPermCodes(db *gorm.DB, roleCode, dataScope string, codes []string) error {
	for _, code := range codes {
		if err := db.Exec(`
			INSERT INTO role_permissions (id, role_id, permission_id, data_scope)
			SELECT uuid_generate_v4(), r.id, p.id, ?
			FROM roles r
			CROSS JOIN permissions p
			WHERE r.code = ? AND p.code = ?
			ON CONFLICT (role_id, permission_id) DO NOTHING
		`, dataScope, roleCode, code).Error; err != nil {
			return fmt.Errorf("assign %s perm %s: %w", roleCode, code, err)
		}
	}
	return nil
}
