import {
  MENU_GROUPS,
  defaultGroupKeyOf,
  isMenuGroupKey,
  type MenuConfigItem,
  type MenuGroupKey,
} from '@/router/menuGroups';

/** 参与合并的最小节点结构（真实节点还带 icon/label/children，这里只约束 key）。 */
export interface MergeableMenuNode {
  key: string;
}

/** 分组结果：key=null 表示未分组，渲染时追加在分组之后。 */
export interface MenuGroupBucket<N extends MergeableMenuNode> {
  key: MenuGroupKey | null;
  nodes: N[];
}

export interface MenuMergeResult<N extends MergeableMenuNode> {
  /** 已应用模板显隐与排序的最终节点顺序。 */
  nodes: N[];
  /** 按首次出现顺序排列的分组；未分组恒在最后；空分组不输出。 */
  groups: MenuGroupBucket<N>[];
}

export interface MenuMergeOptions {
  /** path → 默认分组；默认使用 menuGroups 的静态映射。 */
  groupOf?: (path: string) => MenuGroupKey | undefined;
}

interface NormalizedEntry {
  path: string;
  visible: boolean;
  group?: MenuGroupKey;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/**
 * 归一化模板配置：
 * - 非数组 → 视为无配置；
 * - 非对象元素、path 非字符串、path 不在权限过滤后的节点集内 → 忽略（白名单，防止模板创造菜单）；
 * - 重复 path 只保留首次出现；
 * - visible 仅接受布尔值，其它类型按「显示」处理；
 * - group_key 必须是合法枚举，否则交由默认分组。
 */
function normalizeEntries(
  menuConfig: readonly unknown[] | null | undefined,
  allowedPaths: ReadonlySet<string>,
): NormalizedEntry[] {
  if (!Array.isArray(menuConfig)) return [];

  const seen = new Set<string>();
  const entries: NormalizedEntry[] = [];

  for (const item of menuConfig) {
    if (!isRecord(item)) continue;
    const { path } = item;
    if (typeof path !== 'string' || !allowedPaths.has(path)) continue;
    if (seen.has(path)) continue;
    seen.add(path);

    const visible = typeof item.visible === 'boolean' ? item.visible : true;
    const group = isMenuGroupKey(item.group_key) ? item.group_key : undefined;
    entries.push({ path, visible, group });
  }

  return entries;
}

/** 无模板时的分组：按 MENU_GROUPS 声明顺序，未分组项追加在最后。 */
function bucketByDeclarationOrder<N extends MergeableMenuNode>(
  nodes: readonly N[],
  groupOf: (path: string) => MenuGroupKey | undefined,
): MenuGroupBucket<N>[] {
  const byGroup = new Map<MenuGroupKey, N[]>();
  const tail: N[] = [];

  for (const node of nodes) {
    const group = groupOf(node.key);
    if (group) {
      const bucket = byGroup.get(group);
      if (bucket) bucket.push(node);
      else byGroup.set(group, [node]);
    } else {
      tail.push(node);
    }
  }

  const buckets: MenuGroupBucket<N>[] = MENU_GROUPS.filter((def) => byGroup.has(def.key)).map(
    (def) => ({ key: def.key, nodes: byGroup.get(def.key)! }),
  );
  if (tail.length > 0) buckets.push({ key: null, nodes: tail });
  return buckets;
}

/**
 * 应用工作空间模板的菜单配置（纯函数，不修改入参）。
 *
 * 规则（与阶段 3.2.1 需求逐条对应）：
 * 1. 只允许「已通过权限过滤的节点」进入模板（白名单）；
 * 2. 重复 path 保留首次；
 * 3. visible 仅接受布尔值，非法类型视为显示；
 * 4. 最终顺序 = 模板数组顺序 + 未配置节点按原顺序追加；
 * 5. 合法 group_key 才改变分组，否则回退节点默认分组；
 * 6. 空分组不输出，未分组项恒在最后；
 * 7. 输出不含重复 key；
 * 8. 无模板 / 配置全部无效时，顺序与内容与入参完全一致。
 */
export function mergeMenuTemplate<N extends MergeableMenuNode>(
  nodes: readonly N[],
  menuConfig: readonly unknown[] | null | undefined,
  options: MenuMergeOptions = {},
): MenuMergeResult<N> {
  const groupOf = options.groupOf ?? defaultGroupKeyOf;
  const allowedPaths = new Set(nodes.map((node) => node.key));
  const entries = normalizeEntries(menuConfig, allowedPaths);

  // 无有效配置 → 完全回退原始顺序与内容（含分组顺序）
  if (entries.length === 0) {
    return { nodes: nodes.slice(), groups: bucketByDeclarationOrder(nodes, groupOf) };
  }

  const nodeByKey = new Map(nodes.map((node) => [node.key, node] as const));
  const configured = new Set(entries.map((entry) => entry.path));

  const ordered: N[] = [];
  const emitted = new Set<string>();
  const resolvedGroup = new Map<string, MenuGroupKey | undefined>();

  const push = (node: N, group: MenuGroupKey | undefined) => {
    if (emitted.has(node.key)) return;
    emitted.add(node.key);
    ordered.push(node);
    resolvedGroup.set(node.key, group);
  };

  // 1) 模板中可见的节点，按数组顺序
  for (const entry of entries) {
    if (!entry.visible) continue;
    const node = nodeByKey.get(entry.path);
    if (!node) continue;
    push(node, entry.group ?? groupOf(entry.path));
  }

  // 2) 未配置（且未被模板隐藏）的节点，按原顺序追加
  for (const node of nodes) {
    if (configured.has(node.key)) continue;
    push(node, groupOf(node.key));
  }

  // 3) 分组：按首次出现顺序；未分组恒在最后；空分组天然不出现
  const buckets: MenuGroupBucket<N>[] = [];
  const bucketIndex = new Map<MenuGroupKey | null, MenuGroupBucket<N>>();
  let tail: MenuGroupBucket<N> | undefined;

  for (const node of ordered) {
    const group = resolvedGroup.get(node.key) ?? null;
    let bucket = bucketIndex.get(group);
    if (!bucket) {
      bucket = { key: group, nodes: [] };
      bucketIndex.set(group, bucket);
      if (group === null) tail = bucket;
      else buckets.push(bucket);
    }
    bucket.nodes.push(node);
  }
  if (tail) buckets.push(tail);

  return { nodes: ordered, groups: buckets };
}

/** 模板展开后的单个菜单：模板顺序 + 模板默认可见性。 */
export interface TemplateMenuEntry {
  menu_code: string;
  /** 模板默认是否显示（visible=false 表示模板默认隐藏，个人偏好可覆盖）。 */
  visible: boolean;
  /** 是否出现在模板 menu_config 中（false = 未配置，沿用默认显示）。 */
  inTemplate: boolean;
  group?: MenuGroupKey;
}

/**
 * 按「模板顺序」展开全部节点（纯函数，不修改入参）。
 *
 * 与 mergeMenuTemplate 的排序规则一致：先按 menu_config 数组顺序，再按原顺序追加未配置节点。
 * 区别：模板隐藏项不会被丢弃，而是带 `visible:false` 返回，供菜单设置页展示并标记。
 */
export function templateMenuEntries<N extends MergeableMenuNode>(
  nodes: readonly N[],
  menuConfig: readonly unknown[] | null | undefined,
  options: MenuMergeOptions = {},
): TemplateMenuEntry[] {
  const groupOf = options.groupOf ?? defaultGroupKeyOf;
  const allowedPaths = new Set(nodes.map((node) => node.key));
  const entries = normalizeEntries(menuConfig, allowedPaths);
  const configured = new Set(entries.map((entry) => entry.path));

  const result: TemplateMenuEntry[] = entries.map((entry) => ({
    menu_code: entry.path,
    visible: entry.visible,
    inTemplate: true,
    group: entry.group ?? groupOf(entry.path),
  }));
  for (const node of nodes) {
    if (configured.has(node.key)) continue;
    result.push({
      menu_code: node.key,
      visible: true,
      inTemplate: false,
      group: groupOf(node.key),
    });
  }
  return result;
}

/** 个人菜单偏好条目（与后端 dto.MenuPreference 对齐）。 */
export interface MenuPreferenceEntry {
  menu_code: string;
  enabled: boolean;
  sort_order: number;
}

/**
 * 归一化个人偏好：非数组 → 视为无偏好；menu_code 非字符串/重复 → 忽略；
 * enabled 仅接受布尔值（非法按显示处理）；sort_order 非法 → 排到最后。
 */
export function normalizeMenuPreferences(
  preferences: readonly unknown[] | null | undefined,
): MenuPreferenceEntry[] {
  if (!Array.isArray(preferences)) return [];

  const seen = new Set<string>();
  const result: MenuPreferenceEntry[] = [];
  for (const item of preferences) {
    if (!isRecord(item)) continue;
    const code = item.menu_code;
    if (typeof code !== 'string' || !code || seen.has(code)) continue;
    seen.add(code);
    result.push({
      menu_code: code,
      enabled: typeof item.enabled === 'boolean' ? item.enabled : true,
      sort_order:
        typeof item.sort_order === 'number' && Number.isFinite(item.sort_order)
          ? item.sort_order
          : Number.MAX_SAFE_INTEGER,
    });
  }
  return result;
}

/**
 * 在模板基础上应用个人偏好（纯函数，不修改入参）。
 *
 * 规则：
 * 1. 白名单：只承认「已通过权限过滤的节点」，个人偏好无法创造或越权打开菜单；
 * 2. 可见性：偏好 enabled 覆盖模板 visible，未出现在偏好里的菜单沿用模板默认；
 * 3. 顺序：偏好内的菜单按 sort_order 排列在前，其余菜单沿用模板顺序；
 * 4. 无模板且无偏好时，顺序与分组与 mergeMenuTemplate 完全一致（回退静态顺序）。
 */
export function applyMenuPreferences<N extends MergeableMenuNode>(
  nodes: readonly N[],
  menuConfig: readonly unknown[] | null | undefined,
  preferences: readonly unknown[] | null | undefined,
  options: MenuMergeOptions = {},
): MenuMergeResult<N> {
  const groupOf = options.groupOf ?? defaultGroupKeyOf;
  const allowedPaths = new Set(nodes.map((node) => node.key));
  const entries = normalizeEntries(menuConfig, allowedPaths);
  const prefs = normalizeMenuPreferences(preferences).filter((pref) =>
    allowedPaths.has(pref.menu_code),
  );

  if (entries.length === 0 && prefs.length === 0) {
    return { nodes: nodes.slice(), groups: bucketByDeclarationOrder(nodes, groupOf) };
  }

  const nodeByKey = new Map(nodes.map((node) => [node.key, node] as const));
  const configured = new Set(entries.map((entry) => entry.path));
  const base: TemplateMenuEntry[] = entries.map((entry) => ({
    menu_code: entry.path,
    visible: entry.visible,
    inTemplate: true,
    group: entry.group ?? groupOf(entry.path),
  }));
  for (const node of nodes) {
    if (configured.has(node.key)) continue;
    base.push({ menu_code: node.key, visible: true, inTemplate: false, group: groupOf(node.key) });
  }

  const baseByCode = new Map(base.map((item) => [item.menu_code, item] as const));
  const prefByCode = new Map(prefs.map((pref) => [pref.menu_code, pref] as const));

  const ordered: TemplateMenuEntry[] = [];
  const emitted = new Set<string>();
  const push = (item: TemplateMenuEntry) => {
    if (emitted.has(item.menu_code)) return;
    emitted.add(item.menu_code);
    ordered.push(item);
  };

  // 1) 偏好内菜单按个人顺序
  const personal = prefs
    .filter((pref) => baseByCode.has(pref.menu_code))
    .slice()
    .sort((a, b) => a.sort_order - b.sort_order);
  for (const pref of personal) {
    const item = baseByCode.get(pref.menu_code);
    if (item) push(item);
  }
  // 2) 其余菜单沿用模板顺序
  for (const item of base) {
    if (prefByCode.has(item.menu_code)) continue;
    push(item);
  }

  // 3) 可见性与分组
  const resultNodes: N[] = [];
  const buckets: MenuGroupBucket<N>[] = [];
  const bucketIndex = new Map<MenuGroupKey | null, MenuGroupBucket<N>>();
  let tail: MenuGroupBucket<N> | undefined;

  for (const item of ordered) {
    const pref = prefByCode.get(item.menu_code);
    const visible = pref ? pref.enabled : item.visible;
    if (!visible) continue;
    const node = nodeByKey.get(item.menu_code);
    if (!node) continue;
    resultNodes.push(node);

    const group = item.group ?? null;
    let bucket = bucketIndex.get(group);
    if (!bucket) {
      bucket = { key: group, nodes: [] };
      bucketIndex.set(group, bucket);
      if (group === null) tail = bucket;
      else buckets.push(bucket);
    }
    bucket.nodes.push(node);
  }
  if (tail) buckets.push(tail);

  return { nodes: resultNodes, groups: buckets };
}

/** 将模板配置规范化后的条目（导出以便测试与调试）。 */
export function normalizeMenuConfig(
  menuConfig: readonly unknown[] | null | undefined,
  allowedPaths: Iterable<string>,
): MenuConfigItem[] {
  return normalizeEntries(menuConfig, new Set(allowedPaths)).map((entry) => ({
    path: entry.path,
    visible: entry.visible,
    group_key: entry.group ?? null,
  }));
}
