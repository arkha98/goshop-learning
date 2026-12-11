export interface Product {
  id: string;
  name: string;
  category: string;
  description: string;
  price_cents: number;
  stock: number;
  image_emoji: string;
  created_at: string;
  updated_at: string;
}

export interface ProductsResponse {
  products: Product[];
  categories: string[];
}

export interface CartLineView {
  product: Product;
  quantity: number;
  line_total_cents: number;
}

export interface CartView {
  items: CartLineView[];
  total_items: number;
  subtotal_cents: number;
}

export type OrderStatus = 'Pending' | 'Processing' | 'Confirmed' | 'Cancelled' | 'Unknown';

export interface OrderItem {
  product_id: string;
  name: string;
  unit_price_cents: number;
  quantity: number;
}

export interface Order {
  id: string;
  customer_name: string;
  email: string;
  items: OrderItem[];
  total_cents: number;
  status: OrderStatus;
  created_at: string;
  updated_at: string;
}

export interface OrdersResponse {
  orders: Order[];
}

export interface OrderEvent {
  order_id: string;
  status: OrderStatus;
  message: string;
  timestamp: string;
}

export interface ToastMessage {
  id: string;
  kind: 'success' | 'error' | 'info';
  text: string;
}
