import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { Modal } from 'antd';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import MenuPrefsPage from './MenuPrefsPage';
import { ApiError } from '@/api/error';
import {
  getMyMenuPreferences,
  resetMyMenuPreferences,
  saveMyMenuPreferences,
} from '@/api/menuPrefs';
import { usePermissions } from '@/hooks/usePermission';
import type { ActiveWorkspaceTemplate } from '@/api/workspace';

const menuState = vi.hoisted(() => ({
  template: null as ActiveWorkspaceTemplate | null,
  status: 'ready' as 'idle' | 'loading' | 'ready' | 'error',
  nodes: [
    { key: '/dashboard', label: '工作台' },
    { key: '/member', label: '会员管理' },
    { key: '/task', label: '任务流转' },
  ],
}));
const { mockedMenuRefresh } = vi.hoisted(() => ({ mockedMenuRefresh: vi.fn() }));

vi.mock('@/api/menuPrefs', () => ({
  MENU_PREFERENCE_VERSION_CONFLICT: 36001,
  MENU_PREFERENCE_MENU_NOT_FOUND: 36002,
  getMyMenuPreferences: vi.fn(),
  saveMyMenuPreferences: vi.fn(),
  resetMyMenuPreferences: vi.fn(),
}));

vi.mock('@/hooks/usePermission', () => ({ usePermissions: vi.fn() }));

// 菜单引擎（权限过滤 + 模板 + 个人偏好）由 useMenu/menuMerge 的单测覆盖，
// 这里只关注页面行为，因此直接给定候选菜单。
vi.mock('@/hooks/useMenu', () => ({
  useMenuBaseNodes: () => menuState.nodes,
}));

vi.mock('@/hooks/useMenuData', () => ({
  useMenuData: () => ({
    refresh: mockedMenuRefresh,
    status: menuState.status,
    template: menuState.template,
  }),
}));

const mockedGetPrefs = vi.mocked(getMyMenuPreferences);
const mockedSavePrefs = vi.mocked(saveMyMenuPreferences);
const mockedResetPrefs = vi.mocked(resetMyMenuPreferences);
const mockedUsePermissions = vi.mocked(usePermissions);

/** /member 默认显示、/dashboard 模板默认隐藏、/task 默认显示。 */
const TEMPLATE: ActiveWorkspaceTemplate = {
  id: 'tpl-default',
  code: 'default',
  name: '默认模板',
  menu_config: [
    { path: '/member', visible: true, group_key: 'recruit' },
    { path: '/dashboard', visible: false, group_key: 'work' },
    { path: '/task', visible: true, group_key: 'collab' },
  ],
};

const prefsResponse = (preferences: unknown[], version = 3) => ({
  version,
  preferences: preferences as Awaited<ReturnType<typeof getMyMenuPreferences>>['preferences'],
});

/** 页面每行按当前顺序返回「序号 + 菜单名」。 */
const rowTexts = () =>
  Array.from(document.querySelectorAll('[data-testid="menu-prefs-row"]')).map(
    (el) => el.textContent ?? '',
  );

const rowLabels = () =>
  Array.from(document.querySelectorAll('[data-testid="menu-prefs-row"]')).map((el) => {
    const spans = el.querySelectorAll('span');
    return spans[2]?.textContent ?? '';
  });

const saveButton = () => screen.getByRole('button', { name: /保存设置/ });
const resetButton = () => screen.getByRole('button', { name: /恢复默认/ });

const findConfirmDialog = async (): Promise<HTMLElement> => {
  await waitFor(() => expect(document.querySelector('.ant-modal-confirm')).not.toBeNull());
  return document.querySelector('.ant-modal-confirm') as HTMLElement;
};

afterEach(() => {
  cleanup();
  Modal.destroyAll();
});

beforeEach(() => {
  vi.clearAllMocks();
  menuState.status = 'ready';
  menuState.template = TEMPLATE;
  mockedUsePermissions.mockReturnValue([true, true]);
  mockedGetPrefs.mockResolvedValue(prefsResponse([]));
  mockedSavePrefs.mockResolvedValue({ version: 4, request_id: 'req-1' });
  mockedResetPrefs.mockResolvedValue({ version: 5, request_id: 'req-2' });
});

describe('MenuPrefsPage 渲染', () => {
  it('渲染标题、描述与按模板顺序排列的菜单行，并标注模板默认隐藏项', async () => {
    render(<MenuPrefsPage />);

    expect(await screen.findByText('会员管理')).toBeInTheDocument();
    expect(screen.getByText('菜单设置')).toBeInTheDocument();
    expect(
      screen.getByText('根据个人使用习惯，自定义工作台菜单的显示和排列。'),
    ).toBeInTheDocument();

    const rows = rowTexts();
    expect(rows).toHaveLength(3);
    expect(rows[0]).toContain('1');
    expect(rows[0]).toContain('会员管理');
    expect(rows[1]).toContain('工作台');
    expect(rows[2]).toContain('任务流转');

    // /dashboard 在模板中 visible=false → 标记「模板默认隐藏」
    expect(screen.getAllByTestId('template-hidden-tag')).toHaveLength(1);
    expect(screen.getByText('模板默认隐藏')).toBeInTheDocument();

    // 无改动时保存按钮禁用
    expect(saveButton()).toBeDisabled();
  });

  it('偏好中已失效的菜单不会出现在列表里', async () => {
    mockedGetPrefs.mockResolvedValue(
      prefsResponse([
        { menu_code: '/removed-menu', enabled: true, sort_order: 1 },
        { menu_code: '/task', enabled: true, sort_order: 2 },
      ]),
    );

    render(<MenuPrefsPage />);
    await screen.findByText('任务流转');

    expect(screen.queryByText('/removed-menu')).toBeNull();
    // 偏好内的 /task 排在最前，其余沿用模板顺序
    expect(rowLabels()).toEqual(['任务流转', '会员管理', '工作台']);
  });
});

describe('MenuPrefsPage 编辑与保存', () => {
  it('切换显示开关后出现未保存提示，保存按钮可用', async () => {
    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(screen.getAllByRole('switch')[0]);

    expect(await screen.findByText('有尚未保存的修改')).toBeInTheDocument();
    expect(saveButton()).not.toBeDisabled();
  });

  it('上移 / 下移与相邻行交换位置，并同步序号', async () => {
    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(screen.getAllByRole('button', { name: '上移' })[1]);

    await waitFor(() => expect(rowLabels()).toEqual(['工作台', '会员管理', '任务流转']));
    expect(rowTexts()[0]).toContain('1');
    expect(rowTexts()[1]).toContain('2');

    fireEvent.click(screen.getAllByRole('button', { name: '下移' })[0]);
    await waitFor(() => expect(rowLabels()).toEqual(['会员管理', '工作台', '任务流转']));
  });

  it('首行不能上移、末行不能下移', async () => {
    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    expect(screen.getAllByRole('button', { name: '上移' })[0]).toBeDisabled();
    expect(screen.getAllByRole('button', { name: '下移' })[2]).toBeDisabled();
  });

  it('保存时提交完整偏好（含版本号），成功后重新加载偏好并刷新菜单', async () => {
    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(screen.getAllByRole('switch')[0]);
    fireEvent.click(saveButton());

    await waitFor(() => expect(mockedSavePrefs).toHaveBeenCalledTimes(1));
    expect(mockedSavePrefs).toHaveBeenCalledWith({
      expected_version: 3,
      preferences: [
        { menu_code: '/member', enabled: false, sort_order: 1 },
        { menu_code: '/dashboard', enabled: false, sort_order: 2 },
        { menu_code: '/task', enabled: true, sort_order: 3 },
      ],
    });

    // 保存成功 → 重新加载偏好 + 通知菜单重新计算
    await waitFor(() => expect(mockedGetPrefs).toHaveBeenCalledTimes(2));
    expect(mockedMenuRefresh).toHaveBeenCalledTimes(1);
    expect(await screen.findByText('菜单设置已保存')).toBeInTheDocument();
  });

  it('保存失败（非版本冲突）显示失败提示，不刷新菜单', async () => {
    mockedSavePrefs.mockRejectedValueOnce(new ApiError('bad request', 400));

    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(screen.getAllByRole('switch')[0]);
    fireEvent.click(saveButton());

    expect(await screen.findByText('菜单设置保存失败')).toBeInTheDocument();
    expect(mockedMenuRefresh).not.toHaveBeenCalled();
    // 保留用户当前编辑结果
    expect(saveButton()).not.toBeDisabled();
  });

  it('版本冲突（36001）提示并重新拉取最新配置', async () => {
    mockedSavePrefs.mockRejectedValueOnce(new ApiError('version conflict', 36001));

    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(screen.getAllByRole('switch')[0]);
    fireEvent.click(saveButton());

    expect(
      await screen.findByText(
        '菜单设置已在其他设备更新，已为你重新加载最新配置，请确认后再次保存。',
      ),
    ).toBeInTheDocument();
    // 初始加载 + 冲突后重新加载
    await waitFor(() => expect(mockedGetPrefs).toHaveBeenCalledTimes(2));
    expect(mockedMenuRefresh).not.toHaveBeenCalled();
  });
});

describe('MenuPrefsPage 预览', () => {
  it('预览展示最终顺序，隐藏项置灰并标注', async () => {
    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(screen.getByRole('button', { name: /预\s*览/ }));

    const preview = await waitFor(() => screen.getByTestId('menu-prefs-preview'));
    expect(within(preview).getByText('会员管理')).toBeInTheDocument();
    expect(within(preview).getByText('工作台')).toBeInTheDocument();
    // /dashboard 模板默认隐藏 → 预览中标注「已隐藏」
    expect(within(preview).getAllByText('已隐藏')).toHaveLength(1);
  });
});

describe('MenuPrefsPage 恢复默认', () => {
  it('二次确认后才调用 reset，成功后刷新菜单', async () => {
    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(resetButton());

    const dialog = await findConfirmDialog();
    expect(dialog.textContent).toContain('恢复默认菜单');
    expect(mockedResetPrefs).not.toHaveBeenCalled();

    fireEvent.click(dialog.querySelector('.ant-btn-primary') as Element);

    await waitFor(() => expect(mockedResetPrefs).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(mockedGetPrefs).toHaveBeenCalledTimes(2));
    expect(mockedMenuRefresh).toHaveBeenCalledTimes(1);
    expect(await screen.findByText('已恢复默认菜单')).toBeInTheDocument();
  });

  it('取消确认框不调用 reset', async () => {
    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(resetButton());
    const dialog = await findConfirmDialog();
    fireEvent.click(dialog.querySelector('.ant-btn-default') as Element);

    expect(mockedResetPrefs).not.toHaveBeenCalled();
  });
});

describe('MenuPrefsPage 权限', () => {
  it('缺少 update 权限时保存按钮不可用，开关与排序按钮禁用', async () => {
    mockedUsePermissions.mockReturnValue([false, true]);

    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    expect(saveButton()).toBeDisabled();
    expect(screen.getAllByRole('switch')[0]).toBeDisabled();
    expect(screen.getAllByRole('button', { name: '上移' })[1]).toBeDisabled();
  });

  it('缺少 reset 权限时恢复默认按钮不可用', async () => {
    mockedUsePermissions.mockReturnValue([true, false]);

    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    expect(resetButton()).toBeDisabled();
  });

  it('无 update / reset 权限时不发起写请求', async () => {
    mockedUsePermissions.mockReturnValue([false, false]);

    render(<MenuPrefsPage />);
    await screen.findByText('会员管理');

    fireEvent.click(saveButton());
    fireEvent.click(resetButton());

    expect(mockedSavePrefs).not.toHaveBeenCalled();
    expect(mockedResetPrefs).not.toHaveBeenCalled();
  });
});
