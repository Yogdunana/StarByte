import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { Provider } from 'react-redux';
import { configureStore } from '@reduxjs/toolkit';
import { MemoryRouter } from 'react-router-dom';
import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import '@/i18n';
import { useMenu } from './useMenu';
import userReducer from '@/store/slices/userSlice';
import appReducer from '@/store/slices/appSlice';
import menuDataReducer, { loadMenuData } from '@/store/slices/menuDataSlice';
import { getActiveWorkspaceTemplate, type ActiveWorkspaceTemplate } from '@/api/workspace';
import { getMyMenuPreferences } from '@/api/menuPrefs';
import type { MenuConfigItem } from '@/router/menuGroups';

const featureState = vi.hoisted(() => ({ flags: {} as Record<string, boolean> }));

vi.mock('@/hooks/useFeature', () => ({
  useFeatureFlags: () => ({
    flags: featureState.flags,
    reasons: {},
    variants: {},
    loading: false,
    refresh: async () => undefined,
  }),
}));

vi.mock('@/api/workspace', () => ({
  getActiveWorkspaceTemplate: vi.fn(),
}));

vi.mock('@/api/menuPrefs', () => ({
  getMyMenuPreferences: vi.fn(),
}));

const mockedGet = vi.mocked(getActiveWorkspaceTemplate);
const mockedGetPrefs = vi.mocked(getMyMenuPreferences);

const ALL_FLAGS = { 'announcement.feed': true, 'membership.portal': true };

const makeStore = () =>
  configureStore({
    reducer: { user: userReducer, app: appReducer, menuData: menuDataReducer },
  });

type TestStore = ReturnType<typeof makeStore>;

const setUser = (
  store: TestStore,
  {
    id = 'user-a',
    roles = ['member'],
    permissions = ['*'],
  }: { id?: string; roles?: string[]; permissions?: string[] } = {},
) => {
  act(() => {
    store.dispatch({
      type: 'user/fetchCurrentUser/fulfilled',
      payload: { id, username: id, roles, permissions },
    });
  });
};

const clearUserState = (store: TestStore) => {
  act(() => {
    store.dispatch({ type: 'user/clearUser' });
  });
};

/** 通过真实 thunk 写入 ready 状态（含 pending → fulfilled）。 */
const applyTemplate = async (
  store: TestStore,
  ownerKey: string,
  template: ActiveWorkspaceTemplate | null,
) => {
  mockedGet.mockResolvedValueOnce(template);
  await act(async () => {
    await store.dispatch(loadMenuData({ ownerKey }));
  });
};

const renderMenu = (store: TestStore) =>
  renderHook(() => useMenu(), {
    wrapper: ({ children }) => (
      <Provider store={store}>
        <MemoryRouter initialEntries={['/dashboard']}>{children}</MemoryRouter>
      </Provider>
    ),
  });

interface ItemLike {
  key?: string;
  type?: string;
  label?: unknown;
  children?: ItemLike[];
}

/** 把 antd items 归一化为「分组 / 顶层项」序列。 */
const normalize = (items: unknown[]) =>
  (items as ItemLike[]).map((item) =>
    item.type === 'group'
      ? { group: String(item.label), keys: (item.children ?? []).map((child) => String(child.key)) }
      : { key: String(item.key) },
  );

const groupKeys = (items: unknown[], label: string) => {
  const found = normalize(items).find((entry) => 'group' in entry && entry.group === label) as
    { keys: string[] } | undefined;
  return found?.keys ?? [];
};

const groupLabels = (items: unknown[]) =>
  normalize(items)
    .filter((entry): entry is { group: string; keys: string[] } => 'group' in entry)
    .map((entry) => entry.group);

const topKeys = (items: unknown[]) =>
  normalize(items)
    .filter((entry): entry is { key: string } => 'key' in entry)
    .map((entry) => entry.key);

const cfg = (rows: Array<[string, string, boolean?]>): MenuConfigItem[] =>
  rows.map(([path, group_key, visible = true]) => ({ path, group_key, visible }));

/** 与迁移 000080 default 模板一致。 */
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

const makeTemplate = (code: string, menu_config: MenuConfigItem[]): ActiveWorkspaceTemplate => ({
  id: `tpl-${code}`,
  code,
  name: code,
  menu_config,
});

beforeEach(() => {
  featureState.flags = { ...ALL_FLAGS };
  mockedGet.mockReset();
  mockedGetPrefs.mockReset();
  mockedGetPrefs.mockResolvedValue({ version: 0, preferences: [] });
});

describe('useMenu - 无模板回退（与旧静态菜单一致）', () => {
  it('分组顺序、组内顺序、尾部未分组项均与改造前一致', () => {
    const store = makeStore();
    setUser(store);
    const { result } = renderMenu(store);

    expect(groupLabels(result.current.menuItems)).toEqual([
      '我的工作',
      '成员与招新',
      '协作与活动',
      '资源与财务',
      '组织与系统',
    ]);
    expect(groupKeys(result.current.menuItems, '我的工作')).toEqual([
      '/dashboard',
      '/notification',
    ]);
    expect(groupKeys(result.current.menuItems, '成员与招新')).toEqual([
      '/member',
      '/interview',
      '/discipline',
    ]);
    expect(groupKeys(result.current.menuItems, '协作与活动')).toEqual([
      '/meeting',
      '/knowledge',
      '/announcement',
      '/task',
      '/leave',
      '/internship',
    ]);
    expect(groupKeys(result.current.menuItems, '资源与财务')).toEqual([
      '/finance',
      '/contract',
      '/stats',
      '/files',
    ]);
    expect(groupKeys(result.current.menuItems, '组织与系统')).toEqual([
      '/user',
      '/workflow',
      '/forms',
      '/monitor',
      '/backup',
      '/system',
      '/settings/menu-prefs',
    ]);
    // /activity、/schedule 无分组 → 末尾平铺
    expect(topKeys(result.current.menuItems)).toEqual(['/activity', '/schedule']);
  });

  it('加载中 / 失败 / 无激活模板 均回退静态菜单（不空、不闪烁）', async () => {
    const store = makeStore();
    setUser(store);
    const { result } = renderMenu(store);

    const baseline = normalize(result.current.menuItems);
    expect(groupKeys(result.current.menuItems, '协作与活动')).toHaveLength(6);

    // loading
    act(() => {
      store.dispatch({
        type: 'menuData/load/pending',
        meta: { requestId: 'r-loading', arg: { ownerKey: 'user-a' } },
      });
    });
    expect(normalize(result.current.menuItems)).toEqual(baseline);

    // error
    act(() => {
      store.dispatch({
        type: 'menuData/load/rejected',
        meta: { requestId: 'r-loading', arg: { ownerKey: 'user-a' } },
        error: { message: 'boom' },
      });
    });
    expect(normalize(result.current.menuItems)).toEqual(baseline);

    // 无激活模板（ready + null）
    await applyTemplate(store, 'user-a', null);
    await waitFor(() => expect(normalize(result.current.menuItems)).toEqual(baseline));
  });
});

describe('useMenu - 模板合并', () => {
  it('default 模板决定顺序与分组，/activity、/schedule 归入协作与活动', async () => {
    const store = makeStore();
    setUser(store);
    const { result } = renderMenu(store);
    await applyTemplate(store, 'user-a', makeTemplate('default', DEFAULT_CFG));

    await waitFor(() =>
      expect(groupKeys(result.current.menuItems, '协作与活动')).toEqual([
        '/task',
        '/meeting',
        '/activity',
        '/schedule',
        '/internship',
        '/announcement',
        '/knowledge',
        '/leave',
      ]),
    );
    expect(topKeys(result.current.menuItems)).toEqual([]);
    expect(groupLabels(result.current.menuItems)).toEqual([
      '我的工作',
      '成员与招新',
      '协作与活动',
      '资源与财务',
      '组织与系统',
    ]);
  });

  it('visible=false 生效，未配置项追加，越权项不被追加回来', async () => {
    const store = makeStore();
    setUser(store);
    const { result } = renderMenu(store);

    await applyTemplate(store, 'user-a', makeTemplate('school', SCHOOL_CFG));

    await waitFor(() =>
      expect(groupKeys(result.current.menuItems, '资源与财务')).toEqual([
        '/files',
        '/stats',
        '/finance',
      ]),
    );
    // 隐藏项不会被「未配置追加」逻辑复活
    const allKeys = normalize(result.current.menuItems).flatMap((entry) =>
      'keys' in entry ? entry.keys : [entry.key],
    );
    expect(allKeys).not.toContain('/contract');
    expect(allKeys).toHaveLength(23);
  });

  it('未配置项按原顺序追加在已配置项之后', async () => {
    const store = makeStore();
    setUser(store);
    const { result } = renderMenu(store);

    await applyTemplate(store, 'user-a', makeTemplate('partial', cfg([['/task', 'collab']])));

    await waitFor(() => expect(groupKeys(result.current.menuItems, '协作与活动')[0]).toBe('/task'));
    const collab = groupKeys(result.current.menuItems, '协作与活动');
    // task 之后是未配置项里的 meeting / knowledge / announcement / leave / internship
    expect(collab.slice(0, 2)).toEqual(['/task', '/meeting']);
  });
});

describe('useMenu - 权限与开关优先级', () => {
  it('权限过滤先于模板合并：无权限的路由不会被模板重新加回', async () => {
    const store = makeStore();
    setUser(store, { roles: ['member'], permissions: [] });
    const { result } = renderMenu(store);

    await applyTemplate(store, 'user-a', makeTemplate('all', DEFAULT_CFG));

    const allKeys = normalize(result.current.menuItems).flatMap((entry) =>
      'keys' in entry ? entry.keys : [entry.key],
    );
    expect(allKeys).not.toContain('/contract');
    expect(allKeys).not.toContain('/finance');
    // 无 permission 的 dashboard 仍然可见
    expect(allKeys).toContain('/dashboard');
  });

  it('featureFlag 关闭时，模板无法让该菜单出现', async () => {
    featureState.flags = { ...ALL_FLAGS, 'announcement.feed': false };
    const store = makeStore();
    setUser(store);
    const { result } = renderMenu(store);

    await applyTemplate(store, 'user-a', makeTemplate('default', DEFAULT_CFG));

    const allKeys = normalize(result.current.menuItems).flatMap((entry) =>
      'keys' in entry ? entry.keys : [entry.key],
    );
    expect(allKeys).not.toContain('/announcement');
  });

  it('meta.hidden 的结构性路由不会被模板加入', async () => {
    const store = makeStore();
    setUser(store);
    const { result } = renderMenu(store);

    await applyTemplate(
      store,
      'user-a',
      makeTemplate(
        'hidden',
        cfg([
          ['/user/profile', 'work'],
          ['/403', 'work'],
          ['/dashboard', 'work'],
        ]),
      ),
    );

    const allKeys = normalize(result.current.menuItems).flatMap((entry) =>
      'keys' in entry ? entry.keys : [entry.key],
    );
    expect(allKeys).not.toContain('/user/profile');
    expect(allKeys).not.toContain('/403');
    expect(allKeys[0]).toBe('/dashboard');
  });
});

describe('useMenu - 注册用户', () => {
  it('/charter 仍由注册用户逻辑追加，且不参与模板排序', async () => {
    const store = makeStore();
    setUser(store, { roles: ['user'], permissions: [] });
    const { result } = renderMenu(store);

    await applyTemplate(store, 'user-a', makeTemplate('default', DEFAULT_CFG));

    const top = topKeys(result.current.menuItems);
    expect(top).toContain('/charter');
    expect(top[top.length - 1]).toBe('/charter');
    expect(groupLabels(result.current.menuItems)).not.toContain('/charter');
  });
});

describe('useMenu - 用户切换', () => {
  it('切换账号后不显示上一用户的模板', async () => {
    const store = makeStore();
    setUser(store, { id: 'user-a' });
    const { result } = renderMenu(store);
    await applyTemplate(store, 'user-a', makeTemplate('school', SCHOOL_CFG));
    await waitFor(() =>
      expect(groupKeys(result.current.menuItems, '资源与财务')).toEqual([
        '/files',
        '/stats',
        '/finance',
      ]),
    );

    // 切到 B：先清空用户（menuData 一并 reset），再加载 B 的身份
    clearUserState(store);
    setUser(store, { id: 'user-b' });

    await waitFor(() =>
      expect(groupKeys(result.current.menuItems, '资源与财务')).toEqual([
        '/finance',
        '/contract',
        '/stats',
        '/files',
      ]),
    );
    const allKeys = normalize(result.current.menuItems).flatMap((entry) =>
      'keys' in entry ? entry.keys : [entry.key],
    );
    expect(allKeys).toContain('/contract');
  });
});

describe('useMenu - 桌面与移动共用同一份菜单数据', () => {
  it('MainLayout 只调用一次 useMenuData，并把同一份 navigation 渲染到 Sider 与 Drawer', () => {
    const dir = dirname(fileURLToPath(import.meta.url));
    const source = readFileSync(join(dir, '../layouts/MainLayout/MainLayout.tsx'), 'utf8');

    const menuDataCalls = source.match(/useMenuData\(\)/g) ?? [];
    expect(menuDataCalls).toHaveLength(1);
    const navigationRenders = source.match(/\{navigation\}/g) ?? [];
    expect(navigationRenders).toHaveLength(2);
    expect(source).toMatch(/Layout\.Sider[\s\S]*\{navigation\}/);
    expect(source).toMatch(/<Drawer[\s\S]*\{navigation\}/);
  });
});

describe('useMenu - 个人菜单偏好', () => {
  it('隐藏项被过滤，列表内项按个人顺序，未出现在偏好里的项沿用模板顺序', async () => {
    mockedGetPrefs.mockResolvedValue({
      version: 1,
      preferences: [
        { menu_code: '/meeting', enabled: true, sort_order: 1 },
        { menu_code: '/task', enabled: true, sort_order: 2 },
        { menu_code: '/dashboard', enabled: false, sort_order: 3 },
      ],
    });

    const store = makeStore();
    setUser(store);
    const { result } = renderMenu(store);

    await applyTemplate(store, 'user-a', makeTemplate('default', DEFAULT_CFG));

    await waitFor(() =>
      expect(groupKeys(result.current.menuItems, '协作与活动').slice(0, 2)).toEqual([
        '/meeting',
        '/task',
      ]),
    );
    const allKeys = normalize(result.current.menuItems).flatMap((entry) =>
      'keys' in entry ? entry.keys : [entry.key],
    );
    expect(allKeys).not.toContain('/dashboard');
    // 未出现在偏好里的菜单沿用模板顺序（/activity、/schedule 仍是公开菜单）
    expect(allKeys).toContain('/activity');
  });

  it('偏好无法让无权限菜单出现', async () => {
    mockedGetPrefs.mockResolvedValue({
      version: 1,
      preferences: [
        { menu_code: '/finance', enabled: true, sort_order: 1 },
        { menu_code: '/not-exist', enabled: true, sort_order: 2 },
      ],
    });

    const store = makeStore();
    setUser(store, { roles: ['member'], permissions: [] });
    const { result } = renderMenu(store);

    await applyTemplate(store, 'user-a', makeTemplate('default', DEFAULT_CFG));

    const allKeys = normalize(result.current.menuItems).flatMap((entry) =>
      'keys' in entry ? entry.keys : [entry.key],
    );
    expect(allKeys).not.toContain('/finance');
    expect(allKeys).not.toContain('/not-exist');
  });
});
