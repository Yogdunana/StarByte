import { createSlice, createAsyncThunk, PayloadAction } from '@reduxjs/toolkit';
import { login as loginApi } from '@/api/auth';
import type { LoginRequest, LoginResponse } from '@/types/api';
import { apiErrorCode, handleApiError } from '@/api/error';
import { setToken as saveToken, removeToken } from '@/utils/storage';
import type { RootState } from '@/store';

interface AuthState {
  token: string;
  isAuthenticated: boolean;
  loading: boolean;
  error: string | null;
}

const initialState: AuthState = {
  token: '',
  isAuthenticated: false,
  loading: false,
  error: null,
};

// 登录
export const login = createAsyncThunk(
  'auth/login',
  async (params: LoginRequest, { rejectWithValue }) => {
    try {
      const response = await loginApi(params);
      return response;
    } catch (error: unknown) {
      return rejectWithValue({
        message: handleApiError(error),
        code: apiErrorCode(error),
      });
    }
  },
);

const authSlice = createSlice({
  name: 'auth',
  initialState,
  reducers: {
    logout(state) {
      state.token = '';
      state.isAuthenticated = false;
      removeToken();
    },
    setToken(state, action: PayloadAction<{ accessToken: string }>) {
      state.token = action.payload.accessToken;
      state.isAuthenticated = true;
      saveToken(action.payload.accessToken);
    },
    clearError(state) {
      state.error = null;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(login.pending, (state) => {
        state.loading = true;
        state.error = null;
      })
      .addCase(login.fulfilled, (state, action: PayloadAction<LoginResponse>) => {
        state.loading = false;
        state.token = action.payload.access_token;
        state.isAuthenticated = true;
        saveToken(action.payload.access_token);
      })
      .addCase(login.rejected, (state, action) => {
        state.loading = false;
        const payload = action.payload;
        if (payload && typeof payload === 'object' && 'message' in payload) {
          state.error = String((payload as { message?: string }).message || '');
        } else {
          state.error = (payload as string) || null;
        }
      });
  },
});

export const { logout, setToken, clearError } = authSlice.actions;

export const selectIsAuthenticated = (state: RootState) => state.auth.isAuthenticated;
export const selectAuthLoading = (state: RootState) => state.auth.loading;
export const selectAuthError = (state: RootState) => state.auth.error;
export const selectToken = (state: RootState) => state.auth.token;

export default authSlice.reducer;
