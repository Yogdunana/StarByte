import type { UserInfo } from '@/types/api';

const USER_INFO_KEY = 'starbyte_user_info';

// 兼容旧版本：升级前 access/refresh token 曾写入 localStorage，加载时主动清理。
const LEGACY_TOKEN_KEYS = ['starbyte_access_token', 'starbyte_refresh_token'];

// access token 仅保存在内存中：XSS 无法从 localStorage 读取，刷新页面后丢失。
// 刷新页面时由 App 启动引导使用 HttpOnly Cookie 静默换新（见 api/request.ts）。
let accessToken = '';

export function getToken(): string {
  return accessToken;
}

export function setToken(token: string): void {
  accessToken = token;
}

export function removeToken(): void {
  accessToken = '';
  localStorage.removeItem(USER_INFO_KEY);
  LEGACY_TOKEN_KEYS.forEach((key) => localStorage.removeItem(key));
}

// 启动时清理历史遗留令牌
LEGACY_TOKEN_KEYS.forEach((key) => localStorage.removeItem(key));

// 用户信息缓存（不含任何凭据）
export function getUserInfo<T = UserInfo>(): T | null {
  const data = localStorage.getItem(USER_INFO_KEY);
  return data ? (JSON.parse(data) as T) : null;
}

export function setUserInfo(user: UserInfo): void {
  localStorage.setItem(USER_INFO_KEY, JSON.stringify(user));
}
