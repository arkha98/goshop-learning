import { createSlice, type PayloadAction } from '@reduxjs/toolkit';
import type { ToastMessage } from '../types/shop';
import { addCartItem, checkoutCart, removeCartItem, updateCartItem } from './cartSlice';

interface UiState {
  toasts: ToastMessage[];
}

const initialState: UiState = {
  toasts: [],
};

function makeToast(kind: ToastMessage['kind'], text: string): ToastMessage {
  return {
    id: `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    kind,
    text,
  };
}

const uiSlice = createSlice({
  name: 'ui',
  initialState,
  reducers: {
    pushToast(state, action: PayloadAction<{ kind: ToastMessage['kind']; text: string }>) {
      state.toasts.push(makeToast(action.payload.kind, action.payload.text));
      if (state.toasts.length > 4) {
        state.toasts.shift();
      }
    },
    dismissToast(state, action: PayloadAction<string>) {
      state.toasts = state.toasts.filter((t) => t.id !== action.payload);
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(addCartItem.fulfilled, (state, action) => {
        const label = action.meta.arg.productName ?? 'Item';
        state.toasts.push(makeToast('success', `Added ${label} to cart`));
      })
      .addCase(addCartItem.rejected, (state, action) => {
        state.toasts.push(makeToast('error', action.error.message ?? 'Could not add item'));
      })
      .addCase(updateCartItem.rejected, (state, action) => {
        state.toasts.push(makeToast('error', action.error.message ?? 'Could not update cart'));
      })
      .addCase(removeCartItem.fulfilled, (state) => {
        state.toasts.push(makeToast('info', 'Removed item from cart'));
      })
      .addCase(checkoutCart.fulfilled, (state, action) => {
        state.toasts.push(
          makeToast('success', `Order ${action.payload.id} placed! Live updates enabled.`),
        );
      })
      .addCase(checkoutCart.rejected, (state, action) => {
        state.toasts.push(makeToast('error', action.error.message ?? 'Checkout failed'));
      });
  },
});

export const { pushToast, dismissToast } = uiSlice.actions;
export default uiSlice.reducer;
