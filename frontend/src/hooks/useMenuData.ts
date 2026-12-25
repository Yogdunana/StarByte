import { useCallback, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';

import {
  loadMenuData,
  resetMenuData,
  selectMenuData,
  type MenuDataStatus,
} from '@/store/slices/menuDataSlice';
import type { ActiveWorkspaceTemplate } from '@/api/workspace';
import type { AppDispatch, RootState } from '@/store';

export interface UseMenuDataResult {
  /** 当前缓存所属用户 ID。 */
  ownerKey: string | null;
  status: MenuDataStatus;
  /** 激活模板；status==='ready' 且后端无模板时为 null。 */
  template: ActiveWorkspaceTemplate | null;
  fetchedAt: number | null;
  error: string | null;
  isLoading: boolean;
  /** 强制刷新（激活/编辑模板后使用）。 */
  refresh: () => void;
}

/**
 * 菜单数据层入口（**只取数与管缓存，不做菜单渲染**）。
 *
 * 行为：
 * - 无登录用户 → 清空缓存；
 * - owner 变化 → 立即发起加载（pending 中清空旧用户数据）；
 * - 同一用户 idle → 加载；loading/ready/error → 不重复触发；
 * - 失败仅记录 error，由菜单层决定是否回退静态菜单。
 */
export function useMenuData(): UseMenuDataResult {
  const dispatch = useDispatch<AppDispatch>();
  const owner = useSelector((state: RootState) => state.user.currentUser?.id ?? null);
  const { ownerKey, status, template, fetchedAt, error } = useSelector(selectMenuData);

  useEffect(() => {
    if (!owner) {
      // 登出或未登录：清掉上一个用户的缓存
      if (ownerKey) dispatch(resetMenuData());
      return;
    }
    if (ownerKey !== owner) {
      dispatch(loadMenuData({ ownerKey: owner }));
      return;
    }
    if (status === 'idle') {
      dispatch(loadMenuData({ ownerKey: owner }));
    }
    // status 为 loading/ready/error 时不再触发，避免重复请求与失败重试风暴
  }, [dispatch, owner, ownerKey, status]);

  const refresh = useCallback(() => {
    if (!owner) return;
    dispatch(loadMenuData({ ownerKey: owner, force: true }));
  }, [dispatch, owner]);

  return {
    ownerKey,
    status,
    template: status === 'ready' ? template : null,
    fetchedAt,
    error,
    isLoading: status === 'loading',
    refresh,
  };
}

export default useMenuData;
