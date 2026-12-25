import type { AppRouteObject } from '@/router/routes';
import routes from '@/router/routes';
import {
  defaultGroupKeyOf,
  isMenuGroupKey,
  menuGroupKeys,
  type MenuConfigItem,
  type MenuGroupKey,
} from '@/router/menuGroups';
import type {
  CreateWorkspaceTemplateInput,
  UpdateWorkspaceTemplateInput,
  WorkspaceTemplate,
} from '@/api/workspace';

/**
 * 菜单配置行（UI 编辑态）。
 *
 * 与后端 DTO 的差异：
 * - group_key 用空字符串表示「不分组」，便于 Select 双向绑定；提交前再归一为 null/undefined。
 * - visible 恒为布尔，避免后端 *bool 的三态歧义。
 *
 * 这是「UI 编辑类型」，与「提交 DTO 类型」分离，由 normalize 函数在提交边界收敛（见 toCreateInput / toUpdateInput）。
 */
export interface MenuConfigRow {
  path: string;
  visible: boolean;
  group_key: string;
}

export interface TemplateFormValues {
  code: string;
  name: string;
  description: string;
  menu_config: MenuConfigRow[];
}

/** 与后端 codePattern 一致：字母或数字开头，允许字母、数字、下划线、连字符，最长 50。 */
export const CODE_PATTERN = /^[A-Za-z0-9][A-Za-z0-9_-]{0,49}$/;

/** 与后端 groupKeyPattern 一致：小写字母开头，允许小写字母、数字、下划线，最长 32。 */
export const GROUP_KEY_PATTERN = /^[a-z][a-z0-9_]{0,31}$/;

/** 与后端 maxMenuConfigItems 一致。 */
export const MAX_MENU_CONFIG_ITEMS = 200;

/**
 * 从现有路由表推导可编辑的顶层菜单 path 白名单。
 *
 * 只取 MainLayout 组的直接子路由，并排除 meta.hidden 的结构性路由
 * （/403、详情页、数据大屏等）与通配/索引路由，确保「不允许自由输入任意路由」。
 * 白名单随路由表自动同步，不硬编码。
 */
export function editableMenuPaths(): string[] {
  const stack: AppRouteObject[] = [...routes];
  let topLevel: AppRouteObject[] = [];
  while (stack.length) {
    const node = stack.shift()!;
    // MainLayout 组的直接子路由里唯一以 'system' 为路径的就是系统管理入口，
    // 以此定位顶层菜单组（system 自身不挂 permission，权限在其子路由上）。
    const hasSystemChild = node.children?.some((c) => c.path === 'system');
    if (hasSystemChild) {
      topLevel = node.children ?? [];
      break;
    }
    if (node.children) stack.push(...node.children);
  }
  return topLevel
    .filter(
      (c) =>
        typeof c.path === 'string' &&
        c.path !== '*' &&
        c.path !== 'index' &&
        !(c.meta as { hidden?: boolean } | undefined)?.hidden,
    )
    .map((c) => `/${c.path}`);
}

/** 顶层菜单 path 白名单（冻结，防止运行期被篡改）。 */
export const MENU_PATH_WHITELIST: readonly string[] = Object.freeze(editableMenuPaths());

/** 模板分组 key（与菜单渲染层共用，保证分组语义一致）。 */
export const TEMPLATE_MENU_GROUP_KEYS: readonly MenuGroupKey[] = Object.freeze(menuGroupKeys());

/** 新建表单的默认值（全新对象，不复用旧引用）。 */
export function emptyFormValues(): TemplateFormValues {
  return { code: '', name: '', description: '', menu_config: [] };
}

/** 由后端模板详情生成可编辑表单值（深拷贝，编辑不污染原始数据）。 */
export function fromTemplate(template: WorkspaceTemplate): TemplateFormValues {
  const items = template.menu_config ?? [];
  return {
    code: template.code,
    name: template.name,
    description: template.description ?? '',
    menu_config: items.map((item) => ({
      path: item.path,
      visible: item.visible ?? true,
      group_key: item.group_key ?? '',
    })),
  };
}

function normalizeRow(row: MenuConfigRow): MenuConfigItem {
  return {
    path: row.path,
    visible: row.visible,
    group_key: row.group_key || null,
  };
}

/** 表单值 → 创建请求体（不含 is_system / is_active）。 */
export function toCreateInput(values: TemplateFormValues): CreateWorkspaceTemplateInput {
  return {
    code: values.code.trim(),
    name: values.name.trim(),
    description: values.description.trim() || undefined,
    menu_config: values.menu_config.map(normalizeRow),
  };
}

/**
 * 表单值 → 更新请求体。
 *
 * - 不含 code（后端 DTO 无此字段，编译期即禁止）。
 * - 始终提交 name / description / menu_config，因为表单始终展示这三项，
 *   提交即表示以表单内容覆盖后端字段。
 */
export function toUpdateInput(values: TemplateFormValues): UpdateWorkspaceTemplateInput {
  return {
    name: values.name.trim(),
    description: values.description.trim(),
    menu_config: values.menu_config.map(normalizeRow),
  };
}

/** 字符长度按 Unicode 码点计算，与后端 len([]rune) 对齐。 */
export function runeLength(value: string): number {
  return [...value].length;
}

/** 菜单项移动方向。 */
export type MoveDirection = 'up' | 'down';

/**
 * 是否可向指定方向移动：首项不能上移，末项不能下移，越界索引一律不可移动。
 */
export function canMove(index: number, length: number, direction: MoveDirection): boolean {
  if (index < 0 || index >= length) return false;
  return direction === 'up' ? index > 0 : index < length - 1;
}

/**
 * 返回交换后的新数组（不修改入参）。
 *
 * 移动是「与相邻项交换」，只改变顺序，不触碰任何行的 path / visible / group_key 内容，
 * 因此隐藏状态与分组不会因为排序而丢失。
 */
export function moveRows<T>(rows: readonly T[], from: number, direction: MoveDirection): T[] {
  const next = rows.slice();
  if (!canMove(from, next.length, direction)) return next;
  const to = direction === 'up' ? from - 1 : from + 1;
  [next[from], next[to]] = [next[to], next[from]];
  return next;
}

/** 预览中的一个分组；key=null 表示「未分组」，恒排在最后。 */
export interface MenuPreviewGroup {
  key: MenuGroupKey | null;
  paths: string[];
}

export interface MenuPreview {
  /** 按 MENU_GROUPS 声明顺序排列，空分组不输出；未分组恒在最后。 */
  groups: MenuPreviewGroup[];
  /** 有效配置项总数（忽略空 path 与重复 path）。 */
  total: number;
  visibleCount: number;
  hiddenCount: number;
}

/**
 * 由当前表单数据实时生成菜单结构预览（纯函数，不回写表单）。
 *
 * 分组解析刻意与 menuMerge 保持一致：
 * - group_key 合法 → 用它；
 * - group_key 为空 / 非法 → 回退该 path 的默认分组（defaultGroupKeyOf）；
 * - 默认分组也没有（如 /activity、/schedule）→ 落入「未分组」区域。
 * 这样预览呈现的就是模板真正生效后的菜单结构，而不是另造一套规则。
 *
 * 隐藏项不计入任何分组（不作为正常菜单显示），但仍计入 hiddenCount，
 * 数据本身留在 menu_config 中，不会因为隐藏而丢失。
 */
export function buildMenuPreview(rows: readonly MenuConfigRow[] | null | undefined): MenuPreview {
  const list = Array.isArray(rows) ? rows : [];
  const seen = new Set<string>();
  const buckets = new Map<MenuGroupKey, string[]>();
  const ungrouped: string[] = [];
  let total = 0;
  let hiddenCount = 0;

  for (const row of list) {
    const path = typeof row?.path === 'string' ? row.path.trim() : '';
    if (!path || seen.has(path)) continue;
    seen.add(path);
    total += 1;
    if (row.visible === false) {
      hiddenCount += 1;
      continue;
    }
    const group = isMenuGroupKey(row.group_key) ? row.group_key : defaultGroupKeyOf(path);
    if (!group) {
      ungrouped.push(path);
      continue;
    }
    const bucket = buckets.get(group);
    if (bucket) bucket.push(path);
    else buckets.set(group, [path]);
  }

  const groups: MenuPreviewGroup[] = TEMPLATE_MENU_GROUP_KEYS.filter((key) => buckets.has(key)).map(
    (key) => ({ key, paths: buckets.get(key)! }),
  );
  if (ungrouped.length > 0) groups.push({ key: null, paths: ungrouped });

  return { groups, total, visibleCount: total - hiddenCount, hiddenCount };
}
