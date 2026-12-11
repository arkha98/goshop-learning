import { configureStore } from '@reduxjs/toolkit';
import catalogReducer from './catalogSlice';
import cartReducer from './cartSlice';
import ordersReducer from './ordersSlice';
import uiReducer from './uiSlice';

export const store = configureStore({
  reducer: {
    catalog: catalogReducer,
    cart: cartReducer,
    orders: ordersReducer,
    ui: uiReducer,
  },
});

export type RootState = ReturnType<typeof store.getState>;
export type AppDispatch = typeof store.dispatch;
