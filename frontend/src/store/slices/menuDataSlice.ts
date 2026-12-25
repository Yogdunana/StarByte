import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';

import { tx } from '@/i18n/text';
import { getActiveWorkspaceTemplate, type ActiveWorkspaceTemplate } from '@/api/workspace';
import { getMyMenuPreferences, type MenuPreference } from '@/api/menuPrefs';
import { logout } from '@/store/slices/authSlice';
import { clearUser } from '@/store/slices/userSlice';
import type { RootState } from '@/store';

export type MenuDataStatus = 'idle' | 'loading' | 'ready' | 'error';

export interface MenuDataState {
  /** 当前缓存所属用户 ID；null 表示尚未加载或已登出。 */
  ownerKey: string | null;
  status: MenuDataStatus;
  /** 当前有效请求的 requestId（RTK 生成）；旧请求据此被丢弃。 */
  requestId: string | null;
  /** 激活模板；ready 且后端返回 null 时表示「确实没有激活模板」。 */
  template: ActiveWorkspaceTemplate | null;
  /** 最近一次成功获取的时间戳（毫秒）。 */
  fetchedAt: number | null;
  /** 请求失败信息；与「无模板」严格区分。 */
  error: string | null;
  /**
   * 个人菜单偏好（menu-prefs 插件）。
   *
   * 与模板并行拉取，失败时保持空数组而不是让整个菜单进入错误态。
   */
  preferences: MenuPreference[];
  /** 个人偏好版本号（乐观锁用）；无偏好时为 0。 */
  preferencesVersion: number;
  /** 偏好接口是否失败（菜单本身仍然可用）。 */
  preferencesError: boolean;
}

export const initialMenuDataState: MenuDataState = {
  ownerKey: null,
  status: 'idle',
  requestId: null,
  template: null,
  fetchedAt: null,
  error: null,
  preferences: [],
  preferencesVersion: 0,
  preferencesError: false,
};

export interface LoadMenuDataArg {
  ownerKey: string;
  /** 强制忽略缓存（激活模板后刷新用）。 */
  force?: boolean;
}

interface LoadMenuDataResult {
  ownerKey: string;
  template: ActiveWorkspaceTemplate | null;
  fetchedAt: number;
  /** null 表示偏好接口失败（保留上一次的个人偏好，不影响菜单本身）。 */
  preferences: MenuPreference[] | null;
  preferencesVersion: number;
}

function errorMessage(error: unknown): string {
  if (error instanceof Error && error.message) return error.message;
  if (typeof error === 'string' && error) return error;
  return tx('工作空间模板加载失败');
}

/**
 * 加载当前用户的激活模板与个人菜单偏好。
 *
 * 两者并行请求，但**互不牵连**：模板失败 → 整个菜单回退静态菜单（status=error）；
 * 偏好失败 → 仅记录 preferencesError，菜单仍按模板正常渲染。
 *
 * 缓存/并发策略见 thunk condition：
 * - 同一用户正在加载 → 直接取消（并发保护）；
 * - 同一用户已有 ready 数据且未 force → 直接取消（缓存命中）；
 * - 用户变化 → 允许发起（旧请求结果会因 ownerKey 不匹配被 reducer 丢弃）。
 */
export const loadMenuData = createAsyncThunk<
  LoadMenuDataResult,
  LoadMenuDataArg,
  { state: RootState; rejectValue: { ownerKey: string; message: string } }
>(
  'menuData/load',
  async ({ ownerKey }, { rejectWithValue, signal }) => {
    const [templateResult, preferencesResult] = await Promise.allSettled([
      getActiveWorkspaceTemplate(signal),
      getMyMenuPreferences(signal),
    ]);

    if (templateResult.status === 'rejected') {
      return rejectWithValue({ ownerKey, message: errorMessage(templateResult.reason) });
    }

    const preferences =
      preferencesResult.status === 'fulfilled'
        ? (preferencesResult.value?.preferences ?? [])
        : null;

    return {
      ownerKey,
      template: templateResult.value,
      fetchedAt: Date.now(),
      preferences,
      preferencesVersion:
        preferencesResult.status === 'fulfilled' ? (preferencesResult.value?.version ?? 0) : 0,
    };
  },
  {
    condition: ({ ownerKey, force }, { getState }) => {
      const state = getState().menuData;
      if (state.ownerKey !== ownerKey) return true;
      // 强制刷新（保存个人偏好 / 激活模板后）必须放行：
      // 否则在途请求返回的是旧数据，而新请求被丢弃，侧边栏会停留在旧菜单。
      // 并发安全由 requestId + ownerKey 双写守卫保证，旧请求回包不会覆盖新结果。
      if (state.status === 'loading') return force === true;
      if (state.status === 'ready' && !force) return false;
      return true;
    },
  },
);

const menuDataSlice = createSlice({
  name: 'menuData',
  initialState: initialMenuDataState,
  reducers: {
    /** 清空缓存（登出 / 账号切换时调用）。 */
    resetMenuData() {
      return initialMenuDataState;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(loadMenuData.pending, (state, action) => {
        const { ownerKey } = action.meta.arg;
        if (state.ownerKey !== ownerKey) {
          // 换人立即清空旧数据，避免新用户看到上一账号的模板与个人偏好
          state.template = null;
          state.fetchedAt = null;
          state.preferences = [];
          state.preferencesVersion = 0;
          state.preferencesError = false;
        }
        state.ownerKey = ownerKey;
        state.requestId = action.meta.requestId;
        state.status = 'loading';
        state.error = null;
      })
      .addCase(loadMenuData.fulfilled, (state, action) => {
        // 仅当前有效请求可以写入：ownerKey + requestId 双重校验，
        // 避免 A→B→A 时旧的 A1 覆盖新的 A2（两者 ownerKey 相同）。
        if (state.requestId !== action.meta.requestId) return;
        if (state.ownerKey !== action.payload.ownerKey) return;
        state.status = 'ready';
        state.template = action.payload.template;
        state.fetchedAt = action.payload.fetchedAt;
        state.error = null;
        if (action.payload.preferences === null) {
          // 偏好接口失败：保留上一次的偏好，菜单渲染不受影响
          state.preferencesError = true;
        } else {
          state.preferences = action.payload.preferences;
          state.preferencesVersion = action.payload.preferencesVersion;
          state.preferencesError = false;
        }
      })
      .addCase(loadMenuData.rejected, (state, action) => {
        // 旧请求（含旧 owner 与同 owner 的更早请求）失败一律丢弃，不得改写 loading/ready
        if (state.requestId !== action.meta.requestId) return;
        state.status = 'error';
        // 已有同用户的成功缓存时保留模板与个人偏好：瞬时失败若清空缓存，
        // 侧边栏会回退到静态菜单，表现为「已隐藏的菜单又出现了」。
        // 无缓存时保持 null，仍由 status/error 表达失败。
        if (state.template === null) {
          state.fetchedAt = null;
        }
        state.error = action.payload?.message ?? errorMessage(action.error);
      })
      // 登出 / 清除用户信息时立刻清空模板缓存
      .addCase(logout, () => initialMenuDataState)
      .addCase(clearUser, () => initialMenuDataState);
  },
});

export const { resetMenuData } = menuDataSlice.actions;

export const selectMenuData = (state: RootState) => state.menuData;
export const selectMenuDataStatus = (state: RootState) => state.menuData.status;
export const selectMenuDataError = (state: RootState) => state.menuData.error;
export const selectMenuDataFetchedAt = (state: RootState) => state.menuData.fetchedAt;

/**
 * 取当前激活模板：仅当缓存属于该用户且状态为 ready 时返回，
 * 否则返回 null（调用方据此回退静态菜单）。
 */
export const selectTemplateForOwner =
  (ownerKey: string | null) =>
  (state: RootState): ActiveWorkspaceTemplate | null => {
    const { ownerKey: cachedOwner, status, template } = state.menuData;
    if (!ownerKey || cachedOwner !== ownerKey) return null;
    // error 状态下若有成功缓存则继续使用，避免瞬时失败让菜单跳回静态列表
    if (status !== 'ready' && status !== 'error') return null;
    return template;
  };

/**
 * 取当前用户的个人菜单偏好：与模板同源同生命周期，
 * 缓存不属于该用户或尚未 ready 时返回空偏好（等价于「全部沿用模板默认」）。
 *
 * 返回的数组恒为 state 中的引用，保证 useMemo/useSelector 不会因新引用反复重算。
 */
export const selectPreferencesForOwner =
  (ownerKey: string | null) =>
  (state: RootState): MenuPreference[] => {
    const { ownerKey: cachedOwner, status, preferences } = state.menuData;
    if (!ownerKey || cachedOwner !== ownerKey) return initialMenuDataState.preferences;
    // error 状态下沿用上次成功的偏好，避免瞬时失败让已隐藏的菜单重新出现
    if (status !== 'ready' && status !== 'error') return initialMenuDataState.preferences;
    return preferences;
  };

export const selectMenuPreferencesVersion = (state: RootState) => state.menuData.preferencesVersion;
export const selectMenuPreferencesError = (state: RootState) => state.menuData.preferencesError;

export default menuDataSlice.reducer;
