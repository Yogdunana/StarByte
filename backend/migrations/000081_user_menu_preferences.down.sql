-- ============================================================
-- 000081_user_menu_preferences.down.sql
-- 回滚菜单设置插件（迁移 000081 的逆操作）。
--
-- 数据保护说明：
--   * 本插件的数据全部位于 user_menu_preferences 单表内，
--     不触碰 users、roles、workspace_templates 等任何其他模块的数据；
--   * 表上的唯一索引与 CHECK 约束随表删除，无需单独 DROP；
--   * 整体回滚时 000081 先于 000080 回滚（migrate down 的倒序执行天然满足）。
-- ============================================================

DROP TABLE IF EXISTS user_menu_preferences;
