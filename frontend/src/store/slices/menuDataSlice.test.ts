import { configureStore } from '@reduxjs/toolkit';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import menuDataReducer, {
  initialMenuDataState,
  loadMenuData,
  resetMenuData,
  selectMenuData,
  selectPreferencesForOwner,
  selectTemplateForOwner,
} from './menuDataSlice';
import { getActiveWorkspaceTemplate, type ActiveWorkspaceTemplate } from '@/api/workspace';
import { getMyMenuPreferences } from '@/api/menuPrefs';
import type { RootState } from '@/store';

vi.mock('@/api/workspace', () => ({
  getActiveWorkspaceTemplate: vi.fn(),
}));

vi.mock('@/api/menuPrefs', () => ({
  getMyMenuPreferences: vi.fn(),
}));

const mockedGet = vi.mocked(getActiveWorkspaceTemplate);
const mockedGetPrefs = vi.mocked(getMyMenuPreferences);

const TEMPLATE_A: ActiveWorkspaceTemplate = {
  id: 'tpl-a',
  code: 'default',
  name: '默认模板',
  menu_config: [{ path: '/dashboard', visible: true, group_key: 'work' }],
};

const TEMPLATE_B: ActiveWorkspaceTemplate = {
  id: 'tpl-b',
  code: 'school',
  name: '学校场景模板',
  menu_config: [{ path: '/member', visible: true, group_key: 'recruit' }],
};

const makeStore = () =>
  configureStore({
    reducer: { menuData: menuDataReducer },
  });

type TestStore = ReturnType<typeof makeStore>;

const stateOf = (store: TestStore) => selectMenuData(store.getState() as unknown as RootState);

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

beforeEach(() => {
  mockedGet.mockReset();
  mockedGetPrefs.mockReset();
  mockedGetPrefs.mockResolvedValue({ version: 0, preferences: [] });
});

describe('menuDataSlice - 基本流程', () => {
  it('首次请求成功：idle → loading → ready', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();

    expect(stateOf(store).status).toBe('idle');

    const pending = store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    expect(stateOf(store).status).toBe('loading');
    expect(stateOf(store).ownerKey).toBe('user-a');

    await pending;

    const state = stateOf(store);
    expect(state.status).toBe('ready');
    expect(state.template).toEqual(TEMPLATE_A);
    expect(state.error).toBeNull();
    expect(typeof state.fetchedAt).toBe('number');
  });

  it('后端返回 null：ready 且 template 为 null（与失败区分）', async () => {
    mockedGet.mockResolvedValue(null);
    const store = makeStore();

    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    const state = stateOf(store);
    expect(state.status).toBe('ready');
    expect(state.template).toBeNull();
    expect(state.error).toBeNull();
  });

  it('请求失败：status=error 且不伪装成无模板', async () => {
    mockedGet.mockRejectedValue(new Error('network down'));
    const store = makeStore();

    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    const state = stateOf(store);
    expect(state.status).toBe('error');
    expect(state.error).toBe('network down');
    expect(state.template).toBeNull();
    expect(state.fetchedAt).toBeNull();
  });
});

describe('menuDataSlice - 缓存与并发', () => {
  it('同一用户已有 ready 数据时不再请求', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();

    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    expect(mockedGet).toHaveBeenCalledTimes(1);
    expect(stateOf(store).status).toBe('ready');
  });

  it('force 可强制刷新', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();

    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    mockedGet.mockResolvedValue(TEMPLATE_B);
    await store.dispatch(loadMenuData({ ownerKey: 'user-a', force: true }));

    expect(mockedGet).toHaveBeenCalledTimes(2);
    expect(stateOf(store).template).toEqual(TEMPLATE_B);
  });

  it('同一用户并发触发只发一次请求', async () => {
    const d = deferred<ActiveWorkspaceTemplate | null>();
    mockedGet.mockReturnValue(d.promise);
    const store = makeStore();

    const first = store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    const second = store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    expect(mockedGet).toHaveBeenCalledTimes(1);
    d.resolve(TEMPLATE_A);
    await Promise.all([first, second]);
    expect(stateOf(store).status).toBe('ready');
  });

  it('用户切换时清空旧模板并加载新用户数据', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();
    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    expect(stateOf(store).template).toEqual(TEMPLATE_A);

    const d = deferred<ActiveWorkspaceTemplate | null>();
    mockedGet.mockReturnValue(d.promise);
    const pendingB = store.dispatch(loadMenuData({ ownerKey: 'user-b' }));

    // 切换瞬间即清空，避免看到上一账号的模板
    expect(stateOf(store).ownerKey).toBe('user-b');
    expect(stateOf(store).template).toBeNull();
    expect(stateOf(store).status).toBe('loading');

    d.resolve(TEMPLATE_B);
    await pendingB;
    expect(stateOf(store).template).toEqual(TEMPLATE_B);
  });

  it('用户 A 的旧请求不会覆盖用户 B 的数据', async () => {
    const dA = deferred<ActiveWorkspaceTemplate | null>();
    const dB = deferred<ActiveWorkspaceTemplate | null>();
    mockedGet.mockReturnValueOnce(dA.promise).mockReturnValueOnce(dB.promise);
    const store = makeStore();

    const pendingA = store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    const pendingB = store.dispatch(loadMenuData({ ownerKey: 'user-b' }));

    // A 的响应先到：必须被丢弃
    dA.resolve(TEMPLATE_A);
    await pendingA;
    expect(stateOf(store).ownerKey).toBe('user-b');
    expect(stateOf(store).template).toBeNull();
    expect(stateOf(store).status).toBe('loading');

    dB.resolve(TEMPLATE_B);
    await pendingB;
    expect(stateOf(store).template).toEqual(TEMPLATE_B);
    expect(stateOf(store).status).toBe('ready');
  });

  it('用户 A 的旧请求失败不会污染用户 B 的状态', async () => {
    const dA = deferred<ActiveWorkspaceTemplate | null>();
    const dB = deferred<ActiveWorkspaceTemplate | null>();
    mockedGet.mockReturnValueOnce(dA.promise).mockReturnValueOnce(dB.promise);
    const store = makeStore();

    const pendingA = store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    const pendingB = store.dispatch(loadMenuData({ ownerKey: 'user-b' }));

    dA.reject(new Error('A failed'));
    await pendingA;
    expect(stateOf(store).status).toBe('loading');
    expect(stateOf(store).error).toBeNull();

    dB.resolve(TEMPLATE_B);
    await pendingB;
    expect(stateOf(store).status).toBe('ready');
    expect(stateOf(store).error).toBeNull();
  });
});

describe('menuDataSlice - 请求竞态（A1 → B1 → A2，requestId 保护）', () => {
  /** 构造 A1 / B1 / A2 三个并发请求，返回各自的挂起句柄与已完成的三次 dispatch。 */
  function startABackToA() {
    const dA1 = deferred<ActiveWorkspaceTemplate | null>();
    const dB1 = deferred<ActiveWorkspaceTemplate | null>();
    const dA2 = deferred<ActiveWorkspaceTemplate | null>();
    mockedGet
      .mockReturnValueOnce(dA1.promise)
      .mockReturnValueOnce(dB1.promise)
      .mockReturnValueOnce(dA2.promise);

    const store = makeStore();
    const pA1 = store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    const pB1 = store.dispatch(loadMenuData({ ownerKey: 'user-b' }));
    const pA2 = store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    return { store, dA1, dB1, dA2, pA1, pB1, pA2 };
  }

  it('A2 先成功、A1 后成功：A1 不得覆盖 A2 的结果', async () => {
    const { store, dA1, dB1, dA2, pA1, pB1, pA2 } = startABackToA();

    dA2.resolve(TEMPLATE_B);
    await pA2;
    expect(stateOf(store).status).toBe('ready');
    expect(stateOf(store).template).toEqual(TEMPLATE_B);

    // A1 是旧请求（同 ownerKey），必须被 requestId 丢弃
    dA1.resolve(TEMPLATE_A);
    await pA1;
    expect(stateOf(store).status).toBe('ready');
    expect(stateOf(store).template).toEqual(TEMPLATE_B);
    expect(stateOf(store).ownerKey).toBe('user-a');

    dB1.resolve(TEMPLATE_A);
    await pB1;
    expect(stateOf(store).template).toEqual(TEMPLATE_B);
  });

  it('A2 先成功、A1 后失败：A1 不得把 ready 改回 error', async () => {
    const { store, dA1, dB1, dA2, pA1, pB1, pA2 } = startABackToA();

    dA2.resolve(TEMPLATE_B);
    await pA2;

    dA1.reject(new Error('A1 stale failure'));
    await pA1;

    expect(stateOf(store).status).toBe('ready');
    expect(stateOf(store).template).toEqual(TEMPLATE_B);
    expect(stateOf(store).error).toBeNull();

    dB1.reject(new Error('B1 stale failure'));
    await pB1;
    expect(stateOf(store).status).toBe('ready');
    expect(stateOf(store).error).toBeNull();
  });

  it('A2 先失败、A1 后成功：A1 不得把 error 翻成 ready', async () => {
    const { store, dA1, dB1, dA2, pA1, pB1, pA2 } = startABackToA();

    dA2.reject(new Error('A2 failed'));
    await pA2;
    expect(stateOf(store).status).toBe('error');
    expect(stateOf(store).error).toBe('A2 failed');

    dA1.resolve(TEMPLATE_A);
    await pA1;

    expect(stateOf(store).status).toBe('error');
    expect(stateOf(store).template).toBeNull();
    expect(stateOf(store).error).toBe('A2 failed');

    dB1.resolve(TEMPLATE_B);
    await pB1;
    expect(stateOf(store).status).toBe('error');
  });

  it('旧请求先返回时不得结束当前请求的 loading', async () => {
    const { store, dA1, dB1, dA2, pA1, pB1, pA2 } = startABackToA();

    // 当前有效请求是 A2，仍处于 loading
    expect(stateOf(store).status).toBe('loading');
    expect(stateOf(store).ownerKey).toBe('user-a');

    dA1.resolve(TEMPLATE_A);
    await pA1;
    expect(stateOf(store).status).toBe('loading');
    expect(stateOf(store).template).toBeNull();

    dB1.resolve(TEMPLATE_B);
    await pB1;
    expect(stateOf(store).status).toBe('loading');

    dA2.resolve(TEMPLATE_B);
    await pA2;
    expect(stateOf(store).status).toBe('ready');
    expect(stateOf(store).template).toEqual(TEMPLATE_B);
  });

  it('requestId 只记录当前有效请求', async () => {
    const { store, dA1, dA2, pA1, pA2, dB1, pB1 } = startABackToA();

    const effectiveId = stateOf(store).requestId;
    expect(effectiveId).toBeTruthy();

    dA2.resolve(TEMPLATE_B);
    await pA2;
    // 成功与否不改变当前 requestId，旧请求仍会被丢弃
    expect(stateOf(store).requestId).toBe(effectiveId);

    dA1.resolve(TEMPLATE_A);
    await pA1;
    dB1.resolve(TEMPLATE_A);
    await pB1;
    expect(stateOf(store).template).toEqual(TEMPLATE_B);
  });
});

describe('menuDataSlice - 清理', () => {
  it('resetMenuData 回到初始状态', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();
    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    store.dispatch(resetMenuData());
    expect(stateOf(store)).toEqual(initialMenuDataState);
  });

  it('登出（auth/logout）自动清空缓存', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();
    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    store.dispatch({ type: 'auth/logout' });
    expect(stateOf(store)).toEqual(initialMenuDataState);
  });

  it('清除用户信息（user/clearUser）自动清空缓存', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();
    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    store.dispatch({ type: 'user/clearUser' });
    expect(stateOf(store)).toEqual(initialMenuDataState);
  });
});

describe('menuDataSlice - 个人菜单偏好', () => {
  const PREFS = [
    { menu_code: '/task', enabled: true, sort_order: 1 },
    { menu_code: '/meeting', enabled: false, sort_order: 2 },
  ];

  it('与模板并行拉取并写入偏好与版本号', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    mockedGetPrefs.mockResolvedValue({ version: 7, preferences: PREFS });
    const store = makeStore();

    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    const state = stateOf(store);
    expect(state.status).toBe('ready');
    expect(state.preferences).toEqual(PREFS);
    expect(state.preferencesVersion).toBe(7);
    expect(state.preferencesError).toBe(false);
    expect(mockedGetPrefs).toHaveBeenCalledTimes(1);
  });

  it('偏好请求失败不影响菜单本身（ready + 空偏好）', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    mockedGetPrefs.mockRejectedValue(new Error('forbidden'));
    const store = makeStore();

    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    const state = stateOf(store);
    expect(state.status).toBe('ready');
    expect(state.template).toEqual(TEMPLATE_A);
    expect(state.preferences).toEqual([]);
    expect(state.preferencesError).toBe(true);
  });

  it('刷新时偏好失败保留上一次的偏好', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    mockedGetPrefs.mockResolvedValueOnce({ version: 2, preferences: PREFS });
    const store = makeStore();
    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    mockedGetPrefs.mockRejectedValueOnce(new Error('network down'));
    await store.dispatch(loadMenuData({ ownerKey: 'user-a', force: true }));

    expect(stateOf(store).preferences).toEqual(PREFS);
    expect(stateOf(store).preferencesError).toBe(true);
  });

  it('模板失败仍进入 error，偏好不落盘', async () => {
    mockedGet.mockRejectedValue(new Error('template down'));
    mockedGetPrefs.mockResolvedValue({ version: 2, preferences: PREFS });
    const store = makeStore();

    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    expect(stateOf(store).status).toBe('error');
    expect(stateOf(store).preferences).toEqual([]);
  });

  // 回归：保存偏好后刷新若在 loading 中被丢弃，侧边栏会停留在旧菜单，
  // 表现为「关闭并保存后菜单仍然存在」。
  it('loading 中的 force 刷新必须放行，且以最新请求结果为准', async () => {
    const first = deferred<ActiveWorkspaceTemplate | null>();
    mockedGet.mockReturnValueOnce(first.promise);
    mockedGetPrefs.mockResolvedValue({ version: 0, preferences: [] });
    const store = makeStore();

    const p1 = store.dispatch(loadMenuData({ ownerKey: 'user-a' }));
    mockedGet.mockResolvedValueOnce(TEMPLATE_B);
    const p2 = store.dispatch(loadMenuData({ ownerKey: 'user-a', force: true }));

    expect(mockedGet).toHaveBeenCalledTimes(2);

    first.resolve(TEMPLATE_A); // 旧请求回包不得覆盖新结果
    await Promise.all([p1, p2]);

    expect(stateOf(store).template).toEqual(TEMPLATE_B);
    expect(stateOf(store).status).toBe('ready');
  });

  // 回归：瞬时失败若清空缓存，侧边栏会回退静态菜单，已隐藏的菜单重新出现。
  it('刷新失败时保留最近一次成功的模板与偏好', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    mockedGetPrefs.mockResolvedValueOnce({
      version: 1,
      preferences: [{ menu_code: '/dashboard', enabled: false, sort_order: 1 }],
    });
    const store = makeStore();
    await store.dispatch(loadMenuData({ ownerKey: 'user-a' }));

    mockedGet.mockRejectedValueOnce(new Error('network down'));
    await store.dispatch(loadMenuData({ ownerKey: 'user-a', force: true }));

    const state = store.getState() as RootState;
    expect(stateOf(store).status).toBe('error');
    expect(selectTemplateForOwner('user-a')(state)).toEqual(TEMPLATE_A);
    expect(selectPreferencesForOwner('user-a')(state)).toEqual([
      { menu_code: '/dashboard', enabled: false, sort_order: 1 },
    ]);
  });
});
