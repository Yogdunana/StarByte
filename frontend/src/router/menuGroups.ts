import { tx } from '@/i18n/text';

/**
 * 模板 menu_config 元素（与后端 dto.MenuConfigItem 对齐）。
 *
 * 字段故意保持宽松：后端数据可能被人工编辑，运行时由 menuMerge 做类型守卫。
 */
export interface MenuConfigItem {
  path: string;
  visible?: boolean | null;
  group_key?: string | null;
}

/** 合法菜单分组 key（与后端 menu_config.group_key 白名单一致）。 */
export type MenuGroupKey = 'work' | 'recruit' | 'collab' | 'resources' | 'org';

export interface MenuGroupDef {
  key: MenuGroupKey;
  /** 该分组的默认成员（顶层菜单 path）。 */
  paths: readonly string[];
}

/**
 * 侧栏分组定义：从 useMenu.tsx 原有硬编码 sections 提取。
 *
 * 数组顺序即「无模板时」的分组渲染顺序。
 * 注意：分组本身不决定组内顺序，组内顺序由节点自身顺序给出。
 */
export const MENU_GROUPS: readonly MenuGroupDef[] = [
  { key: 'work', paths: ['/dashboard', '/notification'] },
  { key: 'recruit', paths: ['/member', '/interview', '/discipline'] },
  {
    key: 'collab',
    paths: ['/task', '/meeting', '/internship', '/announcement', '/knowledge', '/leave'],
  },
  { key: 'resources', paths: ['/files', '/finance', '/contract', '/stats'] },
  {
    key: 'org',
    paths: [
      '/user',
      '/workflow',
      '/forms',
      '/system',
      '/monitor',
      '/backup',
      '/settings/menu-prefs',
    ],
  },
];

const GROUP_BY_PATH: ReadonlyMap<string, MenuGroupKey> = new Map(
  MENU_GROUPS.flatMap((group) => group.paths.map((path) => [path, group.key] as const)),
);

const GROUP_KEYS: ReadonlySet<string> = new Set(MENU_GROUPS.map((group) => group.key));

/**
 * 分组标题：沿用原有 tx() 文案（保证 i18n 校验与切语言后刷新）。
 * 值必须是函数，调用时才翻译，避免模块加载期固化语言。
 */
const LABEL_BY_KEY: Record<MenuGroupKey, () => string> = {
  work: () => tx('我的工作'),
  recruit: () => tx('成员与招新'),
  collab: () => tx('协作与活动'),
  resources: () => tx('资源与财务'),
  org: () => tx('组织与系统'),
};

/** 判断任意值是否为合法 group_key。 */
export function isMenuGroupKey(value: unknown): value is MenuGroupKey {
  return typeof value === 'string' && GROUP_KEYS.has(value);
}

/**
 * 节点未配置 group_key 时的默认分组。
 * 返回 undefined 表示该菜单不属于任何分组（渲染时追加在分组之后）。
 */
export function defaultGroupKeyOf(path: string): MenuGroupKey | undefined {
  return GROUP_BY_PATH.get(path);
}

/** 分组标题（已按当前语言翻译）。 */
export function menuGroupLabel(key: MenuGroupKey): string {
  return LABEL_BY_KEY[key]();
}

/** 合法 group_key 列表（供管理页下拉等场景使用）。 */
export function menuGroupKeys(): MenuGroupKey[] {
  return MENU_GROUPS.map((group) => group.key);
}

/** 模板配置项的语义别名。 */
export type MenuTemplateEntry = MenuConfigItem;
