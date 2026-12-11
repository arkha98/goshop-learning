import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { shopApi } from '../api/client';
import type { CartLineView, CartView, Order } from '../types/shop';

interface CartState {
  items: CartLineView[];
  totalItems: number;
  subtotalCents: number;
  loading: boolean;
  mutatingProductId: string | null;
  checkingOut: boolean;
  error: string | null;
}

const initialState: CartState = {
  items: [],
  totalItems: 0,
  subtotalCents: 0,
  loading: false,
  mutatingProductId: null,
  checkingOut: false,
  error: null,
};

function applyCartView(state: CartState, view: CartView) {
  state.items = view.items ?? [];
  state.totalItems = view.total_items;
  state.subtotalCents = view.subtotal_cents;
}

export const fetchCart = createAsyncThunk('cart/fetchCart', async () => {
  return await shopApi.getCart();
});

export const addCartItem = createAsyncThunk(
  'cart/addItem',
  async (payload: { productId: string; quantity?: number; productName?: string }) => {
    return await shopApi.addToCart(payload.productId, payload.quantity ?? 1);
  },
);

export const updateCartItem = createAsyncThunk(
  'cart/updateItem',
  async (payload: { productId: string; quantity: number }) => {
    return await shopApi.updateCartItem(payload.productId, payload.quantity);
  },
);

export const removeCartItem = createAsyncThunk(
  'cart/removeItem',
  async (productId: string) => {
    return await shopApi.removeCartItem(productId);
  },
);

export const checkoutCart = createAsyncThunk<
  Order,
  { customerName: string; email: string }
>('cart/checkout', async ({ customerName, email }) => {
  return await shopApi.checkout(customerName, email);
});

const cartSlice = createSlice({
  name: 'cart',
  initialState,
  reducers: {
    clearCartError(state) {
      state.error = null;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchCart.pending, (state) => {
        state.loading = true;
      })
      .addCase(fetchCart.fulfilled, (state, action) => {
        state.loading = false;
        applyCartView(state, action.payload);
      })
      .addCase(fetchCart.rejected, (state, action) => {
        state.loading = false;
        state.error = action.error.message ?? 'Failed to load cart';
      })
      .addCase(addCartItem.pending, (state, action) => {
        state.mutatingProductId = action.meta.arg.productId;
        state.error = null;
      })
      .addCase(addCartItem.fulfilled, (state, action) => {
        state.mutatingProductId = null;
        applyCartView(state, action.payload);
      })
      .addCase(addCartItem.rejected, (state, action) => {
        state.mutatingProductId = null;
        state.error = action.error.message ?? 'Could not add item to cart';
      })
      .addCase(updateCartItem.pending, (state, action) => {
        state.mutatingProductId = action.meta.arg.productId;
        state.error = null;
        // Optimistic quantity + subtotal update for immediate UI responsiveness.
        const line = state.items.find((it) => it.product.id === action.meta.arg.productId);
        if (line && action.meta.arg.quantity > 0) {
          line.quantity = action.meta.arg.quantity;
          line.line_total_cents = line.product.price_cents * action.meta.arg.quantity;
          state.totalItems = state.items.reduce((sum, it) => sum + it.quantity, 0);
          state.subtotalCents = state.items.reduce((sum, it) => sum + it.line_total_cents, 0);
        }
      })
      .addCase(updateCartItem.fulfilled, (state, action) => {
        state.mutatingProductId = null;
        applyCartView(state, action.payload);
      })
      .addCase(updateCartItem.rejected, (state, action) => {
        state.mutatingProductId = null;
        state.error = action.error.message ?? 'Could not update cart';
      })
      .addCase(removeCartItem.pending, (state, action) => {
        state.mutatingProductId = action.meta.arg;
        state.items = state.items.filter((it) => it.product.id !== action.meta.arg);
        state.totalItems = state.items.reduce((sum, it) => sum + it.quantity, 0);
        state.subtotalCents = state.items.reduce((sum, it) => sum + it.line_total_cents, 0);
      })
      .addCase(removeCartItem.fulfilled, (state, action) => {
        state.mutatingProductId = null;
        applyCartView(state, action.payload);
      })
      .addCase(removeCartItem.rejected, (state, action) => {
        state.mutatingProductId = null;
        state.error = action.error.message ?? 'Could not remove item';
      })
      .addCase(checkoutCart.pending, (state) => {
        state.checkingOut = true;
        state.error = null;
      })
      .addCase(checkoutCart.fulfilled, (state) => {
        state.checkingOut = false;
        state.items = [];
        state.totalItems = 0;
        state.subtotalCents = 0;
      })
      .addCase(checkoutCart.rejected, (state, action) => {
        state.checkingOut = false;
        state.error = action.error.message ?? 'Checkout failed';
      });
  },
});

export const { clearCartError } = cartSlice.actions;
export default cartSlice.reducer;
