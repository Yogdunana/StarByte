import axios from 'axios';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { refreshAccessToken } from './request';
import { getToken, removeToken } from '@/utils/storage';

vi.mock('antd', () => ({ message: { error: vi.fn() } }));

describe('启动静默刷新', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
    removeToken();
  });

  it('并发调用只发一次刷新请求，且令牌不落 localStorage', async () => {
    const post = vi
      .spyOn(axios, 'post')
      .mockResolvedValue({ data: { data: { access_token: 'new-token' } } } as never);

    const [first, second] = await Promise.all([refreshAccessToken(), refreshAccessToken()]);

    expect(first).toBe('new-token');
    expect(second).toBe('new-token');
    expect(post).toHaveBeenCalledTimes(1);
    expect(post).toHaveBeenCalledWith('/api/v1/auth/refresh', {}, { withCredentials: true });
    expect(getToken()).toBe('new-token');
    expect(localStorage.getItem('starbyte_access_token')).toBeNull();
  });
});
