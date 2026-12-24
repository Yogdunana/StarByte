-- ============================================================
-- 000080_workspace_templates.up.sql
-- 工作空间模板插件（workspace-template，docs/prd/workspace-template.md）
--
-- 系统级菜单模板：管理员可创建、编辑、激活模板，切换系统默认菜单的
-- 显隐、顺序与分组。第一阶段仅作用于 routes.tsx 中真实存在的顶层菜单。
--
-- 关键约束：
--   * code 全局唯一，是模板的稳定标识；
--   * ux_workspace_templates_one_active 部分唯一索引保证全系统
--     同一时刻最多一个 is_active=true 的模板（激活并发由服务层
--     advisory lock + 该索引共同兜底）；
--   * menu_config 为 JSONB 数组，元素 {path, visible, group_key}，
--     数组顺序即展示顺序，分组标题按 group_key 首次出现序渲染；
--   * 三套系统预置模板（default / school / enterprise）随迁移幂等写入，
--     ON CONFLICT (code) DO NOTHING，重复执行不会产生重复模板。
-- ============================================================

CREATE TABLE workspace_templates (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    code        VARCHAR(50)  NOT NULL,
    name        VARCHAR(100) NOT NULL,
    description VARCHAR(255),
    is_system   BOOLEAN      NOT NULL DEFAULT false,
    is_active   BOOLEAN      NOT NULL DEFAULT false,
    menu_config JSONB        NOT NULL DEFAULT '[]',
    created_by  UUID REFERENCES users(id),
    created_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 模板编码唯一（稳定标识）
CREATE UNIQUE INDEX ux_workspace_templates_code ON workspace_templates (code);

-- 全局唯一激活模板：最多一行 is_active=true（PRD §5.1）
CREATE UNIQUE INDEX ux_workspace_templates_one_active
    ON workspace_templates (is_active) WHERE is_active;

-- 管理列表常用过滤
CREATE INDEX idx_workspace_templates_is_system ON workspace_templates (is_system);

-- ------------------------------------------------------------
-- 预置模板一：default（当前系统默认菜单形态，迁移后即为激活模板）
-- 23 个顶层菜单全部可见；/activity、/schedule 归入 collab（与
-- useMenu 现状一致的行为修正，经 v8 方案确认）。
-- ------------------------------------------------------------
INSERT INTO workspace_templates
    (code, name, description, is_system, is_active, menu_config)
VALUES
    ('default', '默认模板',
     '当前系统默认菜单形态：全部菜单可见，活动与日程归入协作分组。',
     true, true,
     '[
       {"path":"/dashboard","visible":true,"group_key":"work"},
       {"path":"/notification","visible":true,"group_key":"work"},
       {"path":"/member","visible":true,"group_key":"recruit"},
       {"path":"/interview","visible":true,"group_key":"recruit"},
       {"path":"/discipline","visible":true,"group_key":"recruit"},
       {"path":"/task","visible":true,"group_key":"collab"},
       {"path":"/meeting","visible":true,"group_key":"collab"},
       {"path":"/activity","visible":true,"group_key":"collab"},
       {"path":"/schedule","visible":true,"group_key":"collab"},
       {"path":"/internship","visible":true,"group_key":"collab"},
       {"path":"/announcement","visible":true,"group_key":"collab"},
       {"path":"/knowledge","visible":true,"group_key":"collab"},
       {"path":"/leave","visible":true,"group_key":"collab"},
       {"path":"/files","visible":true,"group_key":"resources"},
       {"path":"/finance","visible":true,"group_key":"resources"},
       {"path":"/contract","visible":true,"group_key":"resources"},
       {"path":"/stats","visible":true,"group_key":"resources"},
       {"path":"/user","visible":true,"group_key":"org"},
       {"path":"/workflow","visible":true,"group_key":"org"},
       {"path":"/forms","visible":true,"group_key":"org"},
       {"path":"/system","visible":true,"group_key":"org"},
       {"path":"/monitor","visible":true,"group_key":"org"},
       {"path":"/backup","visible":true,"group_key":"org"}
     ]'::jsonb)
ON CONFLICT (code) DO NOTHING;

-- ------------------------------------------------------------
-- 预置模板二：school（学校/社团场景：突出成员、面试、活动、日程；
-- 合同菜单默认隐藏，有权限用户可经个人偏好重新开启）
-- ------------------------------------------------------------
INSERT INTO workspace_templates
    (code, name, description, is_system, is_active, menu_config)
VALUES
    ('school', '学校场景模板',
     '面向学校/社团场景：突出成员、面试、活动与日程；合同菜单默认隐藏。',
     true, false,
     '[
       {"path":"/dashboard","visible":true,"group_key":"work"},
       {"path":"/notification","visible":true,"group_key":"work"},
       {"path":"/member","visible":true,"group_key":"recruit"},
       {"path":"/interview","visible":true,"group_key":"recruit"},
       {"path":"/activity","visible":true,"group_key":"recruit"},
       {"path":"/schedule","visible":true,"group_key":"recruit"},
       {"path":"/task","visible":true,"group_key":"collab"},
       {"path":"/meeting","visible":true,"group_key":"collab"},
       {"path":"/announcement","visible":true,"group_key":"collab"},
       {"path":"/knowledge","visible":true,"group_key":"collab"},
       {"path":"/leave","visible":true,"group_key":"collab"},
       {"path":"/internship","visible":true,"group_key":"collab"},
       {"path":"/files","visible":true,"group_key":"resources"},
       {"path":"/stats","visible":true,"group_key":"resources"},
       {"path":"/finance","visible":true,"group_key":"resources"},
       {"path":"/contract","visible":false,"group_key":"resources"},
       {"path":"/user","visible":true,"group_key":"org"},
       {"path":"/workflow","visible":true,"group_key":"org"},
       {"path":"/forms","visible":true,"group_key":"org"},
       {"path":"/discipline","visible":true,"group_key":"org"},
       {"path":"/system","visible":true,"group_key":"org"},
       {"path":"/monitor","visible":true,"group_key":"org"},
       {"path":"/backup","visible":true,"group_key":"org"}
     ]'::jsonb)
ON CONFLICT (code) DO NOTHING;

-- ------------------------------------------------------------
-- 预置模板三：enterprise（企业场景：突出任务、流程、合同、财务；
-- 面试、活动、纪律处分默认隐藏；collab/resources 组前置）
-- ------------------------------------------------------------
INSERT INTO workspace_templates
    (code, name, description, is_system, is_active, menu_config)
VALUES
    ('enterprise', '企业场景模板',
     '面向企业场景：突出任务、流程、合同与财务；面试、活动、纪律处分默认隐藏。',
     true, false,
     '[
       {"path":"/dashboard","visible":true,"group_key":"work"},
       {"path":"/notification","visible":true,"group_key":"work"},
       {"path":"/task","visible":true,"group_key":"collab"},
       {"path":"/workflow","visible":true,"group_key":"collab"},
       {"path":"/meeting","visible":true,"group_key":"collab"},
       {"path":"/schedule","visible":true,"group_key":"collab"},
       {"path":"/forms","visible":true,"group_key":"collab"},
       {"path":"/leave","visible":true,"group_key":"collab"},
       {"path":"/contract","visible":true,"group_key":"resources"},
       {"path":"/finance","visible":true,"group_key":"resources"},
       {"path":"/files","visible":true,"group_key":"resources"},
       {"path":"/stats","visible":true,"group_key":"resources"},
       {"path":"/member","visible":true,"group_key":"recruit"},
       {"path":"/internship","visible":true,"group_key":"recruit"},
       {"path":"/interview","visible":false,"group_key":"recruit"},
       {"path":"/activity","visible":false,"group_key":"recruit"},
       {"path":"/user","visible":true,"group_key":"org"},
       {"path":"/system","visible":true,"group_key":"org"},
       {"path":"/announcement","visible":true,"group_key":"org"},
       {"path":"/knowledge","visible":true,"group_key":"org"},
       {"path":"/monitor","visible":true,"group_key":"org"},
       {"path":"/backup","visible":true,"group_key":"org"},
       {"path":"/discipline","visible":false,"group_key":"org"}
     ]'::jsonb)
ON CONFLICT (code) DO NOTHING;
