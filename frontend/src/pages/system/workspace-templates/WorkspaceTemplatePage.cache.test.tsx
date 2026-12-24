import { type ReactNode } from 'react';
import { Provider } from 'react-redux';
import { configureStore } from '@reduxjs/toolkit';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { Modal } from 'antd';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import WorkspaceTemplatePage from './WorkspaceTemplatePage';
import {
  activateWorkspaceTemplate,
  deleteWorkspaceTemplate,
  getActiveWorkspaceTemplate,
  getWorkspaceTemplate,
  listWorkspaceTemplates,
  updateWorkspaceTemplate,
  type ActiveWorkspaceTemplate,
  type WorkspaceTemplate,
} from '@/api/workspace';
import { usePermissions } from '@/hooks/usePermission';
import { getMyMenuPreferences } from '@/api/menuPrefs';
import userReducer from '@/store/slices/userSlice';
import menuDataReducer from '@/store/slices/menuDataSlice';
import type { RootState } from '@/store';

/**
 * 页面 → Redux 的真实联动测试。
 *
 * 与 WorkspaceTemplatePage.test.tsx 的分工：
 * 那边 mock 掉 useMenuData，只验证「页面是否触发刷新」；
 * 这里保留真实的 useMenuData + menuDataSlice，验证激活/编辑/删除后
 * Redux 里的 active template 确实被重新拉取，菜单能自动重算。
 */
vi.mock('@/api/workspace', () => ({
  listWorkspaceTemplates: vi.fn(),
  getWorkspaceTemplate: vi.fn(),
  createWorkspaceTemplate: vi.fn(),
  updateWorkspaceTemplate: vi.fn(),
  activateWorkspaceTemplate: vi.fn(),
  deleteWorkspaceTemplate: vi.fn(),
  getActiveWorkspaceTemplate: vi.fn(),
}));
vi.mock('@/api/menuPrefs', () => ({
  getMyMenuPreferences: vi.fn(),
}));
vi.mock('@/hooks/usePermission', () => ({ usePermissions: vi.fn() }));

const mockedList = vi.mocked(listWorkspaceTemplates);
const mockedGet = vi.mocked(getWorkspaceTemplate);
const mockedUpdate = vi.mocked(updateWorkspaceTemplate);
const mockedActivate = vi.mocked(activateWorkspaceTemplate);
const mockedDelete = vi.mocked(deleteWorkspaceTemplate);
const mockedGetActive = vi.mocked(getActiveWorkspaceTemplate);
const mockedGetPrefs = vi.mocked(getMyMenuPreferences);
const mockedUsePermissions = vi.mocked(usePermissions);

const rows: WorkspaceTemplate[] = [
  {
    id: 'tpl-default',
    code: 'default',
    name: '默认模板',
    description: '',
    is_system: true,
    is_active: false,
    menu_config: null,
    created_by: null,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 'tpl-custom',
    code: 'custom_a',
    name: '自定义模板',
    description: '',
    is_system: false,
    is_active: true,
    menu_config: [{ path: '/task', visible: true, group_key: 'collab' }],
    created_by: 'u-1',
    created_at: '2026-12-02T00:00:00Z',
    updated_at: '2026-12-02T00:00:00Z',
  },
];

const TEMPLATE_OLD: ActiveWorkspaceTemplate = {
  id: 'tpl-default',
  code: 'default',
  name: '默认模板',
  menu_config: [{ path: '/dashboard', visible: true, group_key: 'work' }],
};

const TEMPLATE_NEW: ActiveWorkspaceTemplate = {
  id: 'tpl-custom',
  code: 'custom_a',
  name: '自定义模板',
  menu_config: [{ path: '/member', visible: true, group_key: 'recruit' }],
};

const pageOf = (list: WorkspaceTemplate[]) => ({
  list,
  total: list.length,
  page: 1,
  page_size: 10,
});

const makeStore = () =>
  configureStore({
    reducer: { user: userReducer, menuData: menuDataReducer },
  });

type TestStore = ReturnType<typeof makeStore>;

const signIn = (store: TestStore, id = 'user-a') => {
  store.dispatch({
    type: 'user/fetchCurrentUser/fulfilled',
    payload: { id, username: id, roles: ['president'], permissions: ['*'] },
  });
};

const renderPage = (store: TestStore) => {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <Provider store={store}>{children}</Provider>
  );
  return render(<WorkspaceTemplatePage />, { wrapper });
};

const menuState = (store: TestStore) => (store.getState() as unknown as RootState).menuData;

/** 等待首屏菜单缓存进入 ready（真实 useMenuData 的首次加载）。 */
const waitMenuReady = async (store: TestStore) => {
  await waitFor(() => expect(menuState(store).status).toBe('ready'));
};

/** 表格内的按钮（排除 Modal.confirm 里的同名按钮）。 */
const tableButton = (label: string, index: number) =>
  within(screen.getByRole('table')).queryAllByRole('button', { name: label })[index];

/** 打开并确认 Modal.confirm（antd 的确认框渲染在 RTL 容器之外）。 */
const confirmModal = async () => {
  const dialog = await waitFor(() => {
    const el = document.querySelector('.ant-modal-confirm');
    expect(el).not.toBeNull();
    return el as HTMLElement;
  });
  fireEvent.click(dialog.querySelector('.ant-btn-primary') as Element);
  return dialog;
};

afterEach(() => {
  cleanup();
  Modal.destroyAll();
});

beforeEach(() => {
  vi.clearAllMocks();
  mockedUsePermissions.mockReturnValue([true, true, true, true]);
  mockedList.mockResolvedValue(pageOf(rows));
  mockedGet.mockResolvedValue(rows[1]);
  mockedUpdate.mockResolvedValue(rows[1]);
  mockedActivate.mockResolvedValue(undefined);
  mockedDelete.mockResolvedValue(undefined);
  mockedGetActive.mockResolvedValue(TEMPLATE_OLD);
  mockedGetPrefs.mockResolvedValue({ version: 0, preferences: [] });
});

describe('WorkspaceTemplatePage → Redux 菜单缓存', () => {
  it('激活模板后重新拉取 active template 并写入 Redux', async () => {
    const store = makeStore();
    signIn(store);
    renderPage(store);
    await waitMenuReady(store);
    expect(menuState(store).template).toEqual(TEMPLATE_OLD);

    mockedGetActive.mockResolvedValue(TEMPLATE_NEW);
    fireEvent.click(tableButton('激活', 0));
    await confirmModal();

    await waitFor(() => expect(mockedActivate).toHaveBeenCalledWith('tpl-default'));
    // 菜单缓存被重新拉取，MainLayout 会据此重算菜单
    await waitFor(() => expect(menuState(store).template).toEqual(TEMPLATE_NEW));
    expect(mockedGetActive).toHaveBeenCalledTimes(2);
    expect(menuState(store).status).toBe('ready');
  });

  it('编辑当前激活模板后菜单缓存使用最新 menu_config', async () => {
    const store = makeStore();
    signIn(store);
    renderPage(store);
    await waitMenuReady(store);

    fireEvent.click(tableButton('编辑模板', 1) as Element);

    const edited: ActiveWorkspaceTemplate = {
      ...TEMPLATE_NEW,
      menu_config: [{ path: '/meeting', visible: false, group_key: 'collab' }],
    };
    mockedGetActive.mockResolvedValue(edited);

    await screen.findByLabelText('模板编码');
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }));
    // 该行是当前激活模板 → 保存前必须二次确认（PRD §3.4）
    await confirmModal();

    await waitFor(() => expect(mockedUpdate).toHaveBeenCalled());
    await waitFor(() => expect(menuState(store).template).toEqual(edited));
  });

  it('当前激活模板不提供删除入口，菜单缓存保持不变（PRD §9.2）', async () => {
    const store = makeStore();
    signIn(store);
    renderPage(store);
    await waitMenuReady(store);
    expect(menuState(store).template).toEqual(TEMPLATE_OLD);

    // 第二行是 is_active=true 的自定义模板 → 不渲染删除按钮
    expect(tableButton('删除', 0)).toBeUndefined();
    expect(mockedDelete).not.toHaveBeenCalled();
    expect(menuState(store).template).toEqual(TEMPLATE_OLD);
  });
});
