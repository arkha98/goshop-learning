import { Link, NavLink } from 'react-router-dom';
import { useAppSelector } from '../store/hooks';

export function Header() {
  const totalItems = useAppSelector((s) => s.cart.totalItems);
  const sseConnected = useAppSelector((s) => s.orders.sseConnected);

  return (
    <header className="site-header">
      <div className="container header-inner">
        <Link to="/" className="brand">
          <span className="brand-badge">Go</span>
          <span>GoShop</span>
        </Link>
        <nav className="nav-links">
          <NavLink to="/" end className={({ isActive }) => (isActive ? 'active' : '')}>
            Catalog
          </NavLink>
          <NavLink to="/orders" className={({ isActive }) => (isActive ? 'active' : '')}>
            Orders
            <span
              className={`sse-dot ${sseConnected ? 'online' : ''}`}
              title={sseConnected ? 'Live SSE connected' : 'Connecting to SSE'}
            />
          </NavLink>
          <NavLink to="/cart" className="cart-pill">
            Cart ({totalItems})
          </NavLink>
          <a href="/api/products" target="_blank" rel="noreferrer" className="api-link">
            JSON API
          </a>
        </nav>
      </div>
    </header>
  );
}
