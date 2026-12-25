import type { MenuPreference } from '@/api/menuPrefs';
import { normalizeMenuPreferences, templateMenuEntries } from '@/hooks/menuMerge';
import type { MenuConfigItem } from '@/router/menuGroups';

/** 菜单设置页的一行（纯展示/编辑态，不含 icon/label 等渲染字段）。 */
export interface MenuPrefsRow {
  /** 菜单编码 = routes.tsx 顶层菜单 path。 */
  menuCode: string;
  /** 当前（草稿）是否显示。 */
  enabled: boolean;
  /** 当前模板的默认可见性；false 表示模板默认隐藏。 */
  templateVisible: boolean;
  /** 是否出现在当前模板的 menu_config 中。 */
  inTemplate: boolean;
}

/** 参与构建的菜单节点（只需 key，与 menuMerge 的 MergeableMenuNode 一致）。 */
export interface MenuPrefsNode {
  key: string;
}

/**
 * 由「权限过滤后的节点 + 模板 menu_config + 个人偏好」构建可配置菜单行。
 *
 * 规则与菜单渲染层保持一致：
 * 1. 候选菜单只来自已通过权限过滤的节点（不硬编码、不越权）；
 * 2. 顺序：偏好内菜单按个人 sort_order 优先，其余沿用模板顺序；
 * 3. 显示状态：偏好 enabled 覆盖模板 visible，未出现在偏好里的菜单沿用模板默认；
 * 4. 偏好中已失效（节点不存在）的菜单被忽略。
 */
export function buildMenuPrefsRows(
  nodes: readonly MenuPrefsNode[],
  menuConfig: readonly MenuConfigItem[] | null | undefined,
  preferences: readonly MenuPreference[] | null | undefined,
): MenuPrefsRow[] {
  const base = templateMenuEntries(nodes, menuConfig);
  const baseCodes = new Set(base.map((item) => item.menu_code));
  const prefByCode = new Map(
    normalizeMenuPreferences(preferences)
      .filter((pref) => baseCodes.has(pref.menu_code))
      .map((pref) => [pref.menu_code, pref] as const),
  );

  const toRow = (
    menuCode: string,
    templateVisible: boolean,
    inTemplate: boolean,
  ): MenuPrefsRow => ({
    menuCode,
    enabled: prefByCode.get(menuCode)?.enabled ?? templateVisible,
    templateVisible,
    inTemplate,
  });

  const rows: MenuPrefsRow[] = [];
  const personal = base
    .filter((item) => prefByCode.has(item.menu_code))
    .slice()
    .sort(
      (a, b) => prefByCode.get(a.menu_code)!.sort_order - prefByCode.get(b.menu_code)!.sort_order,
    );
  for (const item of personal) {
    rows.push(toRow(item.menu_code, item.visible, item.inTemplate));
  }
  for (const item of base) {
    if (prefByCode.has(item.menu_code)) continue;
    rows.push(toRow(item.menu_code, item.visible, item.inTemplate));
  }
  return rows;
}

/**
 * 草稿行 → 保存请求体：sort_order 按当前行号从 1 递增。
 *
 * 只提交「当前模板 menu_config 中存在」的菜单：后端会以激活模板校验
 * menu_code（不存在返回 36002），插件自身新增但未进入模板的菜单不允许
 * 写入个人偏好（PRD MP-007：新模板不存在的菜单不参与偏好计算）。
 */
export function toPreferencePayload(rows: readonly MenuPrefsRow[]): MenuPreference[] {
  return rows
    .filter((row) => row.inTemplate)
    .map((row, index) => ({
      menu_code: row.menuCode,
      enabled: row.enabled,
      sort_order: index + 1,
    }));
}

/** 是否存在未保存改动（顺序或显示状态任一变化）。 */
export function hasMenuPrefsChanges(
  draft: readonly MenuPrefsRow[],
  baseline: readonly MenuPrefsRow[],
): boolean {
  if (draft.length !== baseline.length) return true;
  return draft.some((row, index) => {
    const saved = baseline[index];
    return !saved || row.menuCode !== saved.menuCode || row.enabled !== saved.enabled;
  });
}

/** 上移 / 下移：与相邻行交换位置（不修改入参）。 */
export function moveMenuPrefsRow(
  rows: readonly MenuPrefsRow[],
  index: number,
  direction: 'up' | 'down',
): MenuPrefsRow[] {
  const next = rows.slice();
  const target = direction === 'up' ? index - 1 : index + 1;
  if (index < 0 || index >= next.length || target < 0 || target >= next.length) return next;
  [next[index], next[target]] = [next[target], next[index]];
  return next;
}
