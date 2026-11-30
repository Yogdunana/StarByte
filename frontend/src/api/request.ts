import i18n from '@/i18n';
import { tx } from '@/i18n/text';
import axios, { AxiosInstance, InternalAxiosRequestConfig, AxiosError } from 'axios';
import { message } from 'antd';
import { getToken, getRefreshToken, setToken, setRefreshToken, removeToken } from '@/utils/storage';
import { handleApiError, isCanceledError } from './error';
import { loginPath } from '@/utils/nextPath';

declare module 'axios' {
  interface AxiosRequestConfig {
    skipAuthRedirect?: boolean;
    silent?: boolean;
  }
}

const baseURL = import.meta.env.VITE_API_BASE_URL || '/api/v1';

const request: AxiosInstance = axios.create({
  baseURL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// 生成请求 ID
const generateRequestId = (): string => {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
};

/**
 * 创建请求取消控制器
 *
 * @example
 * ```ts
 * const { controller, signal } = createCancelToken();
 * // 发起请求
 * getUserList(params, signal);
 * // 取消请求
 * controller.abort();
 * ```
 */
export function createCancelToken(): {
  controller: AbortController;
  signal: AbortSignal;
} {
  const controller = new AbortController();
  return { controller, signal: controller.signal };
}

// GET 请求失败自动重试次数
const GET_RETRY_COUNT = 1;
// 重试延迟（ms）
const RETRY_DELAY = 500;

// 判断是否为重试条件：网络错误或 5xx 且是 GET 请求
function shouldRetry(config: InternalAxiosRequestConfig, status?: number): boolean {
  if (config.method?.toUpperCase() !== 'GET') return false;
  const retryCount = (config as { _retryCount?: number })._retryCount ?? 0;
  if (status === 429) {
    return retryCount < 2;
  }
  if (retryCount >= GET_RETRY_COUNT) return false;
  // 501 预留接口不重试
  if (status === 501) return false;
  // 网络错误（无 status）或 5xx 服务端错误时重试
  return !status || status >= 500;
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// 请求拦截器
request.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    // 添加请求 ID
    config.headers['X-Request-ID'] = generateRequestId();
    config.headers['Accept-Language'] = i18n.language;

    // 添加 Token
    const token = getToken();
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }

    return config;
  },
  (error) => Promise.reject(error),
);

// 是否正在刷新 Token
let isRefreshing = false;

interface PendingRequest {
  resolve: (token: string) => void;
  reject: (reason: unknown) => void;
}

// 等待刷新的请求队列（需同时持有 reject，刷新失败时才能让排队请求结束）
let pendingRequests: PendingRequest[] = [];

// 响应拦截器
request.interceptors.response.use(
  (response) => {
    // Blob 响应（文件下载）直接返回原始 response
    if (response.config.responseType === 'blob') {
      return response;
    }

    const { code, message: msg, data } = response.data;

    if (code === 0) {
      return data;
    }

    // 业务错误
    message.error(msg || tx('请求失败'));
    return Promise.reject(new Error(msg || tx('请求失败')));
  },
  async (error: AxiosError) => {
    // 卸载/切页取消请求：不重试、不弹「网络连接失败」
    if (isCanceledError(error)) {
      return Promise.reject(error);
    }

    const originalRequest = error.config as InternalAxiosRequestConfig;

    // 处理 401 Token 过期。skipAuthRedirect 只跳过硬跳转；无 refresh 时保留原始 AxiosError，供公开页识别 33004。
    if (error.response?.status === 401) {
      const skipRedirect = Boolean(originalRequest?.skipAuthRedirect);
      if (skipRedirect && !getRefreshToken()) {
        return Promise.reject(error);
      }

      if (!isRefreshing) {
        isRefreshing = true;

        try {
          const refreshToken = getRefreshToken();
          if (!refreshToken) {
            throw new Error(tx('无 refresh token'));
          }

          // 调用刷新 Token 接口（用 axios 直接调用，避免走拦截器循环）
          const response = await axios.post(`${baseURL}/auth/refresh`, {
            refresh_token: refreshToken,
          });

          const { access_token, refresh_token } = response.data.data;
          setToken(access_token);
          setRefreshToken(refresh_token);

          // 执行队列中的请求
          const queued = pendingRequests;
          pendingRequests = [];
          queued.forEach((item) => item.resolve(access_token));

          // 重试当前请求
          originalRequest.headers.Authorization = `Bearer ${access_token}`;
          return request(originalRequest);
        } catch {
          // 刷新失败：公开接口不硬跳转，并回传原始 401 给页面（/?next=）
          removeToken();
          // 排队中的请求必须全部失败退出，否则调用方会永久停在 loading
          const queued = pendingRequests;
          pendingRequests = [];
          queued.forEach((item) => item.reject(new Error(tx('登录已过期，请重新登录'))));
          if (!skipRedirect) {
            message.error(tx('登录已过期，请重新登录'));
            window.location.href = loginPath(window.location.pathname + window.location.search);
          }
          return Promise.reject(error);
        } finally {
          isRefreshing = false;
        }
      } else {
        // 正在刷新，加入队列等待
        return new Promise((resolve, reject) => {
          pendingRequests.push({
            reject,
            resolve: (token: string) => {
              originalRequest.headers.Authorization = `Bearer ${token}`;
              resolve(request(originalRequest));
            },
          });
        });
      }
    }

    // GET 请求失败重试
    if (shouldRetry(originalRequest, error.response?.status)) {
      const retryCount = (originalRequest as { _retryCount?: number })._retryCount ?? 0;
      (originalRequest as { _retryCount?: number })._retryCount = retryCount + 1;
      const wait = error.response?.status === 429 ? 1000 : RETRY_DELAY;
      await delay(wait);
      return request(originalRequest);
    }

    // 其他错误：统一错误处理
    if (!originalRequest?.silent) {
      const errorMsg = handleApiError(error);
      message.error(errorMsg);
    }
    return Promise.reject(error);
  },
);

export default request;
