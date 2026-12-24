import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { Modal } from 'antd';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import WorkspaceTemplatePage from './WorkspaceTemplatePage';
import {
  activateWorkspaceTemplate,
  createWorkspaceTemplate,
  deleteWorkspaceTemplate,
  getWorkspaceTemplate,
  listWorkspaceTemplates,
  updateWorkspaceTemplate,
  type WorkspaceTemplate,
} from '@/api/workspace';
import { usePermissions } from '@/hooks/usePermission';

vi.mock('@/api/workspace', () => ({
  listWorkspaceTemplates: vi.fn(),
  getWorkspaceTemplate: vi.fn(),
  createWorkspaceTemplate: vi.fn(),
  updateWorkspaceTemplate: vi.fn(),
  activateWorkspaceTemplate: vi.fn(),
  deleteWorkspaceTemplate: vi.fn(),
}));
vi.mock('@/hooks/usePermission', () => ({ usePermissions: vi.fn() }));

// 菜单缓存层单独有 Redux 集成测试，这里只关注「页面是否触发刷新」。
const { mockedMenuRefresh } = vi.hoisted(() => ({ mockedMenuRefresh: vi.fn() }));
vi.mock('@/hooks/useMenuData', () => ({
  useMenuData: () => ({ refresh: mockedMenuRefresh, status: 'ready' }),
}));

const mockedList = vi.mocked(listWorkspaceTemplates);
const mockedGet = vi.mocked(getWorkspaceTemplate);
const mockedCreate = vi.mocked(createWorkspaceTemplate);
const mockedUpdate = vi.mocked(updateWorkspaceTemplate);
const mockedActivate = vi.mocked(activateWorkspaceTemplate);
const mockedDelete = vi.mocked(deleteWorkspaceTemplate);
const mockedUsePermissions = vi.mocked(usePermissions);

const rows: WorkspaceTemplate[] = [
  {
    id: 'tpl-default',
    code: 'default',
    name: '默认模板',
    description: '当前系统默认菜单形态',
    is_system: true,
    is_active: true,
    menu_config: [
      { path: '/dashboard', visible: true, group_key: 'work' },
      { path: '/member', visible: true, group_key: 'recruit' },
    ],
    created_by: null,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-02T03:04:05Z',
  },
  {
    id: 'tpl-custom',
    code: 'custom_a',
    name: '自定义模板',
    description: '',
    is_system: false,
    is_active: false,
    menu_config: null,
    created_by: 'u-1',
    created_at: '2026-12-03T00:00:00Z',
    updated_at: '2026-12-03T00:00:00Z',
  },
];

const detailCustom: WorkspaceTemplate = {
  ...rows[1],
  menu_config: [
    { path: '/task', visible: false, group_key: null },
    { path: '/meeting', visible: true, group_key: 'collab' },
  ],
};

const pageOf = (list: WorkspaceTemplate[], total: number) => ({
  list,
  total,
  page: 1,
  page_size: 10,
});

afterEach(() => {
  cleanup();
  // Modal.confirm 渲染在 RTL 容器之外，必须显式销毁，避免串到下一个用例
  Modal.destroyAll();
});

beforeEach(() => {
  vi.clearAllMocks();
  mockedUsePermissions.mockReturnValue([true, true]); // [canCreate, canUpdate]
  mockedList.mockResolvedValue(pageOf(rows, rows.length));
  mockedGet.mockResolvedValue(detailCustom);
  mockedCreate.mockResolvedValue(undefined);
  mockedUpdate.mockResolvedValue(undefined);
  mockedActivate.mockResolvedValue(undefined);
  mockedDelete.mockResolvedValue(undefined);
});

const fillInput = (label: string, value: string) => {
  const input = screen.getByLabelText(label) as HTMLInputElement;
  fireEvent.change(input, { target: { value } });
};

const openCreateModal = async () => {
  fireEvent.click(screen.getByRole('button', { name: /新\s*建\s*模\s*板/ }));
  await screen.findByLabelText('模板编码');
};

const clickSave = () => {
  fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }));
};

describe('WorkspaceTemplatePage 列表展示', () => {
  it('按后端字段渲染名称、编码、类型、激活状态、菜单项数量与更新时间', async () => {
    render(<WorkspaceTemplatePage />);

    await screen.findByText('默认模板');
    expect(screen.getByText('default')).toBeInTheDocument();
    expect(screen.getByText('系统内置')).toBeInTheDocument();
    expect(screen.getByText('自定义')).toBeInTheDocument();
    expect(screen.getByText('已激活')).toBeInTheDocument();
    expect(screen.getByText('未激活')).toBeInTheDocument();
    // 默认模板配置 2 项，自定义模板 menu_config 为 null 时归一为 0
    expect(screen.getByText('2')).toBeInTheDocument();
    expect(screen.getByText('0')).toBeInTheDocument();
    expect(screen.getByText('2026-12-02 11:04')).toBeInTheDocument();
  });

  it('首屏按 page=1 / page_size=10 请求服务端分页', async () => {
    render(<WorkspaceTemplatePage />);

    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ page: 1, page_size: 10 }));
  });

  it('空数据时显示空状态文案', async () => {
    mockedList.mockResolvedValue(pageOf([], 0));

    render(<WorkspaceTemplatePage />);

    expect(await screen.findByText('暂无模板')).toBeInTheDocument();
  });
});

describe('WorkspaceTemplatePage 分页', () => {
  it('切换到第 2 页时带 page=2 重新请求', async () => {
    mockedList.mockResolvedValue(pageOf(rows, 25));

    const { container } = render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    const page2 = container.querySelector('.ant-pagination-item-2');
    expect(page2).not.toBeNull();
    fireEvent.click(page2 as Element);

    await waitFor(() => expect(mockedList).toHaveBeenLastCalledWith({ page: 2, page_size: 10 }));
  });
});

describe('WorkspaceTemplatePage 失败处理', () => {
  it('请求失败时显示错误提示与重试按钮，点击后重新请求', async () => {
    mockedList.mockRejectedValueOnce(new Error('boom'));

    render(<WorkspaceTemplatePage />);

    // 错误态同时出现在 Alert 与表格空文案中，这里用 role=alert 精确定位
    expect(await screen.findByRole('alert')).toHaveTextContent('模板列表加载失败');
    // antd Button 会在两个汉字之间插入空格，故用正则匹配
    fireEvent.click(screen.getByRole('button', { name: /重\s*试/ }));

    await waitFor(() => expect(mockedList).toHaveBeenCalledTimes(2));
  });

  it('恢复成功后清掉错误提示并渲染数据', async () => {
    mockedList.mockRejectedValueOnce(new Error('boom'));

    render(<WorkspaceTemplatePage />);
    await screen.findByRole('alert');

    fireEvent.click(screen.getByRole('button', { name: /重\s*试/ }));

    expect(await screen.findByText('默认模板')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).toBeNull();
  });
});

describe('WorkspaceTemplatePage 权限控制', () => {
  it('有 workspace:create 时显示「新建模板」按钮，无权限时不显示', async () => {
    mockedUsePermissions.mockReturnValue([true, true]);
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(screen.getByRole('button', { name: /新\s*建\s*模\s*板/ })).toBeInTheDocument();

    cleanup();
    mockedUsePermissions.mockReturnValue([false, true]);
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(screen.queryByRole('button', { name: /新\s*建\s*模\s*板/ })).toBeNull();
  });

  it('有 workspace:update 时每行显示「编辑模板」按钮，无权限时隐藏编辑入口', async () => {
    mockedUsePermissions.mockReturnValue([true, true]);
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(screen.getAllByRole('button', { name: /编\s*辑\s*模\s*板/ })).toHaveLength(2);

    cleanup();
    mockedUsePermissions.mockReturnValue([true, false]);
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(screen.queryByRole('button', { name: /编\s*辑\s*模\s*板/ })).toBeNull();
    // 没有编辑权限仍保留只读详情入口（PRD §9.1）
    expect(screen.getAllByRole('button', { name: /查\s*看/ })).toHaveLength(2);
  });

  it('无任何操作权限时新建与编辑按钮均不出现', async () => {
    mockedUsePermissions.mockReturnValue([false, false]);
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(screen.queryByRole('button', { name: /新\s*建\s*模\s*板/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /编\s*辑\s*模\s*板/ })).toBeNull();
  });
});

describe('WorkspaceTemplatePage 只读详情', () => {
  /** 表格内「查看」按钮（排除确认框等同名按钮）。 */
  const viewButtons = () =>
    within(screen.getByRole('table')).queryAllByRole('button', { name: /查\s*看/ });

  /** 详情弹窗（antd Modal 渲染在 RTL 容器之外，用类名定位）。 */
  const withinDetail = () => within(document.querySelector('.ant-modal') as HTMLElement);

  it('仅有 workspace:read 的用户也能查看模板完整信息（基本信息 + 菜单/分组/顺序）', async () => {
    // 除详情外的写权限全部收回：能看页面（路由已守卫 read）即可查看详情
    mockedUsePermissions.mockReturnValue([false, false, false, false]);
    mockedGet.mockResolvedValue(rows[0]);

    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(viewButtons()[0]);
    await waitFor(() => expect(mockedGet).toHaveBeenCalledWith('tpl-default'));

    expect(await screen.findByText('模板详情')).toBeInTheDocument();
    const detail = withinDetail();
    // 基本信息（表格行里也有同名文本，因此限定在弹窗内断言）
    expect(detail.getByText('当前系统默认菜单形态')).toBeInTheDocument();
    expect(detail.getByText('default')).toBeInTheDocument();
    expect(detail.getByText('系统内置')).toBeInTheDocument();
    // 菜单配置：表头（顺序/分组）与菜单名称、分组名称
    // Table 设了纵向滚动，rc-table 会额外渲染一行隐藏的测量表头，故用 getAllByText
    expect(detail.getAllByText('顺序')[0]).toBeInTheDocument();
    expect(detail.getAllByText('分组')[0]).toBeInTheDocument();
    expect(detail.getByText('工作台')).toBeInTheDocument();
    expect(detail.getByText('我的工作')).toBeInTheDocument();
    expect(detail.getByText('成员与招新')).toBeInTheDocument();
  });

  it('详情视图只读：不提供保存/输入，也不触发任何写操作', async () => {
    mockedUsePermissions.mockReturnValue([true, true, true, true]);
    mockedGet.mockResolvedValue(rows[0]);

    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(viewButtons()[0]);
    await screen.findByText('模板详情');

    const detail = withinDetail();
    expect(detail.queryByRole('button', { name: /保\s*存/ })).toBeNull();
    expect(detail.queryByLabelText('模板名称')).toBeNull();
    expect(detail.queryByLabelText('模板编码')).toBeNull();
    // 关闭按钮是唯一操作
    fireEvent.click(detail.getByRole('button', { name: /关\s*闭/ }));
    await waitFor(() => expect(screen.queryByText('模板详情')).toBeNull());

    expect(mockedCreate).not.toHaveBeenCalled();
    expect(mockedUpdate).not.toHaveBeenCalled();
    expect(mockedDelete).not.toHaveBeenCalled();
    expect(mockedActivate).not.toHaveBeenCalled();
  });

  it('详情加载失败时关闭弹窗，不展示半成品数据', async () => {
    mockedGet.mockRejectedValueOnce(new Error('forbidden'));

    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(viewButtons()[0]);
    await waitFor(() => expect(mockedGet).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByText('模板详情')).toBeNull());
  });
});

describe('WorkspaceTemplatePage 新建模板', () => {
  it('点击新建按钮打开表单，包含编码、名称、描述与菜单配置字段', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    await openCreateModal();

    expect(screen.getByLabelText('模板编码')).toBeInTheDocument();
    expect(screen.getByLabelText('模板名称')).toBeInTheDocument();
    expect(screen.getByText('描述')).toBeInTheDocument();
    expect(screen.getByText('菜单配置')).toBeInTheDocument();
  });

  it('空表单提交时触发必填校验（编码、名称）', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    await openCreateModal();

    clickSave();

    expect(await screen.findAllByText('请输入模板编码')).not.toHaveLength(0);
    expect(await screen.findAllByText('请输入模板名称')).not.toHaveLength(0);
    expect(mockedCreate).not.toHaveBeenCalled();
  });

  it('填写合法内容后提交调用 createWorkspaceTemplate 并刷新列表', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    await openCreateModal();

    fillInput('模板编码', 'tpl_new');
    fillInput('模板名称', '新模板');
    fillInput('描述', 'desc');
    clickSave();

    await waitFor(() => expect(mockedCreate).toHaveBeenCalledTimes(1));
    expect(mockedCreate).toHaveBeenCalledWith({
      code: 'tpl_new',
      name: '新模板',
      description: 'desc',
      menu_config: [],
    });
    // 成功后关闭表单并刷新列表
    await waitFor(() => expect(screen.queryByLabelText('模板编码')).toBeNull());
    expect(mockedList).toHaveBeenCalled();
  });

  it('创建失败时保留表单内容且不关闭弹窗', async () => {
    mockedCreate.mockRejectedValueOnce(new Error('code duplicate'));
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    await openCreateModal();

    fillInput('模板编码', 'dup');
    fillInput('模板名称', '重复模板');
    clickSave();

    await waitFor(() => expect(mockedCreate).toHaveBeenCalledTimes(1));
    // 弹窗仍打开，输入值保留
    expect(screen.getByLabelText('模板编码')).toHaveValue('dup');
    expect(screen.getByLabelText('模板名称')).toHaveValue('重复模板');
  });
});

describe('WorkspaceTemplatePage 编辑模板', () => {
  it('点击编辑后请求详情并回填表单', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    const editButtons = screen.getAllByRole('button', { name: /编\s*辑\s*模\s*板/ });
    fireEvent.click(editButtons[1]); // 自定义模板行

    await waitFor(() => expect(mockedGet).toHaveBeenCalledWith('tpl-custom'));
    await screen.findByLabelText('模板编码');

    expect(screen.getByLabelText('模板编码')).toHaveValue('custom_a');
    expect(screen.getByLabelText('模板名称')).toHaveValue('自定义模板');
  });

  it('编辑模式下编码字段不可修改', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(screen.getAllByRole('button', { name: /编\s*辑\s*模\s*板/ })[1]);
    await screen.findByLabelText('模板编码');

    expect(screen.getByLabelText('模板编码')).toBeDisabled();
  });

  it('编辑保存调用 updateWorkspaceTemplate 且不含 code，成功后刷新列表', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(screen.getAllByRole('button', { name: /编\s*辑\s*模\s*板/ })[1]);
    await screen.findByLabelText('模板编码');

    fillInput('模板名称', '改名后的模板');
    clickSave();

    await waitFor(() => expect(mockedUpdate).toHaveBeenCalledTimes(1));
    const [id, payload] = mockedUpdate.mock.calls[0];
    expect(id).toBe('tpl-custom');
    expect(payload).not.toHaveProperty('code');
    expect(payload.name).toBe('改名后的模板');
    // 成功后关闭并刷新
    await waitFor(() => expect(screen.queryByLabelText('模板编码')).toBeNull());
    expect(mockedList).toHaveBeenCalled();
  });

  it('编辑失败时保留输入且不关闭弹窗', async () => {
    mockedUpdate.mockRejectedValueOnce(new Error('invalid name'));
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(screen.getAllByRole('button', { name: /编\s*辑\s*模\s*板/ })[1]);
    await screen.findByLabelText('模板编码');

    fillInput('模板名称', '失败保留');
    clickSave();

    await waitFor(() => expect(mockedUpdate).toHaveBeenCalledTimes(1));
    expect(screen.getByLabelText('模板名称')).toHaveValue('失败保留');
    expect(screen.getByLabelText('模板编码')).toBeInTheDocument();
  });

  it('系统内置模板仍可进入编辑（以后端 Service 实际限制为准，前端不拦截）', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    // 第一行是 is_system=true 的系统内置模板，编辑按钮应可用
    const editButtons = screen.getAllByRole('button', { name: /编\s*辑\s*模\s*板/ });
    expect(editButtons[0]).not.toBeDisabled();

    fireEvent.click(editButtons[0]);
    await waitFor(() => expect(mockedGet).toHaveBeenCalledWith('tpl-default'));
    await screen.findByLabelText('模板编码');

    // 编码在编辑态不可改，但名称可改
    expect(screen.getByLabelText('模板编码')).toBeDisabled();
    fillInput('模板名称', '修改系统模板名');
    clickSave();

    // 第一行同时是当前激活模板 → PRD §3.4 要求保存前二次确认
    expect(mockedUpdate).not.toHaveBeenCalled();
    clickDialogOk(await findConfirmDialog());

    await waitFor(() =>
      expect(mockedUpdate).toHaveBeenCalledWith(
        'tpl-default',
        expect.objectContaining({ name: '修改系统模板名' }),
      ),
    );
  });

  it('编辑当前激活模板时，取消二次确认不发送更新请求', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(screen.getAllByRole('button', { name: /编\s*辑\s*模\s*板/ })[0]);
    await waitFor(() => expect(mockedGet).toHaveBeenCalledWith('tpl-default'));
    await screen.findByLabelText('模板编码');

    fillInput('模板名称', '取消保存');
    clickSave();

    const dialog = await findConfirmDialog();
    expect(dialog.textContent).toContain('默认模板');
    clickDialogCancel(dialog);

    expect(mockedUpdate).not.toHaveBeenCalled();
    // 表单保持打开且保留输入
    expect(screen.getByLabelText('模板名称')).toHaveValue('取消保存');
  });
});

// ---------------------------------------------------------------------------
// 3.3.3 菜单编辑器：排序 / 可见性 / 分组 / 预览
// ---------------------------------------------------------------------------

/** 三条菜单项：两条属 work 分组，一条 /activity 无默认分组（落入未分组区域）。 */
const detailTriple: WorkspaceTemplate = {
  ...rows[1],
  menu_config: [
    { path: '/dashboard', visible: true, group_key: 'work' },
    { path: '/task', visible: true, group_key: 'work' },
    { path: '/activity', visible: true, group_key: null },
  ],
};

/** 覆盖 work / resources / org 与未分组，用于校验分组渲染顺序。 */
const detailGrouped: WorkspaceTemplate = {
  ...rows[1],
  menu_config: [
    { path: '/system', visible: true, group_key: 'org' },
    { path: '/files', visible: true, group_key: 'resources' },
    { path: '/dashboard', visible: true, group_key: null },
    { path: '/activity', visible: true, group_key: null },
  ],
};

/** 读取编辑器内每行 path 下拉当前显示的文本，用来断言 Form.List 的真实顺序。 */
const editorPathOrder = (): string[] =>
  Array.from(document.querySelectorAll('.ant-select-selection-item'))
    .map((el) => el.getAttribute('title') ?? el.textContent ?? '')
    // 每行有两个 Select（path、group_key），偶数位是 path
    .filter((_, index) => index % 2 === 0);

const openEditor = async (template: WorkspaceTemplate, expectedOrder: string[]) => {
  mockedGet.mockResolvedValue(template);
  render(<WorkspaceTemplatePage />);
  await screen.findByText('默认模板');
  fireEvent.click(screen.getAllByRole('button', { name: /编\s*辑\s*模\s*板/ })[1]);
  await screen.findByLabelText('模板编码');
  await waitFor(() => expect(editorPathOrder()).toEqual(expectedOrder));
};

const preview = () => within(screen.getByTestId('menu-preview'));

describe('WorkspaceTemplatePage 菜单项排序', () => {
  const initial = ['工作台', '任务流转', '活动管理'];

  it('第一项上移按钮禁用、最后一项下移按钮禁用', async () => {
    await openEditor(detailTriple, initial);

    const up = screen.getAllByRole('button', { name: '上移' });
    const down = screen.getAllByRole('button', { name: '下移' });
    expect(up).toHaveLength(3);
    expect(down).toHaveLength(3);

    expect(up[0]).toBeDisabled();
    expect(down[0]).not.toBeDisabled();
    expect(up[2]).not.toBeDisabled();
    expect(down[2]).toBeDisabled();
    // 中间项两个方向都可用
    expect(up[1]).not.toBeDisabled();
    expect(down[1]).not.toBeDisabled();
  });

  it('中间项点击上移后与上一项交换位置', async () => {
    await openEditor(detailTriple, initial);

    fireEvent.click(screen.getAllByRole('button', { name: '上移' })[1]);

    await waitFor(() => expect(editorPathOrder()).toEqual(['任务流转', '工作台', '活动管理']));
    // 预览同步反映新顺序（同一分组内按配置顺序）
    expect(preview().getByText('任务流转')).toBeInTheDocument();
  });

  it('中间项点击下移后与下一项交换位置', async () => {
    await openEditor(detailTriple, initial);

    fireEvent.click(screen.getAllByRole('button', { name: '下移' })[1]);

    await waitFor(() => expect(editorPathOrder()).toEqual(['工作台', '活动管理', '任务流转']));
  });

  it('首项点击上移、末项点击下移都不会改变顺序', async () => {
    await openEditor(detailTriple, initial);

    fireEvent.click(screen.getAllByRole('button', { name: '上移' })[0]);
    fireEvent.click(screen.getAllByRole('button', { name: '下移' })[2]);

    expect(editorPathOrder()).toEqual(initial);
  });

  it('保存时按调整后的数组顺序提交 menu_config', async () => {
    await openEditor(detailTriple, initial);

    fireEvent.click(screen.getAllByRole('button', { name: '上移' })[1]);
    await waitFor(() => expect(editorPathOrder()).toEqual(['任务流转', '工作台', '活动管理']));

    clickSave();

    await waitFor(() => expect(mockedUpdate).toHaveBeenCalledTimes(1));
    const [, payload] = mockedUpdate.mock.calls[0];
    expect(payload.menu_config?.map((item) => item.path)).toEqual([
      '/task',
      '/dashboard',
      '/activity',
    ]);
    // 排序不改变其它字段
    expect(payload.menu_config?.[0]).toEqual({
      path: '/task',
      visible: true,
      group_key: 'work',
    });
  });
});

describe('WorkspaceTemplatePage 菜单可见性', () => {
  const initial = ['工作台', '任务流转', '活动管理'];

  it('隐藏项不再出现在预览中，但仍保留在表单数据里', async () => {
    await openEditor(detailTriple, initial);

    fireEvent.click(screen.getAllByRole('switch')[0]);

    await waitFor(() => expect(preview().queryByText('工作台')).toBeNull());
    // 隐藏项数量提示
    expect(preview().getByText('已隐藏 1 项')).toBeInTheDocument();
    // 行内仍有该项，且出现隐藏标识
    expect(editorPathOrder()).toEqual(initial);
    expect(screen.getAllByText('已隐藏')).toHaveLength(1);

    clickSave();

    await waitFor(() => expect(mockedUpdate).toHaveBeenCalledTimes(1));
    const [, payload] = mockedUpdate.mock.calls[0];
    // 隐藏项不因隐藏而丢失，只是 visible=false
    expect(payload.menu_config).toEqual([
      { path: '/dashboard', visible: false, group_key: 'work' },
      { path: '/task', visible: true, group_key: 'work' },
      { path: '/activity', visible: true, group_key: null },
    ]);
  });

  it('取消隐藏后预览立即恢复该项', async () => {
    await openEditor(detailTriple, initial);

    const firstSwitch = screen.getAllByRole('switch')[0];
    fireEvent.click(firstSwitch);
    await waitFor(() => expect(preview().queryByText('工作台')).toBeNull());

    fireEvent.click(firstSwitch);

    await waitFor(() => expect(preview().getByText('工作台')).toBeInTheDocument());
    expect(preview().getByText('已隐藏 0 项')).toBeInTheDocument();
    expect(screen.queryAllByText('已隐藏')).toHaveLength(0);
  });

  it('隐藏操作不改变 path 与 group_key', async () => {
    await openEditor(detailTriple, initial);

    fireEvent.click(screen.getAllByRole('switch')[1]);
    clickSave();

    await waitFor(() => expect(mockedUpdate).toHaveBeenCalledTimes(1));
    const [, payload] = mockedUpdate.mock.calls[0];
    expect(payload.menu_config?.[1]).toEqual({
      path: '/task',
      visible: false,
      group_key: 'work',
    });
  });

  it('隐藏项数量提示与实际隐藏条数一致', async () => {
    await openEditor(detailTriple, initial);

    fireEvent.click(screen.getAllByRole('switch')[1]);
    fireEvent.click(screen.getAllByRole('switch')[2]);

    await waitFor(() => expect(preview().getByText('已隐藏 2 项')).toBeInTheDocument());
    expect(preview().getByText('已显示 1 项')).toBeInTheDocument();
    expect(screen.getAllByText('已隐藏')).toHaveLength(2);
  });

  it('全部隐藏时预览显示空状态', async () => {
    await openEditor(detailTriple, initial);

    screen.getAllByRole('switch').forEach((node) => fireEvent.click(node));

    await waitFor(() => expect(preview().getByText('全部菜单项均已隐藏')).toBeInTheDocument());
    expect(preview().getByText('已显示 0 项')).toBeInTheDocument();
    expect(preview().queryByText('工作台')).toBeNull();
    expect(preview().queryByText('不分组')).toBeNull();
  });
});

describe('WorkspaceTemplatePage 分组与预览结构', () => {
  it('分组变更后预览即时更新到新分组', async () => {
    await openEditor(detailTriple, ['工作台', '任务流转', '活动管理']);

    // 第 1 行的 group_key 下拉（combobox 顺序：0=path,1=group,2=path,3=group …）
    fireEvent.mouseDown(screen.getAllByRole('combobox')[1]);
    fireEvent.click(await screen.findByText('协作与活动'));

    await waitFor(() => expect(preview().getByText('协作与活动')).toBeInTheDocument());
    // 任务流转已移出「我的工作」，分组顺序上仍按 MENU_GROUPS 排列
    const text = screen.getByTestId('menu-preview').textContent ?? '';
    expect(text.indexOf('我的工作')).toBeLessThan(text.indexOf('协作与活动'));
  });

  it('预览分组顺序符合 MENU_GROUPS 定义，未分组恒在最后', async () => {
    await openEditor(detailGrouped, ['系统管理', '文件管理', '工作台', '活动管理']);

    const text = screen.getByTestId('menu-preview').textContent ?? '';
    const order = ['我的工作', '资源与财务', '组织与系统', '不分组'].map((label) =>
      text.indexOf(label),
    );
    order.forEach((index) => expect(index).toBeGreaterThan(-1));
    // 严格递增 = 符合 MENU_GROUPS 声明顺序
    expect(order).toEqual([...order].sort((a, b) => a - b));
  });

  it('未分组菜单显示在独立的未分组区域', async () => {
    await openEditor(detailTriple, ['工作台', '任务流转', '活动管理']);

    const text = screen.getByTestId('menu-preview').textContent ?? '';
    expect(text.indexOf('不分组')).toBeGreaterThan(-1);
    // 活动管理位于「不分组」标题之后
    expect(text.indexOf('活动管理')).toBeGreaterThan(text.indexOf('不分组'));
    // 工作台在「我的工作」分组内，不会被塞进未分组
    expect(text.indexOf('工作台')).toBeLessThan(text.indexOf('不分组'));
  });

  it('预览使用当前表单数据而非初始模板数据', async () => {
    await openEditor(detailTriple, ['工作台', '任务流转', '活动管理']);

    // 删除第一行后预览立即少一项（证明预览不是静态快照）
    fireEvent.click(screen.getAllByRole('button', { name: /删\s*除/ })[0]);

    await waitFor(() => expect(preview().queryByText('工作台')).toBeNull());
    expect(preview().getByText('任务流转')).toBeInTheDocument();
    expect(preview().getByText('已显示 2 项')).toBeInTheDocument();
  });
});

// ---------------------------------------------------------------------------
// 3.3.4 激活 / 删除 / 菜单缓存刷新
// ---------------------------------------------------------------------------

/** 接受任意数量权限的 mock（顺序：create / update / apply / delete）。 */
const grantPermissions = (create: boolean, update: boolean, apply: boolean, remove: boolean) => {
  mockedUsePermissions.mockReturnValue([create, update, apply, remove]);
};

/** Modal.confirm 渲染在 RTL 容器之外，用 document 查询定位。 */
const findConfirmDialog = async (): Promise<HTMLElement> => {
  await waitFor(() => expect(document.querySelector('.ant-modal-confirm')).not.toBeNull());
  return document.querySelector('.ant-modal-confirm') as HTMLElement;
};

const clickDialogOk = (dialog: HTMLElement) =>
  fireEvent.click(dialog.querySelector('.ant-btn-primary') as Element);

const clickDialogCancel = (dialog: HTMLElement) =>
  fireEvent.click(dialog.querySelector('.ant-btn-default') as Element);

const activateButtons = () =>
  within(screen.getByRole('table')).queryAllByRole('button', { name: '激活' });
const deleteButtons = () =>
  within(screen.getByRole('table')).queryAllByRole('button', { name: '删除' });

describe('WorkspaceTemplatePage 激活模板', () => {
  beforeEach(() => grantPermissions(true, true, true, true));

  it('有 workspace:apply 时显示激活按钮，无权限时不显示', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(activateButtons()).toHaveLength(2);

    cleanup();
    grantPermissions(true, true, false, true);
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(activateButtons()).toHaveLength(0);
  });

  it('当前已激活模板的激活入口为禁用态，点击不发请求', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    // 第一行 is_active=true
    const [activeRowButton] = activateButtons();
    expect(activeRowButton).toBeDisabled();

    fireEvent.click(activeRowButton);
    expect(document.querySelector('.ant-modal-confirm')).toBeNull();
    expect(mockedActivate).not.toHaveBeenCalled();
  });

  it('点击激活弹出确认框，并提示会改变工作空间菜单', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(activateButtons()[1]);

    const dialog = await findConfirmDialog();
    expect(dialog.textContent).toContain('自定义模板');
    expect(dialog.textContent).toContain('工作空间菜单');
    expect(mockedActivate).not.toHaveBeenCalled();
  });

  it('取消确认框不发送激活请求', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(activateButtons()[1]);
    clickDialogCancel(await findConfirmDialog());

    expect(mockedActivate).not.toHaveBeenCalled();
  });

  it('确认后调用 activateWorkspaceTemplate 并刷新列表与菜单缓存', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(mockedList).toHaveBeenCalledTimes(1);

    fireEvent.click(activateButtons()[1]);
    clickDialogOk(await findConfirmDialog());

    await waitFor(() => expect(mockedActivate).toHaveBeenCalledWith('tpl-custom'));
    await waitFor(() => expect(mockedList).toHaveBeenCalledTimes(2));
    expect(mockedMenuRefresh).toHaveBeenCalledTimes(1);
  });

  it('请求期间禁止重复提交', async () => {
    let resolveActivate!: () => void;
    mockedActivate.mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          resolveActivate = resolve;
        }),
    );

    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    fireEvent.click(activateButtons()[1]);
    clickDialogOk(await findConfirmDialog());
    await waitFor(() => expect(mockedActivate).toHaveBeenCalledTimes(1));

    // 进行中：该行按钮禁用，再次点击不产生第二个请求
    const pendingButton = activateButtons()[1];
    expect(pendingButton).toBeDisabled();
    fireEvent.click(pendingButton);
    expect(mockedActivate).toHaveBeenCalledTimes(1);

    resolveActivate();
    await waitFor(() => expect(mockedMenuRefresh).toHaveBeenCalledTimes(1));
  });

  it('激活失败后保留列表状态且不刷新菜单缓存', async () => {
    mockedActivate.mockRejectedValueOnce(new Error('forbidden'));
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(activateButtons()[1]);
    clickDialogOk(await findConfirmDialog());

    await waitFor(() => expect(mockedActivate).toHaveBeenCalledTimes(1));
    expect(mockedMenuRefresh).not.toHaveBeenCalled();
    // 列表未被错误地二次刷新，也没有本地伪造激活状态
    expect(mockedList).toHaveBeenCalledTimes(1);
    expect(screen.getByText('自定义模板')).toBeInTheDocument();
    expect(screen.getByText('未激活')).toBeInTheDocument();
  });
});

describe('WorkspaceTemplatePage 删除模板', () => {
  beforeEach(() => grantPermissions(true, true, true, true));

  it('有 workspace:delete 时仅对可删除模板显示删除按钮，无权限时不显示', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    // 第一行是系统预置且激活的模板 → 不提供删除入口（PRD §9.2）；
    // 第二行是普通自定义模板 → 显示删除按钮。
    expect(deleteButtons()).toHaveLength(1);
    expect(screen.getByText('自定义模板')).toBeInTheDocument();

    cleanup();
    grantPermissions(true, true, true, false);
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    expect(deleteButtons()).toHaveLength(0);
  });

  it('点击删除弹出确认框并显示模板名称', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(deleteButtons()[0]);

    const dialog = await findConfirmDialog();
    expect(dialog.textContent).toContain('自定义模板');
    expect(dialog.textContent).toContain('不可撤销');
    expect(mockedDelete).not.toHaveBeenCalled();
  });

  it('取消确认框不发送删除请求', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(deleteButtons()[0]);
    clickDialogCancel(await findConfirmDialog());

    expect(mockedDelete).not.toHaveBeenCalled();
  });

  it('确认后调用 deleteWorkspaceTemplate 并刷新列表', async () => {
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(deleteButtons()[0]);
    clickDialogOk(await findConfirmDialog());

    await waitFor(() => expect(mockedDelete).toHaveBeenCalledWith('tpl-custom'));
    await waitFor(() => expect(mockedList).toHaveBeenCalledTimes(2));
    // 删除的不是激活模板 → 不需要刷新菜单缓存
    expect(mockedMenuRefresh).not.toHaveBeenCalled();
  });

  it('请求期间禁止重复提交', async () => {
    let resolveDelete!: () => void;
    mockedDelete.mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          resolveDelete = resolve;
        }),
    );

    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');
    fireEvent.click(deleteButtons()[0]);
    clickDialogOk(await findConfirmDialog());
    await waitFor(() => expect(mockedDelete).toHaveBeenCalledTimes(1));

    const pendingButton = deleteButtons()[0];
    expect(pendingButton).toBeDisabled();
    fireEvent.click(pendingButton);
    expect(mockedDelete).toHaveBeenCalledTimes(1);

    resolveDelete();
    await waitFor(() => expect(mockedList).toHaveBeenCalledTimes(2));
  });

  it('删除失败（后端 35002 拒绝）后保留列表状态', async () => {
    mockedDelete.mockRejectedValueOnce(new Error('template protected'));
    render(<WorkspaceTemplatePage />);
    await screen.findByText('默认模板');

    fireEvent.click(deleteButtons()[0]);
    clickDialogOk(await findConfirmDialog());

    await waitFor(() => expect(mockedDelete).toHaveBeenCalledTimes(1));
    // 不本地删除行、不刷新列表、不刷新菜单
    expect(screen.getByText('自定义模板')).toBeInTheDocument();
    expect(mockedList).toHaveBeenCalledTimes(1);
    expect(mockedMenuRefresh).not.toHaveBeenCalled();
  });

  it('列表数据中该行已激活时不渲染删除入口（服务端优先，前端不伪造删除）', async () => {
    // 防御性覆盖：列表数据可能落后于服务端（该行已被激活后列表才拿到 is_active=true）。
    // 此时前端不再渲染删除入口，因此这里直接断言入口隐藏，而不是伪造一次删除。
    mockedList.mockResolvedValue(pageOf([{ ...rows[1], is_active: true, is_system: false }], 1));
    render(<WorkspaceTemplatePage />);
    await screen.findByText('自定义模板');

    expect(deleteButtons()).toHaveLength(0);
    expect(mockedDelete).not.toHaveBeenCalled();
  });
});
