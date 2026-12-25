import request from './request';

/**
 * 个人菜单偏好条目（与后端 dto.MenuPreference 对齐）。
 *
 * `menu_code` 即 `routes.tsx` 顶层菜单 path（如 `/dashboard`）；
 * `sort_order` 为升序排序位，数组顺序不代表最终顺序。
 */
export interface MenuPreference {
  menu_code: string;
  enabled: boolean;
  sort_order: number;
}

/** GET /me/menu-preferences 响应；无偏好时 version=0 且 preferences 为空数组。 */
export interface MenuPreferencesResponse {
  version: number;
  preferences: MenuPreference[];
}

/** PUT /me/menu-preferences 请求体：expected_version 用于乐观锁校验。 */
export interface SaveMenuPreferencesInput {
  expected_version: number;
  preferences: MenuPreference[];
}

/** 写操作返回（保存 / 恢复默认共用），request_id 用于审计追踪。 */
export interface MenuPreferenceWriteResult {
  version: number;
  request_id: string;
}

/** 版本冲突（HTTP 409）：需提示用户刷新并重新获取最新配置。 */
export const MENU_PREFERENCE_VERSION_CONFLICT = 36001;

/** 菜单不存在或已失效（HTTP 404）。 */
export const MENU_PREFERENCE_MENU_NOT_FOUND = 36002;

/**
 * 获取个人菜单偏好（menu-prefs.preference.read）。
 *
 * 复用全局 request 实例：Token 注入、Request-ID、响应信封解包、
 * 401 刷新与统一错误提示都由拦截器处理，这里不做重复封装。
 */
export function getMyMenuPreferences(signal?: AbortSignal): Promise<MenuPreferencesResponse> {
  return request.get('/me/menu-preferences', { signal });
}

/** 保存个人菜单偏好（menu-prefs.preference.update）。 */
export function saveMyMenuPreferences(
  data: SaveMenuPreferencesInput,
): Promise<MenuPreferenceWriteResult> {
  return request.put('/me/menu-preferences', data);
}

/** 恢复默认：清除个人偏好，回落到当前模板默认配置（menu-prefs.preference.reset）。 */
export function resetMyMenuPreferences(): Promise<MenuPreferenceWriteResult> {
  return request.post('/me/menu-preferences/reset');
}
