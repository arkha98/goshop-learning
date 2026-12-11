import { createAsyncThunk, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import { shopApi } from '../api/client';
import type { Product } from '../types/shop';

interface CatalogState {
  items: Product[];
  categories: string[];
  selectedProduct: Product | null;
  query: string;
  activeCategory: string;
  loading: boolean;
  detailLoading: boolean;
  error: string | null;
}

const initialState: CatalogState = {
  items: [],
  categories: [],
  selectedProduct: null,
  query: '',
  activeCategory: 'all',
  loading: false,
  detailLoading: false,
  error: null,
};

export const fetchProducts = createAsyncThunk(
  'catalog/fetchProducts',
  async (params: { query?: string; category?: string } | undefined) => {
    return await shopApi.getProducts(params?.query ?? '', params?.category ?? 'all');
  },
);

export const fetchProductById = createAsyncThunk(
  'catalog/fetchProductById',
  async (id: string) => {
    return await shopApi.getProduct(id);
  },
);

const catalogSlice = createSlice({
  name: 'catalog',
  initialState,
  reducers: {
    setQuery(state, action: PayloadAction<string>) {
      state.query = action.payload;
    },
    setActiveCategory(state, action: PayloadAction<string>) {
      state.activeCategory = action.payload;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchProducts.pending, (state) => {
        state.loading = true;
        state.error = null;
      })
      .addCase(fetchProducts.fulfilled, (state, action) => {
        state.loading = false;
        state.items = action.payload.products;
        state.categories = action.payload.categories;
      })
      .addCase(fetchProducts.rejected, (state, action) => {
        state.loading = false;
        state.error = action.error.message ?? 'Failed to load catalog';
      })
      .addCase(fetchProductById.pending, (state) => {
        state.detailLoading = true;
        state.error = null;
      })
      .addCase(fetchProductById.fulfilled, (state, action) => {
        state.detailLoading = false;
        state.selectedProduct = action.payload;
      })
      .addCase(fetchProductById.rejected, (state, action) => {
        state.detailLoading = false;
        state.error = action.error.message ?? 'Product not found';
      });
  },
});

export const { setQuery, setActiveCategory } = catalogSlice.actions;
export default catalogSlice.reducer;
