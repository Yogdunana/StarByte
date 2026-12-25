-- ============================================================
-- 000081_user_menu_preferences.up.sql
-- 菜单设置插件（menu-prefs，docs/prd/menu-prefs.md）
--
-- 用途：保存单个用户对「当前工作空间模板默认菜单」的个人覆盖，
-- 只负责显隐与排序，不决定权限。最终菜单计算顺序为：
--   权限过滤 → 模板默认（workspace_templates）→ 个人偏好
-- 个人偏好可以覆盖模板默认显隐，但不能突破 RBAC。
--
-- 关键设计（与 PRD §5.1 对齐；其中作用范围经阶段评审确认）：
--   * 本项目为单租户架构，库内不存在 tenant / org 表，也没有租户上下文，
--     因此不建 tenant_id / org_id 列，唯一范围收敛为 (user_id, menu_code)。
--     （PostgreSQL 唯一索引对 NULL 不去重，加可空列也无法形成有效约束。）
--   * menu_code 存放 routes.tsx 中真实存在的顶层菜单 path（如 /task），
--     与 workspace_templates.menu_config.path 取值域一致，
--     菜单引擎无需再做一层 code↔path 映射。
--   * version 是「用户级配置版本」，同一用户的全部偏好行共用同一版本号；
--     无任何记录时版本视为 0（等价于全部使用模板默认值）。
--   * 不建 user_menu_preference_versions 历史表：PRD §5.1 表二为可选，
--     且项目已有统一审计（audit_logs，含 request_id）可复用。
--   * 恢复默认通过删除该用户的偏好行实现（PRD MP-005），
--     不修改模板、角色权限或其他用户数据。
-- ============================================================

CREATE TABLE IF NOT EXISTS user_menu_preferences (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    menu_code  VARCHAR(100) NOT NULL,
    enabled    BOOLEAN NOT NULL DEFAULT true,
    sort_order INTEGER NOT NULL DEFAULT 0,
    version    BIGINT  NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    -- 排序位置与版本均不允许为负
    CONSTRAINT ck_user_menu_preferences_sort_order CHECK (sort_order >= 0),
    CONSTRAINT ck_user_menu_preferences_version CHECK (version >= 0),
    -- 菜单编码不允许空白（空串会破坏唯一约束的语义）
    CONSTRAINT ck_user_menu_preferences_menu_code CHECK (btrim(menu_code) <> '')
);

-- 一个用户对同一菜单只能有一条覆盖记录（PRD §5.1 唯一约束）
CREATE UNIQUE INDEX IF NOT EXISTS ux_user_menu_preferences_user_menu
    ON user_menu_preferences (user_id, menu_code);

-- 说明：读取/替换均按 user_id 等值查询，唯一索引的 user_id 前缀已能
-- 支撑该访问路径，不再重复建立 user_id 单列索引。

COMMENT ON TABLE user_menu_preferences IS
    '个人菜单偏好覆盖（menu-prefs）：仅显隐与排序，不决定权限';
COMMENT ON COLUMN user_menu_preferences.menu_code IS
    '菜单唯一编码，取值为 routes.tsx 顶层菜单 path，如 /task';
COMMENT ON COLUMN user_menu_preferences.enabled IS
    '个人是否显示该菜单；false 仅代表个人隐藏，不影响角色权限';
COMMENT ON COLUMN user_menu_preferences.sort_order IS
    '个人展示顺序，同一用户内按升序排列';
COMMENT ON COLUMN user_menu_preferences.version IS
    '用户级配置版本，用于乐观锁；无任何记录时为 0';
