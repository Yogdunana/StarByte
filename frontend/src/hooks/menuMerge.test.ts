import { describe, expect, it } from 'vitest';

import {
  applyMenuPreferences,
  mergeMenuTemplate,
  normalizeMenuConfig,
  normalizeMenuPreferences,
} from './menuMerge';
import { menuGroupKeys } from '@/router/menuGroups';

/** 与 routes.tsx 一致的顶层菜单声明顺序（23 项）。 */
const ROUTE_ORDER = [
  '/dashboard',
  '/user',
  '/notification',
  '/member',
  '/interview',
  '/meeting',
  '/activity',
  '/schedule',
  '/knowledge',
  '/announcement',
  '/task',
  '/workflow',
  '/leave',
  '/internship',
  '/finance',
  '/discipline',
  '/contract',
  '/forms',
  '/monitor',
  '/backup',
  '/stats',
  '/files',
  '/system',
];

const makeNodes = () => ROUTE_ORDER.map((key) => ({ key, label: key, icon: null }));

type Row = [path: string, group: string, visible?: boolean];

const cfg = (rows: Row[]) =>
  rows.map(([path, group_key, visible = true]) => ({ path, group_key, visible }));

/** 与迁移 000080 中 default 模板完全一致。 */
const DEFAULT_CFG = cfg([
  ['/dashboard', 'work'],
  ['/notification', 'work'],
  ['/member', 'recruit'],
  ['/interview', 'recruit'],
  ['/discipline', 'recruit'],
  ['/task', 'collab'],
  ['/meeting', 'collab'],
  ['/activity', 'collab'],
  ['/schedule', 'collab'],
  ['/internship', 'collab'],
  ['/announcement', 'collab'],
  ['/knowledge', 'collab'],
  ['/leave', 'collab'],
  ['/files', 'resources'],
  ['/finance', 'resources'],
  ['/contract', 'resources'],
  ['/stats', 'resources'],
  ['/user', 'org'],
  ['/workflow', 'org'],
  ['/forms', 'org'],
  ['/system', 'org'],
  ['/monitor', 'org'],
  ['/backup', 'org'],
]);

/** 与迁移 000080 中 school 模板完全一致（/contract 默认隐藏）。 */
const SCHOOL_CFG = cfg([
  ['/dashboard', 'work'],
  ['/notification', 'work'],
  ['/member', 'recruit'],
  ['/interview', 'recruit'],
  ['/activity', 'recruit'],
  ['/schedule', 'recruit'],
  ['/task', 'collab'],
  ['/meeting', 'collab'],
  ['/announcement', 'collab'],
  ['/knowledge', 'collab'],
  ['/leave', 'collab'],
  ['/internship', 'collab'],
  ['/files', 'resources'],
  ['/stats', 'resources'],
  ['/finance', 'resources'],
  ['/contract', 'resources', false],
  ['/user', 'org'],
  ['/workflow', 'org'],
  ['/forms', 'org'],
  ['/discipline', 'org'],
  ['/system', 'org'],
  ['/monitor', 'org'],
  ['/backup', 'org'],
]);

/** 与迁移 000080 中 enterprise 模板完全一致（面试/活动/纪律处分默认隐藏）。 */
const ENTERPRISE_CFG = cfg([
  ['/dashboard', 'work'],
  ['/notification', 'work'],
  ['/task', 'collab'],
  ['/workflow', 'collab'],
  ['/meeting', 'collab'],
  ['/schedule', 'collab'],
  ['/forms', 'collab'],
  ['/leave', 'collab'],
  ['/contract', 'resources'],
  ['/finance', 'resources'],
  ['/files', 'resources'],
  ['/stats', 'resources'],
  ['/member', 'recruit'],
  ['/internship', 'recruit'],
  ['/interview', 'recruit', false],
  ['/activity', 'recruit', false],
  ['/user', 'org'],
  ['/system', 'org'],
  ['/announcement', 'org'],
  ['/knowledge', 'org'],
  ['/monitor', 'org'],
  ['/backup', 'org'],
  ['/discipline', 'org', false],
]);

const keysOf = (nodes: ReadonlyArray<{ key: string }>) => nodes.map((node) => node.key);

const groupKeysOf = (result: ReturnType<typeof mergeMenuTemplate>) =>
  result.groups.map((group) => group.key);

const bucketOf = (result: ReturnType<typeof mergeMenuTemplate>, key: string | null) =>
  keysOf(result.groups.find((group) => group.key === key)?.nodes ?? []);

describe('mergeMenuTemplate - 无模板回退', () => {
  it('template 为 null 时保持原始顺序与内容', () => {
    const nodes = makeNodes();
    const result = mergeMenuTemplate(nodes, null);

    expect(keysOf(result.nodes)).toEqual(ROUTE_ORDER);
    expect(result.groups.map((group) => group.key)).toEqual([
      'work',
      'recruit',
      'collab',
      'resources',
      'org',
      null,
    ]);
    // 组内顺序沿用节点原顺序（与改造前静态菜单一致）
    expect(bucketOf(result, 'work')).toEqual(['/dashboard', '/notification']);
    expect(bucketOf(result, 'recruit')).toEqual(['/member', '/interview', '/discipline']);
    expect(bucketOf(result, 'collab')).toEqual([
      '/meeting',
      '/knowledge',
      '/announcement',
      '/task',
      '/leave',
      '/internship',
    ]);
    expect(bucketOf(result, 'resources')).toEqual(['/finance', '/contract', '/stats', '/files']);
    expect(bucketOf(result, 'org')).toEqual([
      '/user',
      '/workflow',
      '/forms',
      '/monitor',
      '/backup',
      '/system',
    ]);
    // /activity 与 /schedule 不属于任何分组 → 尾部
    expect(bucketOf(result, null)).toEqual(['/activity', '/schedule']);
  });

  it('template 为 undefined 与空数组时同样回退', () => {
    const nodes = makeNodes();
    const expected = keysOf(mergeMenuTemplate(nodes, null).nodes);

    expect(keysOf(mergeMenuTemplate(nodes, undefined).nodes)).toEqual(expected);
    expect(keysOf(mergeMenuTemplate(nodes, []).nodes)).toEqual(expected);
    expect(groupKeysOf(mergeMenuTemplate(nodes, []))).toEqual([
      'work',
      'recruit',
      'collab',
      'resources',
      'org',
      null,
    ]);
  });
});

describe('mergeMenuTemplate - 三套预置模板', () => {
  it('default 模板决定顺序与分组', () => {
    const result = mergeMenuTemplate(makeNodes(), DEFAULT_CFG);

    expect(keysOf(result.nodes)).toEqual([
      '/dashboard',
      '/notification',
      '/member',
      '/interview',
      '/discipline',
      '/task',
      '/meeting',
      '/activity',
      '/schedule',
      '/internship',
      '/announcement',
      '/knowledge',
      '/leave',
      '/files',
      '/finance',
      '/contract',
      '/stats',
      '/user',
      '/workflow',
      '/forms',
      '/system',
      '/monitor',
      '/backup',
    ]);
    expect(groupKeysOf(result)).toEqual(['work', 'recruit', 'collab', 'resources', 'org']);
    expect(bucketOf(result, 'collab')).toEqual([
      '/task',
      '/meeting',
      '/activity',
      '/schedule',
      '/internship',
      '/announcement',
      '/knowledge',
      '/leave',
    ]);
  });

  it('school 模板隐藏 /contract 并把活动/日程并入成员与招新', () => {
    const result = mergeMenuTemplate(makeNodes(), SCHOOL_CFG);

    expect(keysOf(result.nodes)).not.toContain('/contract');
    expect(result.nodes).toHaveLength(22);
    expect(bucketOf(result, 'recruit')).toEqual([
      '/member',
      '/interview',
      '/activity',
      '/schedule',
    ]);
    expect(groupKeysOf(result)).toEqual(['work', 'recruit', 'collab', 'resources', 'org']);
  });

  it('enterprise 模板隐藏三项并按 collab/resources 前置排序分组', () => {
    const result = mergeMenuTemplate(makeNodes(), ENTERPRISE_CFG);

    expect(keysOf(result.nodes)).not.toContain('/interview');
    expect(keysOf(result.nodes)).not.toContain('/activity');
    expect(keysOf(result.nodes)).not.toContain('/discipline');
    expect(result.nodes).toHaveLength(20);
    expect(groupKeysOf(result)).toEqual(['work', 'collab', 'resources', 'recruit', 'org']);
    expect(bucketOf(result, 'collab')).toEqual([
      '/task',
      '/workflow',
      '/meeting',
      '/schedule',
      '/forms',
      '/leave',
    ]);
  });
});

describe('mergeMenuTemplate - 边界与容错', () => {
  it('临时配置未覆盖的节点按原顺序追加在已配置节点之后', () => {
    const nodes = makeNodes();
    const result = mergeMenuTemplate(nodes, [
      { path: '/task', visible: true, group_key: 'work' },
      { path: '/dashboard', visible: true, group_key: 'work' },
    ]);

    expect(keysOf(result.nodes).slice(0, 2)).toEqual(['/task', '/dashboard']);
    const rest = keysOf(result.nodes).slice(2);
    expect(rest).toEqual(ROUTE_ORDER.filter((path) => path !== '/task' && path !== '/dashboard'));
  });

  it('权限过滤后不存在的路由（越权/已下线）被忽略', () => {
    const nodes = makeNodes().filter((node) => node.key !== '/system' && node.key !== '/backup');
    const result = mergeMenuTemplate(nodes, DEFAULT_CFG);

    expect(keysOf(result.nodes)).not.toContain('/system');
    expect(keysOf(result.nodes)).not.toContain('/backup');
    expect(keysOf(result.nodes)).toHaveLength(nodes.length);
  });

  it('配置里编造的 path 不会创建菜单', () => {
    const nodes = makeNodes();
    const withFake = [
      ...DEFAULT_CFG,
      { path: '/not-exist', visible: true, group_key: 'work' },
      { path: 'https://evil.example.com', visible: true, group_key: 'work' },
    ];
    const result = mergeMenuTemplate(nodes, withFake);

    expect(keysOf(result.nodes)).not.toContain('/not-exist');
    expect(keysOf(result.nodes)).not.toContain('https://evil.example.com');
    expect(keysOf(result.nodes)).toEqual(keysOf(mergeMenuTemplate(nodes, DEFAULT_CFG).nodes));
  });

  it('重复 path 只保留首次出现（后续 visible 不生效）', () => {
    const nodes = makeNodes();
    const result = mergeMenuTemplate(nodes, [
      { path: '/contract', visible: false, group_key: 'resources' },
      { path: '/contract', visible: true, group_key: 'resources' },
    ]);

    expect(keysOf(result.nodes)).not.toContain('/contract');
    expect(new Set(keysOf(result.nodes)).size).toBe(keysOf(result.nodes).length);
  });

  it('visible 非布尔值时按显示处理，不影响其余菜单', () => {
    const nodes = makeNodes();
    const result = mergeMenuTemplate(nodes, [
      { path: '/contract', visible: 'false', group_key: 'resources' },
      { path: '/interview', visible: 0, group_key: 'recruit' },
      { path: '/member', visible: null, group_key: 'recruit' },
    ]);

    expect(keysOf(result.nodes)).toContain('/contract');
    expect(keysOf(result.nodes)).toContain('/interview');
    expect(keysOf(result.nodes)).toContain('/member');
    expect(keysOf(result.nodes)).toHaveLength(nodes.length);
  });

  it('非法 group_key 回退到节点默认分组', () => {
    const nodes = makeNodes();
    const result = mergeMenuTemplate(nodes, [
      { path: '/contract', visible: true, group_key: 'not-a-group' },
      { path: '/task', visible: true, group_key: 123 },
    ]);

    expect(bucketOf(result, 'resources')).toContain('/contract');
    expect(bucketOf(result, 'collab')).toContain('/task');
    expect(
      result.groups.every((group) => group.key === null || menuGroupKeys().includes(group.key)),
    ).toBe(true);
  });

  it('空分组不输出；全部隐藏时输出为空', () => {
    const nodes = makeNodes();
    const allHidden = DEFAULT_CFG.map((item) => ({ ...item, visible: false }));
    const result = mergeMenuTemplate(nodes, allHidden);

    expect(result.nodes).toEqual([]);
    expect(result.groups).toEqual([]);
  });

  it('输出不含重复 key', () => {
    const nodes = makeNodes();
    const result = mergeMenuTemplate(nodes, DEFAULT_CFG);
    const keys = keysOf(result.nodes);

    expect(new Set(keys).size).toBe(keys.length);
    for (const group of result.groups) {
      expect(new Set(keysOf(group.nodes)).size).toBe(group.nodes.length);
    }
  });
});

describe('mergeMenuTemplate - 不可变性', () => {
  it('不修改入参节点与配置对象', () => {
    const nodes = makeNodes();
    const config = DEFAULT_CFG.map((item) => ({ ...item }));
    const nodesBefore = JSON.stringify(nodes);
    const configBefore = JSON.stringify(config);

    const result = mergeMenuTemplate(nodes, config);

    expect(JSON.stringify(nodes)).toBe(nodesBefore);
    expect(JSON.stringify(config)).toBe(configBefore);
    // 节点对象本身被复用（浅拷贝，不改写）
    expect(result.nodes[0]).toBe(nodes.find((node) => node.key === result.nodes[0]!.key));
    expect(result.nodes).not.toBe(nodes);
  });

  it('返回的数组与入参数组相互独立', () => {
    const nodes = makeNodes();
    const result = mergeMenuTemplate(nodes, null);
    result.nodes.push({ key: '/injected', label: 'x', icon: null });

    expect(nodes.map((node) => node.key)).toEqual(ROUTE_ORDER);
  });
});

describe('normalizeMenuConfig', () => {
  it('过滤非法项并按白名单去重', () => {
    const normalized = normalizeMenuConfig(
      [
        { path: '/task', visible: 'yes', group_key: 'work' },
        { path: '/task', visible: false, group_key: 'collab' },
        { path: '/unknown', visible: true },
        null,
        'oops',
        42,
      ],
      ['/task'],
    );

    // 首次出现生效：visible 非布尔 → true；group_key 合法保留；后续重复项被丢弃
    expect(normalized).toEqual([{ path: '/task', visible: true, group_key: 'work' }]);
  });

  it('非数组输入返回空数组', () => {
    expect(normalizeMenuConfig(null, ['/task'])).toEqual([]);
    expect(normalizeMenuConfig({ path: '/task' } as never, ['/task'])).toEqual([]);
  });
});

describe('applyMenuPreferences - 个人偏好', () => {
  const pref = (menu_code: string, enabled: boolean, sort_order: number) => ({
    menu_code,
    enabled,
    sort_order,
  });

  it('无个人偏好时与 mergeMenuTemplate 结果完全一致', () => {
    for (const config of [null, DEFAULT_CFG, SCHOOL_CFG]) {
      const template = mergeMenuTemplate(makeNodes(), config);
      const withPrefs = applyMenuPreferences(makeNodes(), config, []);

      expect(keysOf(withPrefs.nodes)).toEqual(keysOf(template.nodes));
      expect(withPrefs.groups.map((group) => group.key)).toEqual(
        template.groups.map((group) => group.key),
      );
    }
  });

  it('偏好 enabled=false 隐藏菜单，enabled=true 可打开模板默认隐藏的菜单', () => {
    // SCHOOL_CFG 中 /contract 模板默认隐藏
    const result = applyMenuPreferences(makeNodes(), SCHOOL_CFG, [
      pref('/contract', true, 1),
      pref('/finance', false, 2),
    ]);

    expect(keysOf(result.nodes)).toContain('/contract');
    expect(keysOf(result.nodes)).not.toContain('/finance');
  });

  it('偏好内的菜单按 sort_order 排在前，其余沿用模板顺序', () => {
    const result = applyMenuPreferences(makeNodes(), DEFAULT_CFG, [
      pref('/leave', true, 2),
      pref('/task', true, 1),
    ]);

    expect(keysOf(result.nodes).slice(0, 2)).toEqual(['/task', '/leave']);
    // 其余菜单顺序与模板一致（去掉已提前的两项）
    const expectedRest = keysOf(mergeMenuTemplate(makeNodes(), DEFAULT_CFG).nodes).filter(
      (key) => key !== '/task' && key !== '/leave',
    );
    expect(keysOf(result.nodes).slice(2)).toEqual(expectedRest);
  });

  it('偏好无法创造菜单，也无法打开不在权限节点内的菜单', () => {
    const nodes = makeNodes().filter((node) => node.key !== '/finance');
    const result = applyMenuPreferences(nodes, DEFAULT_CFG, [
      pref('/finance', true, 1),
      pref('/not-exist', true, 2),
    ]);

    expect(keysOf(result.nodes)).not.toContain('/finance');
    expect(keysOf(result.nodes)).not.toContain('/not-exist');
    expect(keysOf(result.nodes)).toHaveLength(nodes.length);
  });

  it('全部菜单被个人偏好关闭时输出为空', () => {
    const all = makeNodes().map((node, index) => pref(node.key, false, index + 1));
    const result = applyMenuPreferences(makeNodes(), null, all);

    expect(result.nodes).toEqual([]);
    expect(result.groups).toEqual([]);
  });

  it('非法偏好条目被忽略（非对象 / 缺 menu_code / 重复）', () => {
    const result = applyMenuPreferences(makeNodes(), DEFAULT_CFG, [
      null,
      'oops',
      { enabled: false, sort_order: 1 },
      pref('/task', true, 1),
      pref('/task', false, 2),
    ]);

    expect(keysOf(result.nodes)).toContain('/task');
    expect(keysOf(result.nodes)).toHaveLength(
      keysOf(mergeMenuTemplate(makeNodes(), DEFAULT_CFG).nodes).length,
    );
  });

  it('不修改入参节点、配置与偏好', () => {
    const nodes = makeNodes();
    const config = DEFAULT_CFG.map((item) => ({ ...item }));
    const preferences = [pref('/task', false, 1)];
    const before = JSON.stringify([nodes, config, preferences]);

    applyMenuPreferences(nodes, config, preferences);

    expect(JSON.stringify([nodes, config, preferences])).toBe(before);
  });
});

describe('normalizeMenuPreferences', () => {
  it('非数组返回空数组，非法字段按默认值处理', () => {
    expect(normalizeMenuPreferences(null)).toEqual([]);
    expect(normalizeMenuPreferences({ menu_code: '/task' } as never)).toEqual([]);
    expect(
      normalizeMenuPreferences([
        { menu_code: '/task', enabled: 'yes', sort_order: 'first' },
        { menu_code: '', enabled: true, sort_order: 1 },
      ]),
    ).toEqual([{ menu_code: '/task', enabled: true, sort_order: Number.MAX_SAFE_INTEGER }]);
  });
});
