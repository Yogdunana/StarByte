import { describe, expect, it } from 'vitest';

import {
  buildMenuPrefsRows,
  hasMenuPrefsChanges,
  moveMenuPrefsRow,
  toPreferencePayload,
} from './menuPrefsModel';

const NODES = [{ key: '/dashboard' }, { key: '/member' }, { key: '/task' }];

const CONFIG = [
  { path: '/member', visible: true, group_key: 'recruit' },
  { path: '/dashboard', visible: false, group_key: 'work' },
  { path: '/task', visible: true, group_key: 'collab' },
];

describe('buildMenuPrefsRows', () => {
  it('按模板顺序展开全部菜单，并保留模板默认隐藏标记', () => {
    const rows = buildMenuPrefsRows(NODES, CONFIG, []);

    expect(rows.map((row) => row.menuCode)).toEqual(['/member', '/dashboard', '/task']);
    expect(rows.map((row) => row.templateVisible)).toEqual([true, false, true]);
    expect(rows.map((row) => row.enabled)).toEqual([true, false, true]);
    expect(rows.map((row) => row.inTemplate)).toEqual([true, true, true]);
  });

  it('无模板配置时按权限节点原顺序，全部默认显示', () => {
    const rows = buildMenuPrefsRows(NODES, null, null);

    expect(rows.map((row) => row.menuCode)).toEqual(['/dashboard', '/member', '/task']);
    expect(rows.every((row) => row.enabled && row.templateVisible && !row.inTemplate)).toBe(true);
  });

  it('偏好覆盖显隐与顺序，并忽略已失效的菜单', () => {
    const rows = buildMenuPrefsRows(NODES, CONFIG, [
      { menu_code: '/task', enabled: true, sort_order: 1 },
      { menu_code: '/dashboard', enabled: true, sort_order: 2 },
      { menu_code: '/gone', enabled: true, sort_order: 3 },
    ]);

    expect(rows.map((row) => row.menuCode)).toEqual(['/task', '/dashboard', '/member']);
    // 模板默认隐藏的 /dashboard 被个人偏好打开
    expect(rows[1]).toMatchObject({
      menuCode: '/dashboard',
      enabled: true,
      templateVisible: false,
    });
    expect(rows.some((row) => row.menuCode === '/gone')).toBe(false);
  });
});

describe('toPreferencePayload', () => {
  it('按当前行号生成从 1 递增的 sort_order', () => {
    const rows = buildMenuPrefsRows(NODES, CONFIG, []);
    expect(toPreferencePayload(rows)).toEqual([
      { menu_code: '/member', enabled: true, sort_order: 1 },
      { menu_code: '/dashboard', enabled: false, sort_order: 2 },
      { menu_code: '/task', enabled: true, sort_order: 3 },
    ]);
  });

  it('不在当前模板中的菜单不提交（后端会以 36002 拒绝）', () => {
    const nodes = [...NODES, { key: '/settings/menu-prefs' }];
    const rows = buildMenuPrefsRows(nodes, CONFIG, []);
    const codes = toPreferencePayload(rows).map((item) => item.menu_code);
    expect(codes).toEqual(['/member', '/dashboard', '/task']);
    expect(codes).not.toContain('/settings/menu-prefs');
  });

  it('没有激活模板时不产生可提交项', () => {
    expect(toPreferencePayload(buildMenuPrefsRows(NODES, null, []))).toEqual([]);
  });
});

describe('hasMenuPrefsChanges', () => {
  it('内容完全一致时为 false，顺序或显隐变化时为 true', () => {
    const baseline = buildMenuPrefsRows(NODES, CONFIG, []);
    const same = buildMenuPrefsRows(NODES, CONFIG, []);

    expect(hasMenuPrefsChanges(same, baseline)).toBe(false);

    const toggled = moveMenuPrefsRow(baseline, 1, 'up');
    expect(hasMenuPrefsChanges(toggled, baseline)).toBe(true);

    const hidden = baseline.map((row, index) =>
      index === 0 ? { ...row, enabled: !row.enabled } : row,
    );
    expect(hasMenuPrefsChanges(hidden, baseline)).toBe(true);
  });
});

describe('moveMenuPrefsRow', () => {
  it('与相邻行交换，越界时保持原顺序且不修改入参', () => {
    const rows = buildMenuPrefsRows(NODES, CONFIG, []);
    const before = JSON.stringify(rows);

    expect(moveMenuPrefsRow(rows, 1, 'up').map((row) => row.menuCode)).toEqual([
      '/dashboard',
      '/member',
      '/task',
    ]);
    expect(moveMenuPrefsRow(rows, 1, 'down').map((row) => row.menuCode)).toEqual([
      '/member',
      '/task',
      '/dashboard',
    ]);
    expect(moveMenuPrefsRow(rows, 0, 'up').map((row) => row.menuCode)).toEqual(
      rows.map((row) => row.menuCode),
    );
    expect(moveMenuPrefsRow(rows, 2, 'down').map((row) => row.menuCode)).toEqual(
      rows.map((row) => row.menuCode),
    );
    expect(JSON.stringify(rows)).toBe(before);
  });
});
