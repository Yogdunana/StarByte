import { configureStore } from '@reduxjs/toolkit';
import authReducer from './slices/authSlice';
import userReducer from './slices/userSlice';
import appReducer from './slices/appSlice';
import notificationReducer from './slices/notificationSlice';
import workflowReducer from './slices/workflowSlice';
import menuDataReducer from './slices/menuDataSlice';

export const store = configureStore({
  reducer: {
    auth: authReducer,
    user: userReducer,
    app: appReducer,
    notification: notificationReducer,
    workflow: workflowReducer,
    menuData: menuDataReducer,
  },
  devTools: process.env.NODE_ENV !== 'production',
});

export type RootState = ReturnType<typeof store.getState>;
export type AppDispatch = typeof store.dispatch;
