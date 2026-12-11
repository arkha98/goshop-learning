import { createAsyncThunk, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import { shopApi } from '../api/client';
import type { Order, OrderEvent } from '../types/shop';
import { checkoutCart } from './cartSlice';

interface OrdersState {
  items: Order[];
  liveFeed: OrderEvent[];
  sseConnected: boolean;
  lastPlacedOrderId: string | null;
  loading: boolean;
  error: string | null;
}

const initialState: OrdersState = {
  items: [],
  liveFeed: [],
  sseConnected: false,
  lastPlacedOrderId: null,
  loading: false,
  error: null,
};

export const fetchOrders = createAsyncThunk('orders/fetchOrders', async () => {
  const res = await shopApi.getOrders();
  return res.orders;
});

const ordersSlice = createSlice({
  name: 'orders',
  initialState,
  reducers: {
    setSSEConnected(state, action: PayloadAction<boolean>) {
      state.sseConnected = action.payload;
    },
    applyOrderEvent(state, action: PayloadAction<OrderEvent>) {
      const evt = action.payload;
      state.liveFeed = [evt, ...state.liveFeed].slice(0, 12);

      const target = state.items.find((o) => o.id === evt.order_id);
      if (target) {
        target.status = evt.status;
        target.updated_at = evt.timestamp;
      }
    },
    clearLastPlacedOrder(state) {
      state.lastPlacedOrderId = null;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchOrders.pending, (state) => {
        state.loading = true;
        state.error = null;
      })
      .addCase(fetchOrders.fulfilled, (state, action) => {
        state.loading = false;
        state.items = action.payload;
      })
      .addCase(fetchOrders.rejected, (state, action) => {
        state.loading = false;
        state.error = action.error.message ?? 'Failed to load orders';
      })
      .addCase(checkoutCart.fulfilled, (state, action) => {
        state.lastPlacedOrderId = action.payload.id;
        // Prepend immediately so the Orders page shows it even before refetch completes.
        if (!state.items.some((o) => o.id === action.payload.id)) {
          state.items.unshift(action.payload);
        }
      });
  },
});

export const { setSSEConnected, applyOrderEvent, clearLastPlacedOrder } = ordersSlice.actions;
export default ordersSlice.reducer;
