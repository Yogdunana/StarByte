import axios, { AxiosError, AxiosHeaders, InternalAxiosRequestConfig } from 'axios';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from './request';
import { removeToken } from '@/utils/storage';

vi.mock('antd', () => ({ message: { error: vi.fn() } }));

// token 需随 setToken/removeToken 变化：请求拦截器每次都会用 getToken() 覆盖 Authorization，
// 若始终返回旧 token，重放会再次 401 并无限刷新。
const tokenState = vi.hoisted(() => ({ value: 'expired-token' }));

vi.mock('@/utils/storage', () => ({
  getToken: vi.fn(() => tokenState.value),
  setToken: vi.fn((token: string) => {
    tokenState.value = token;
  }),
  removeToken: vi.fn(() => {
    tokenState.value = '';
  }),
}));

// 自定义 adapter 不会像内置 adapter 那样按 status 自动 reject，需自己抛 AxiosError
function unauthorized(config: InternalAxiosRequestConfig): Promise<never> {
  return Promise.reject(
    new AxiosError('Request failed with status code 401', 'ERR_BAD_REQUEST', config, undefined, {
      data: {},
      status: 401,
      statusText: 'Unauthorized',
      headers: new AxiosHeaders(),
      config,
    }),
  );
}

// 让拦截器里的 window.location.href 赋值不触发 jsdom 导航告警
beforeEach(() => {
  vi.restoreAllMocks();
  Object.defineProperty(window, 'location', {
    writable: true,
    value: { pathname: '/dashboard', search: '', href: '' },
  });
});

describe('request 401 刷新队列', () => {
  it('刷新失败时排队请求全部失败退出，不会永久挂起', async () => {
    tokenState.value = 'expired-token';
    request.defaults.adapter = async (config) => unauthorized(config);
    let rejectRefresh: (reason: Error) => void = () => {};
    const refresh = new Promise((_resolve, reject) => {
      rejectRefresh = reject;
    });
    vi.spyOn(axios, 'post').mockReturnValue(refresh as never);

    const first = request.get('/protected/a').catch((error: Error) => error);
    // 等第一个请求进入「刷新中」，后续请求才会走队列
    await new Promise((resolve) => setTimeout(resolve, 20));
    const second = request.get('/protected/b').catch((error: Error) => error);
    await new Promise((resolve) => setTimeout(resolve, 20));

    rejectRefresh(new Error('refresh 500'));

    const [firstError, secondError] = await Promise.all([first, second]);
    expect(firstError).toBeInstanceOf(Error);
    expect(secondError).toBeInstanceOf(Error);
    expect((secondError as Error).message).toContain('登录已过期');
    expect(removeToken).toHaveBeenCalled();
  });

  it('刷新成功后排队请求带新 token 重放', async () => {
    tokenState.value = 'expired-token';
    let attempts = 0;
    request.defaults.adapter = async (config) => {
      attempts += 1;
      if (attempts > 8) {
        throw new Error('重放次数异常，疑似刷新死循环');
      }
      const authorization = (config.headers as AxiosHeaders).get('Authorization');
      if (authorization !== 'Bearer new-token') {
        return unauthorized(config);
      }
      return {
        data: { code: 0, data: { ok: true } },
        status: 200,
        statusText: 'OK',
        headers: new AxiosHeaders(),
        config,
      };
    };
    let resolveRefresh: (value: unknown) => void = () => {};
    const refresh = new Promise((resolve) => {
      resolveRefresh = resolve;
    });
    vi.spyOn(axios, 'post').mockReturnValue(refresh as never);

    const first = request.get('/protected/a');
    await new Promise((resolve) => setTimeout(resolve, 20));
    const second = request.get('/protected/b');
    await new Promise((resolve) => setTimeout(resolve, 20));

    resolveRefresh({ data: { data: { access_token: 'new-token' } } });

    await expect(first).resolves.toEqual({ ok: true });
    await expect(second).resolves.toEqual({ ok: true });
    // refresh 必须依赖 HttpOnly Cookie，而不是 body 中的 refresh_token
    expect(axios.post).toHaveBeenCalledWith(
      '/api/v1/auth/refresh',
      {},
      { withCredentials: true },
    );
  });
});
