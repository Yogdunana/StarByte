import request from './request';
import type { MenuConfigItem } from '@/router/menuGroups';
import type { PageResponse } from '@/types/api';

/**
 * 当前激活的工作空间模板。
 *
 * 与后端 dto.ActiveTemplateResponse 对齐：
 * `{ id, code, name, menu_config }`；无激活模板时后端返回 `data: null`。
 */
export interface ActiveWorkspaceTemplate {
  id: string;
  code: string;
  name: string;
  /** 数组顺序即菜单顺序；兼容后端历史数据为 null 的情况。 */
  menu_config: MenuConfigItem[] | null;
}

/**
 * 获取当前激活模板（仅需 JWT，无 workspace 权限要求）。
 *
 * 复用全局 request 实例：Token 注入、Request-ID、响应信封解包、401 刷新
 * 均由拦截器统一处理，这里不做任何重复封装。
 */
export function getActiveWorkspaceTemplate(
  signal?: AbortSignal,
): Promise<ActiveWorkspaceTemplate | null> {
  return request.get('/workspace/templates/active', { signal });
}

/**
 * 管理端模板完整响应，与后端 dto.TemplateResponse 字段一一对应。
 *
 * 注意：后端 MenuConfig 是 json.RawMessage，新建模板的空配置返回 `[]`，
 * 历史数据可能为 `null`，两者都要能渲染。
 */
export interface WorkspaceTemplate {
  id: string;
  code: string;
  name: string;
  description: string;
  is_system: boolean;
  is_active: boolean;
  menu_config: MenuConfigItem[] | null;
  created_by: string | null;
  created_at: string;
  updated_at: string;
}

/** 创建模板请求（后端 is_system / is_active 恒为 false，不在此传递）。 */
export interface CreateWorkspaceTemplateInput {
  code: string;
  name: string;
  description?: string;
  menu_config?: MenuConfigItem[];
}

/** 更新模板请求：后端 DTO 不含 code，code 不可修改。 */
export interface UpdateWorkspaceTemplateInput {
  name?: string;
  description?: string;
  menu_config?: MenuConfigItem[];
}

/** 列表查询参数：仅后端支持的 page / page_size，无 keyword。 */
export interface ListWorkspaceTemplatesParams {
  page?: number;
  page_size?: number;
}

/** 模板列表（workspace:read，服务端分页）。 */
export function listWorkspaceTemplates(
  params?: ListWorkspaceTemplatesParams,
): Promise<PageResponse<WorkspaceTemplate>> {
  return request.get('/system/workspace-templates', { params });
}

/** 模板详情（workspace:read）。 */
export function getWorkspaceTemplate(id: string): Promise<WorkspaceTemplate> {
  return request.get(`/system/workspace-templates/${id}`);
}

/** 创建自定义模板（workspace:create，创建后不自动激活）。 */
export function createWorkspaceTemplate(
  data: CreateWorkspaceTemplateInput,
): Promise<WorkspaceTemplate> {
  return request.post('/system/workspace-templates', data);
}

/** 更新模板（workspace:update，仅 name / description / menu_config）。 */
export function updateWorkspaceTemplate(
  id: string,
  data: UpdateWorkspaceTemplateInput,
): Promise<WorkspaceTemplate> {
  return request.put(`/system/workspace-templates/${id}`, data);
}

/** 删除模板（workspace:delete；系统预置与当前激活模板由后端拒绝，返回 35002）。 */
export function deleteWorkspaceTemplate(id: string): Promise<void> {
  return request.delete(`/system/workspace-templates/${id}`);
}

/** 激活模板（workspace:apply；全局唯一激活，重复激活幂等成功）。 */
export function activateWorkspaceTemplate(id: string): Promise<void> {
  return request.put(`/system/workspace-templates/${id}/activate`);
}
