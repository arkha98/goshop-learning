import { useEffect } from 'react';
import { BrowserRouter, Route, Routes } from 'react-router-dom';
import { Header } from './components/Header';
import { ToastContainer } from './components/ToastContainer';
import { CartPage } from './pages/CartPage';
import { CatalogPage } from './pages/CatalogPage';
import { OrdersPage } from './pages/OrdersPage';
import { ProductDetailPage } from './pages/ProductDetailPage';
import { fetchCart } from './store/cartSlice';
import { useAppDispatch } from './store/hooks';
import { applyOrderEvent, setSSEConnected } from './store/ordersSlice';
import type { OrderEvent } from './types/shop';

export function App() {
  const dispatch = useAppDispatch();

  useEffect(() => {
    void dispatch(fetchCart());
  }, [dispatch]);

  useEffect(() => {
    const source = new EventSource('/events');

    source.onopen = () => {
      dispatch(setSSEConnected(true));
    };

    source.onerror = () => {
      dispatch(setSSEConnected(false));
    };

    source.addEventListener('order', (e) => {
      try {
        const evt = JSON.parse((e as MessageEvent<string>).data) as OrderEvent;
        dispatch(applyOrderEvent(evt));
      } catch {
        // Ignore malformed SSE payload
      }
    });

    return () => {
      source.close();
      dispatch(setSSEConnected(false));
    };
  }, [dispatch]);

  return (
    <BrowserRouter>
      <Header />
      <ToastContainer />
      <main className="container main-content">
        <Routes>
          <Route path="/" element={<CatalogPage />} />
          <Route path="/products/:id" element={<ProductDetailPage />} />
          <Route path="/cart" element={<CartPage />} />
          <Route path="/orders" element={<OrdersPage />} />
        </Routes>
      </main>
      <footer className="site-footer">
        <div className="container">
          Go + MySQL Backend · React + TypeScript + Redux Toolkit Frontend · Real-Time SSE
        </div>
      </footer>
    </BrowserRouter>
  );
}

export default App;
