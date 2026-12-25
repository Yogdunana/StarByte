-- ============================================================
-- 000082_user_menu_preference_versions.up.sql
-- 菜单设置插件（menu-prefs）个人偏好版本表
--
-- 背景：000081 把 version 存放在 user_menu_preferences 行上，
-- 而「恢复默认」会删除全部行，导致版本回落到 0 —— 旧客户端手持
-- 旧版本号（0）就能通过乐观锁检查并覆盖新配置，违反 PRD MP-009。
--
-- 本表把「用户级配置版本」独立持久化，与偏好行解耦：
--   * SaveTx：版本 +1；ResetTx：删除偏好行但版本继续单调递增；
--   * user_id 主键天然保证「一个用户一条版本记录」，无需额外唯一索引；
--   * 用户删除时级联清理（与 000081 的 user_id 外键语义一致）。
-- 不保存历史版本明细，历史变更由统一审计（audit_logs）承担。
-- ============================================================

CREATE TABLE IF NOT EXISTS user_menu_preference_versions (
    user_id    UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    version    BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT ck_user_menu_preference_versions_version CHECK (version >= 0)
);

COMMENT ON TABLE user_menu_preference_versions IS
    '个人菜单偏好版本（menu-prefs）：用于乐观锁，删除偏好后仍单调递增';
COMMENT ON COLUMN user_menu_preference_versions.version IS
    '用户级配置版本；无记录视为 0，保存/恢复默认都会使其递增（不回退）';
