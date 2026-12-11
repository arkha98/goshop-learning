import type {
  CartView,
  Order,
  OrdersResponse,
  Product,
  ProductsResponse,
} from '../types/shop';

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: 'same-origin',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  });

  if (!res.ok) {
    let message = `Request failed (${res.status})`;
    try {
      const data = (await res.json()) as { error?: string };
      if (data.error) {
        message = data.error;
      }
    } catch {
      // Ignore non-JSON error bodies
    }
    throw new Error(message);
  }

  return (await res.json()) as T;
}

export const shopApi = {
  getProducts(query = '', category = ''): Promise<ProductsResponse> {
    const params = new URLSearchParams();
    if (query.trim()) params.set('q', query.trim());
    if (category && category !== 'all') params.set('category', category);
    const qs = params.toString();
    return request<ProductsResponse>(`/api/products${qs ? `?${qs}` : ''}`);
  },

  getProduct(id: string): Promise<Product> {
    return request<Product>(`/api/products/${encodeURIComponent(id)}`);
  },

  getCart(): Promise<CartView> {
    return request<CartView>('/api/cart');
  },

  addToCart(productId: string, quantity = 1): Promise<CartView> {
    return request<CartView>('/api/cart/items', {
      method: 'POST',
      body: JSON.stringify({ product_id: productId, quantity }),
    });
  },

  updateCartItem(productId: string, quantity: number): Promise<CartView> {
    return request<CartView>(`/api/cart/items/${encodeURIComponent(productId)}`, {
      method: 'PATCH',
      body: JSON.stringify({ quantity }),
    });
  },

  removeCartItem(productId: string): Promise<CartView> {
    return request<CartView>(`/api/cart/items/${encodeURIComponent(productId)}`, {
      method: 'DELETE',
    });
  },

  checkout(customerName: string, email: string): Promise<Order> {
    return request<Order>('/api/checkout', {
      method: 'POST',
      body: JSON.stringify({ customer_name: customerName, email }),
    });
  },

  getOrders(): Promise<OrdersResponse> {
    return request<OrdersResponse>('/api/orders');
  },
};
