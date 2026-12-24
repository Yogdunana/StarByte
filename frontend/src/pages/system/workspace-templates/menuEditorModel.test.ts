import { describe, expect, it } from 'vitest';

import type { WorkspaceTemplate } from '@/api/workspace';
import {
  CODE_PATTERN,
  GROUP_KEY_PATTERN,
  MAX_MENU_CONFIG_ITEMS,
  MENU_PATH_WHITELIST,
  buildMenuPreview,
  canMove,
  fromTemplate,
  moveRows,
  runeLength,
  toCreateInput,
  toUpdateInput,
  type MenuConfigRow,
} from './menuEditorModel';

describe('menuEditorModel', () => {
  it('从路由表推导出的白名单包含已知顶层菜单且不含通配/隐藏路由', () => {
    expect(MENU_PATH_WHITELIST).toContain('/dashboard');
    expect(MENU_PATH_WHITELIST).toContain('/member');
    expect(MENU_PATH_WHITELIST).toContain('/system');
    // 结构性路由不应进入白名单
    expect(MENU_PATH_WHITELIST).not.toContain('/403');
    expect(MENU_PATH_WHITELIST).not.toContain('/*');
    // 数量与菜单渲染层一致
    expect(MENU_PATH_WHITELIST.length).toBeGreaterThan(20);
  });

  it('runeLength 按 Unicode 码点计数，与后端 len([]rune) 对齐', () => {
    expect(runeLength('')).toBe(0);
    expect(runeLength('abc')).toBe(3);
    expect(runeLength('模板')).toBe(2);
    expect(runeLength('a🎉b')).toBe(3);
  });

  it('fromTemplate 兼容 menu_config 为 null 与 group_key 为 null', () => {
    const tpl = {
      id: 'x',
      code: 'c',
      name: 'n',
      description: null,
      is_system: false,
      is_active: false,
      menu_config: null,
      created_by: null,
      created_at: '',
      updated_at: '',
    } as WorkspaceTemplate;
    expect(fromTemplate(tpl).menu_config).toEqual([]);
    expect(fromTemplate(tpl).description).toBe('');

    const tpl2 = {
      ...tpl,
      menu_config: [{ path: '/task', visible: false, group_key: null }],
    } as WorkspaceTemplate;
    expect(fromTemplate(tpl2).menu_config).toEqual([
      { path: '/task', visible: false, group_key: '' },
    ]);
  });

  it('toCreateInput 去除首尾空白，空描述省略，且绝不包含 is_system / is_active', () => {
    const input = toCreateInput({
      code: '  tpl  ',
      name: '  名称  ',
      description: '   ',
      menu_config: [{ path: '/dashboard', visible: true, group_key: 'work' }],
    });
    expect(input.code).toBe('tpl');
    expect(input.name).toBe('名称');
    expect(input.description).toBeUndefined();
    expect(input).not.toHaveProperty('is_system');
    expect(input).not.toHaveProperty('is_active');
    expect(input.menu_config).toEqual([{ path: '/dashboard', visible: true, group_key: 'work' }]);
  });

  it('toCreateInput 将空 group_key 归一为 null', () => {
    const input = toCreateInput({
      code: 'tpl',
      name: 'n',
      description: '',
      menu_config: [{ path: '/task', visible: true, group_key: '' }],
    });
    expect(input.menu_config[0].group_key).toBeNull();
  });

  it('toUpdateInput 不含 code，且始终提交 name / description / menu_config', () => {
    const input = toUpdateInput({
      code: 'should-not-send',
      name: '新名',
      description: '新描述',
      menu_config: [{ path: '/member', visible: false, group_key: '' }],
    });
    expect(input).not.toHaveProperty('code');
    expect(input.name).toBe('新名');
    expect(input.description).toBe('新描述');
    expect(input.menu_config).toEqual([{ path: '/member', visible: false, group_key: null }]);
  });

  it('正则与数量上限与后端常量保持一致', () => {
    expect(CODE_PATTERN.test('a')).toBe(true);
    expect(CODE_PATTERN.test('1-2_3')).toBe(true);
    expect(CODE_PATTERN.test('-bad')).toBe(false);
    expect(CODE_PATTERN.test('bad code')).toBe(false);
    expect(GROUP_KEY_PATTERN.test('work')).toBe(true);
    expect(GROUP_KEY_PATTERN.test('Bad')).toBe(false);
    expect(MAX_MENU_CONFIG_ITEMS).toBe(200);
  });
});

describe('canMove / moveRows 排序', () => {
  it('首项不能上移、末项不能下移，中间项双向可移', () => {
    expect(canMove(0, 3, 'up')).toBe(false);
    expect(canMove(0, 3, 'down')).toBe(true);
    expect(canMove(2, 3, 'up')).toBe(true);
    expect(canMove(2, 3, 'down')).toBe(false);
    expect(canMove(1, 3, 'up')).toBe(true);
    expect(canMove(1, 3, 'down')).toBe(true);
    // 单行时两个方向都不可移
    expect(canMove(0, 1, 'up')).toBe(false);
    expect(canMove(0, 1, 'down')).toBe(false);
    // 越界索引不可移
    expect(canMove(-1, 3, 'up')).toBe(false);
    expect(canMove(3, 3, 'up')).toBe(false);
  });

  it('上移与下移都是与相邻项交换，且不修改入参', () => {
    const rows = ['a', 'b', 'c'];
    const up = moveRows(rows, 1, 'up');
    expect(up).toEqual(['b', 'a', 'c']);
    expect(rows).toEqual(['a', 'b', 'c']);

    const down = moveRows(rows, 1, 'down');
    expect(down).toEqual(['a', 'c', 'b']);
  });

  it('越界移动返回内容相同的新数组（不抛错、不改原数组）', () => {
    const rows = ['a', 'b'];
    const same = moveRows(rows, 0, 'up');
    expect(same).toEqual(['a', 'b']);
    expect(same).not.toBe(rows);
  });
});

describe('buildMenuPreview 预览构建', () => {
  const row = (path: string, visible = true, group_key = ''): MenuConfigRow => ({
    path,
    visible,
    group_key,
  });

  it('隐式默认分组：group_key 为空时回退到 MENU_GROUPS 的默认分组', () => {
    const preview = buildMenuPreview([row('/dashboard'), row('/member')]);
    expect(preview.groups.map((g) => g.key)).toEqual(['work', 'recruit']);
    expect(preview.groups[0].paths).toEqual(['/dashboard']);
  });

  it('分组顺序恒等于 MENU_GROUPS 声明顺序，未分组恒在最后', () => {
    // 传入顺序故意与声明顺序相反
    const preview = buildMenuPreview([
      row('/activity'),
      row('/system'),
      row('/dashboard'),
      row('/files'),
    ]);
    expect(preview.groups.map((g) => g.key)).toEqual(['work', 'resources', 'org', null]);
    expect(preview.groups[3].paths).toEqual(['/activity']);
  });

  it('同一分组内保持配置顺序（排序即改顺序）', () => {
    const preview = buildMenuPreview([row('/notification'), row('/dashboard')]);
    expect(preview.groups[0].paths).toEqual(['/notification', '/dashboard']);
  });

  it('隐藏项不进入任何分组，但计入 hiddenCount 与 total', () => {
    const preview = buildMenuPreview([
      row('/dashboard'),
      row('/task', false),
      row('/meeting', false, 'collab'),
    ]);
    expect(preview.total).toBe(3);
    expect(preview.hiddenCount).toBe(2);
    expect(preview.visibleCount).toBe(1);
    // /task 默认属 work，但已隐藏，因此 work 组只剩 /dashboard
    expect(preview.groups).toEqual([{ key: 'work', paths: ['/dashboard'] }]);
  });

  it('全部隐藏时 visibleCount 为 0 且无任何分组', () => {
    const preview = buildMenuPreview([row('/dashboard', false), row('/task', false)]);
    expect(preview.visibleCount).toBe(0);
    expect(preview.hiddenCount).toBe(2);
    expect(preview.groups).toEqual([]);
  });

  it('兼容 null / 空数组 / 空 path / 重复 path', () => {
    expect(buildMenuPreview(null).groups).toEqual([]);
    expect(buildMenuPreview([]).total).toBe(0);
    expect(buildMenuPreview([row('')]).total).toBe(0);
    // 重复 path 只计首次
    const dup = buildMenuPreview([row('/dashboard'), row('/dashboard')]);
    expect(dup.total).toBe(1);
    expect(dup.groups[0].paths).toEqual(['/dashboard']);
  });

  it('非法 group_key 回退默认分组，不产生任意分组', () => {
    const preview = buildMenuPreview([row('/dashboard', true, 'custom_group')]);
    expect(preview.groups.map((g) => g.key)).toEqual(['work']);
  });
});
