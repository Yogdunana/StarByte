import { beforeEach, describe, expect, it } from 'vitest';
import * as storage from './storage';

describe('storage 令牌存储', () => {
  beforeEach(() => {
    localStorage.clear();
    storage.removeToken();
  });

  it('access token 只保存在内存，不写入 localStorage', () => {
    storage.setToken('access-token-1');

    expect(storage.getToken()).toBe('access-token-1');
    expect(localStorage.getItem('starbyte_access_token')).toBeNull();
    expect(localStorage.length).toBe(0);
  });

  it('不暴露 refresh token 的本地读写入口', () => {
    expect('getRefreshToken' in storage).toBe(false);
    expect('setRefreshToken' in storage).toBe(false);
  });

  it('removeToken 清理历史遗留令牌与用户信息', () => {
    localStorage.setItem('starbyte_access_token', 'legacy-access');
    localStorage.setItem('starbyte_refresh_token', 'legacy-refresh');
    localStorage.setItem('starbyte_user_info', '{}');

    storage.removeToken();

    expect(storage.getToken()).toBe('');
    expect(localStorage.getItem('starbyte_access_token')).toBeNull();
    expect(localStorage.getItem('starbyte_refresh_token')).toBeNull();
    expect(localStorage.getItem('starbyte_user_info')).toBeNull();
  });
});
