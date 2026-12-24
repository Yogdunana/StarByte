-- 000082_user_menu_preference_versions.down.sql
-- 回滚顺序：先回滚 000082（本文件），再回滚 000081（偏好行表）。

DROP TABLE IF EXISTS user_menu_preference_versions;
