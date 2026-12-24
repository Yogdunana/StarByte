import { beforeEach, describe, expect, it, vi } from 'vitest';

import request from '@/api/request';
import {
  activateWorkspaceTemplate,
  createWorkspaceTemplate,
  deleteWorkspaceTemplate,
  getActiveWorkspaceTemplate,
  getWorkspaceTemplate,
  listWorkspaceTemplates,
  updateWorkspaceTemplate,
  type ActiveWorkspaceTemplate,
  type WorkspaceTemplate,
} from './workspace';

vi.mock('@/api/request', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}));

const mockedGet = vi.mocked(request.get);
const mockedPost = vi.mocked(request.post);
const mockedPut = vi.mocked(request.put);
const mockedDelete = vi.mocked(request.delete);

const TEMPLATE: ActiveWorkspaceTemplate = {
  id: 'tpl-1',
  code: 'default',
  name: '默认模板',
  menu_config: [{ path: '/dashboard', visible: true, group_key: 'work' }],
};

const ADMIN_TEMPLATE: WorkspaceTemplate = {
  id: 'tpl-1',
  code: 'default',
  name: '默认模板',
  description: '当前系统默认菜单形态',
  is_system: true,
  is_active: true,
  menu_config: [{ path: '/dashboard', visible: true, group_key: 'work' }],
  created_by: null,
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-02T03:04:05Z',
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('getActiveWorkspaceTemplate', () => {
  it('复用统一 request 封装并以 GET 请求激活模板', async () => {
    mockedGet.mockResolvedValue(TEMPLATE);

    const result = await getActiveWorkspaceTemplate();

    expect(mockedGet).toHaveBeenCalledTimes(1);
    expect(mockedGet).toHaveBeenCalledWith('/workspace/templates/active', { signal: undefined });
    expect(result).toEqual(TEMPLATE);
  });

  it('原样透传 data=null（无激活模板）', async () => {
    mockedGet.mockResolvedValue(null);

    await expect(getActiveWorkspaceTemplate()).resolves.toBeNull();
  });

  it('透传 AbortSignal 供调用方取消', async () => {
    mockedGet.mockResolvedValue(TEMPLATE);
    const controller = new AbortController();

    await getActiveWorkspaceTemplate(controller.signal);

    expect(mockedGet).toHaveBeenCalledWith('/workspace/templates/active', {
      signal: controller.signal,
    });
  });

  it('请求失败时把错误原样抛给上层（便于 slice 记录 error）', async () => {
    mockedGet.mockRejectedValue(new Error('boom'));

    await expect(getActiveWorkspaceTemplate()).rejects.toThrow('boom');
  });
});

describe('listWorkspaceTemplates', () => {
  it('按后端分页参数请求管理端列表接口', async () => {
    mockedGet.mockResolvedValue({ list: [ADMIN_TEMPLATE], total: 1, page: 2, page_size: 10 });

    const result = await listWorkspaceTemplates({ page: 2, page_size: 10 });

    expect(mockedGet).toHaveBeenCalledWith('/system/workspace-templates', {
      params: { page: 2, page_size: 10 },
    });
    expect(result.list).toHaveLength(1);
    expect(result.total).toBe(1);
  });

  it('不传参数时把 params 原样交给 request（由后端取默认 1 / 10）', async () => {
    mockedGet.mockResolvedValue({ list: [], total: 0, page: 1, page_size: 10 });

    await listWorkspaceTemplates();

    expect(mockedGet).toHaveBeenCalledWith('/system/workspace-templates', { params: undefined });
  });

  it('不追加后端不存在的查询参数', async () => {
    mockedGet.mockResolvedValue({ list: [], total: 0, page: 1, page_size: 10 });

    await listWorkspaceTemplates({ page: 1, page_size: 10 });

    const [, config] = mockedGet.mock.calls[0];
    expect(Object.keys((config as { params: object }).params)).toEqual(['page', 'page_size']);
  });
});

describe('getWorkspaceTemplate', () => {
  it('按 id 请求详情接口', async () => {
    mockedGet.mockResolvedValue(ADMIN_TEMPLATE);

    const result = await getWorkspaceTemplate('tpl-1');

    expect(mockedGet).toHaveBeenCalledWith('/system/workspace-templates/tpl-1');
    expect(result).toEqual(ADMIN_TEMPLATE);
  });
});

describe('createWorkspaceTemplate', () => {
  it('POST 到列表接口并原样提交 code / name / menu_config', async () => {
    mockedPost.mockResolvedValue({ ...ADMIN_TEMPLATE, is_system: false, is_active: false });

    await createWorkspaceTemplate({
      code: 'custom_a',
      name: '自定义模板',
      menu_config: [{ path: '/dashboard', visible: false, group_key: 'work' }],
    });

    expect(mockedPost).toHaveBeenCalledWith('/system/workspace-templates', {
      code: 'custom_a',
      name: '自定义模板',
      menu_config: [{ path: '/dashboard', visible: false, group_key: 'work' }],
    });
  });

  it('不携带后端恒定的 is_system / is_active 字段', async () => {
    mockedPost.mockResolvedValue(ADMIN_TEMPLATE);

    await createWorkspaceTemplate({ code: 'custom_b', name: 'B' });

    const [, body] = mockedPost.mock.calls[0];
    expect(body).not.toHaveProperty('is_system');
    expect(body).not.toHaveProperty('is_active');
  });
});

describe('updateWorkspaceTemplate', () => {
  it('PUT 到详情接口并只提交可修改字段', async () => {
    mockedPut.mockResolvedValue(ADMIN_TEMPLATE);

    await updateWorkspaceTemplate('tpl-1', { name: '新名称' });

    expect(mockedPut).toHaveBeenCalledWith('/system/workspace-templates/tpl-1', { name: '新名称' });
  });

  it('请求体类型不允许携带 code（编译期约束的运行期体现）', async () => {
    mockedPut.mockResolvedValue(ADMIN_TEMPLATE);

    await updateWorkspaceTemplate('tpl-1', { description: '说明' });

    const [, body] = mockedPut.mock.calls[0];
    expect(body).not.toHaveProperty('code');
  });
});

describe('deleteWorkspaceTemplate', () => {
  it('DELETE 到详情接口', async () => {
    mockedDelete.mockResolvedValue(undefined);

    await deleteWorkspaceTemplate('tpl-1');

    expect(mockedDelete).toHaveBeenCalledWith('/system/workspace-templates/tpl-1');
  });

  it('把后端错误（如 35002）原样抛给调用方', async () => {
    mockedDelete.mockRejectedValue(new Error('系统预置或当前激活的模板禁止删除'));

    await expect(deleteWorkspaceTemplate('tpl-1')).rejects.toThrow('禁止删除');
  });
});

describe('activateWorkspaceTemplate', () => {
  it('PUT 到 activate 子路径且不发送请求体', async () => {
    mockedPut.mockResolvedValue(undefined);

    await activateWorkspaceTemplate('tpl-1');

    expect(mockedPut).toHaveBeenCalledWith('/system/workspace-templates/tpl-1/activate');
    expect(mockedPut.mock.calls[0]).toHaveLength(1);
  });
});
