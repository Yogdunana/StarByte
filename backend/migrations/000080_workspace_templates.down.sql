-- ============================================================
-- 000080_workspace_templates.down.sql
-- 回滚工作空间模板插件（迁移 000080 的逆操作）。
--
-- 数据保护说明：
--   * 本插件的数据全部位于 workspace_templates 单表内，
--     不触碰 users、permissions 等任何其他插件/模块的数据；
--   * 表上三个索引（ux_workspace_templates_code、
--     ux_workspace_templates_one_active、idx_workspace_templates_is_system）
--     随表删除，无需单独 DROP；
--   * 注意：回滚会删除包括自定义模板在内的全部模板数据；
--     000081（user_menu_prefs）位于本迁移之后，整体回滚时应
--     先回滚 000081 再回滚本迁移（migrate down 1 顺序天然满足）。
-- ============================================================

DROP TABLE IF EXISTS workspace_templates;
