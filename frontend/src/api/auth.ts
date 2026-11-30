import request from './request';
import type {
  CASExchangeResponse,
  CASRegisterRequest,
  CASStatusResponse,
  LoginRequest,
  LoginResponse,
  RegisterRequest,
  UserInfo,
} from '@/types/api';

// 登录
export function login(params: LoginRequest): Promise<LoginResponse> {
  return request.post('/auth/login', params);
}

// 注册
export function register(params: RegisterRequest): Promise<{ id: string; username: string }> {
  return request.post('/auth/register', params);
}

// 登出（refresh token 由 HttpOnly Cookie 自动携带）
export function logout(): Promise<void> {
  return request.post('/auth/logout', {});
}

// 获取当前用户信息
export function getCurrentUser(): Promise<UserInfo> {
  return request.get('/auth/me');
}

// 修改密码
export function changePassword(params: { old_password: string; new_password: string }): Promise<void> {
  return request.put('/auth/password', params);
}

export function getCasStatus(): Promise<CASStatusResponse> {
  return request.get('/auth/cas/status');
}

export function getCasLoginURL(redirect?: string): string {
  const base = import.meta.env.VITE_API_BASE_URL || '/api/v1';
  const query = redirect ? `?redirect=${encodeURIComponent(redirect)}` : '';
  return `${base}/auth/cas/login${query}`;
}

export function exchangeCasCode(code: string): Promise<CASExchangeResponse> {
  return request.post('/auth/cas/exchange', { code });
}

export function registerWithCasToken(params: CASRegisterRequest): Promise<CASExchangeResponse> {
  return request.post('/auth/cas/register', params);
}

export function verifyEmail(token: string): Promise<{ verified: boolean }> {
  return request.post('/auth/verify-email', { token });
}

export function resendVerification(identifier: string): Promise<void> {
  return request.post('/auth/resend-verification', { identifier });
}
