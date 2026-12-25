import { StrictMode, type ReactNode } from 'react';
import { Provider } from 'react-redux';
import { configureStore } from '@reduxjs/toolkit';
import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useMenuData } from './useMenuData';
import userReducer from '@/store/slices/userSlice';
import menuDataReducer from '@/store/slices/menuDataSlice';
import { getActiveWorkspaceTemplate, type ActiveWorkspaceTemplate } from '@/api/workspace';
import { getMyMenuPreferences } from '@/api/menuPrefs';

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
  menu_config: [],
};

const TEMPLATE_B: ActiveWorkspaceTemplate = {
  id: 'tpl-b',
  code: 'school',
  name: '学校场景模板',
  menu_config: [],
};

const makeStore = () =>
  configureStore({
    reducer: { user: userReducer, menuData: menuDataReducer },
  });

type TestStore = ReturnType<typeof makeStore>;

const setUser = (store: TestStore, id: string) => {
  act(() => {
    store.dispatch({
      type: 'user/fetchCurrentUser/fulfilled',
      payload: { id, username: id, roles: ['member'], permissions: [] },
    });
  });
};

const signOut = (store: TestStore) => {
  act(() => {
    store.dispatch({ type: 'user/clearUser' });
  });
};

const renderMenuData = (store: TestStore, strict = false) => {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <Provider store={store}>{strict ? <StrictMode>{children}</StrictMode> : children}</Provider>
  );
  return renderHook(() => useMenuData(), { wrapper });
};

beforeEach(() => {
  mockedGet.mockReset();
  mockedGetPrefs.mockReset();
  mockedGetPrefs.mockResolvedValue({ version: 0, preferences: [] });
});

describe('useMenuData', () => {
  it('未登录时不发起请求', () => {
    const store = makeStore();
    const { result } = renderMenuData(store);

    expect(mockedGet).not.toHaveBeenCalled();
    expect(result.current.status).toBe('idle');
    expect(result.current.template).toBeNull();
  });

  it('登录后加载激活模板并进入 ready', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();
    const { result } = renderMenuData(store);

    setUser(store, 'user-a');

    await waitFor(() => expect(result.current.status).toBe('ready'));
    expect(mockedGet).toHaveBeenCalledTimes(1);
    expect(result.current.ownerKey).toBe('user-a');
    expect(result.current.template).toEqual(TEMPLATE_A);
    expect(result.current.isLoading).toBe(false);
  });

  it('后端无激活模板时 ready 且 template=null', async () => {
    mockedGet.mockResolvedValue(null);
    const store = makeStore();
    const { result } = renderMenuData(store);

    setUser(store, 'user-a');

    await waitFor(() => expect(result.current.status).toBe('ready'));
    expect(result.current.template).toBeNull();
    expect(result.current.error).toBeNull();
  });

  it('请求失败时 status=error 且不暴露模板', async () => {
    mockedGet.mockRejectedValue(new Error('boom'));
    const store = makeStore();
    const { result } = renderMenuData(store);

    setUser(store, 'user-a');

    await waitFor(() => expect(result.current.status).toBe('error'));
    expect(result.current.template).toBeNull();
    expect(result.current.error).toBe('boom');
  });

  it('StrictMode 下只发起一次请求', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();
    const { result } = renderMenuData(store, true);

    setUser(store, 'user-a');

    await waitFor(() => expect(result.current.status).toBe('ready'));
    expect(mockedGet).toHaveBeenCalledTimes(1);
  });

  it('切换账号：清空旧模板并加载新用户数据', async () => {
    mockedGet.mockResolvedValueOnce(TEMPLATE_A).mockResolvedValueOnce(TEMPLATE_B);
    const store = makeStore();
    const { result } = renderMenuData(store);

    setUser(store, 'user-a');
    await waitFor(() => expect(result.current.template).toEqual(TEMPLATE_A));

    setUser(store, 'user-b');
    await waitFor(() => expect(result.current.template).toEqual(TEMPLATE_B));

    expect(mockedGet).toHaveBeenCalledTimes(2);
    expect(result.current.ownerKey).toBe('user-b');
  });

  it('登出后清空缓存且不再请求', async () => {
    mockedGet.mockResolvedValue(TEMPLATE_A);
    const store = makeStore();
    const { result } = renderMenuData(store);

    setUser(store, 'user-a');
    await waitFor(() => expect(result.current.status).toBe('ready'));

    signOut(store);

    await waitFor(() => expect(result.current.status).toBe('idle'));
    expect(result.current.template).toBeNull();
    expect(result.current.ownerKey).toBeNull();
    expect(mockedGet).toHaveBeenCalledTimes(1);
  });

  it('refresh 强制重新拉取', async () => {
    mockedGet.mockResolvedValueOnce(TEMPLATE_A).mockResolvedValueOnce(TEMPLATE_B);
    const store = makeStore();
    const { result } = renderMenuData(store);

    setUser(store, 'user-a');
    await waitFor(() => expect(result.current.status).toBe('ready'));

    act(() => result.current.refresh());

    await waitFor(() => expect(result.current.template).toEqual(TEMPLATE_B));
    expect(mockedGet).toHaveBeenCalledTimes(2);
  });

  it('未登录时 refresh 不触发请求', () => {
    const store = makeStore();
    const { result } = renderMenuData(store);

    act(() => result.current.refresh());

    expect(mockedGet).not.toHaveBeenCalled();
  });
});
