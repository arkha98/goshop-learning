import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { checkoutCart, removeCartItem, updateCartItem } from '../store/cartSlice';
import { fetchProducts } from '../store/catalogSlice';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { formatMoney } from '../utils/format';

export function CartPage() {
  const navigate = useNavigate();
  const dispatch = useAppDispatch();
  const { items, totalItems, subtotalCents, loading, checkingOut, error } = useAppSelector(
    (s) => s.cart,
  );
  const { query, activeCategory } = useAppSelector((s) => s.catalog);

  const [customerName, setCustomerName] = useState('');
  const [email, setEmail] = useState('');

  const handleCheckout = async (e: FormEvent) => {
    e.preventDefault();
    const res = await dispatch(checkoutCart({ customerName, email }));
    if (checkoutCart.fulfilled.match(res)) {
      // Refresh catalog stock after checkout succeeds.
      void dispatch(fetchProducts({ query, category: activeCategory }));
      navigate('/orders');
    }
  };

  if (loading && items.length === 0) {
    return <div className="empty-state">Loading your cart...</div>;
  }

  return (
    <div>
      <h1>Shopping Cart</h1>

      {error && <div className="alert alert-error">{error}</div>}

      {items.length > 0 ? (
        <div className="cart-layout">
          <div className="card table-card">
            <table className="table">
              <thead>
                <tr>
                  <th>Product</th>
                  <th>Price</th>
                  <th>Quantity</th>
                  <th>Line Total</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {items.map((line) => (
                  <tr key={line.product.id}>
                    <td>
                      <Link to={`/products/${line.product.id}`}>
                        {line.product.image_emoji} {line.product.name}
                      </Link>
                    </td>
                    <td>{formatMoney(line.product.price_cents)}</td>
                    <td>
                      <div className="stepper">
                        <button
                          type="button"
                          className="btn btn-secondary btn-sm"
                          onClick={() => {
                            if (line.quantity <= 1) {
                              void dispatch(removeCartItem(line.product.id));
                            } else {
                              void dispatch(
                                updateCartItem({
                                  productId: line.product.id,
                                  quantity: line.quantity - 1,
                                }),
                              );
                            }
                          }}
                          aria-label={`Decrease ${line.product.name} quantity`}
                        >
                          −
                        </button>
                        <span className="stepper-val">{line.quantity}</span>
                        <button
                          type="button"
                          className="btn btn-secondary btn-sm"
                          disabled={line.quantity >= line.product.stock}
                          onClick={() =>
                            void dispatch(
                              updateCartItem({
                                productId: line.product.id,
                                quantity: line.quantity + 1,
                              }),
                            )
                          }
                          aria-label={`Increase ${line.product.name} quantity`}
                        >
                          +
                        </button>
                      </div>
                    </td>
                    <td>
                      <strong>{formatMoney(line.line_total_cents)}</strong>
                    </td>
                    <td>
                      <button
                        type="button"
                        className="btn btn-danger btn-sm"
                        onClick={() => void dispatch(removeCartItem(line.product.id))}
                      >
                        Remove
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <aside className="card checkout-card">
            <h2>Checkout</h2>
            <div className="summary-row">
              <span>Items</span>
              <span>{totalItems}</span>
            </div>
            <div className="summary-row total-row">
              <span>Total</span>
              <span>{formatMoney(subtotalCents)}</span>
            </div>

            <form onSubmit={(e) => void handleCheckout(e)} className="checkout-form">
              <label>
                Full Name
                <input
                  type="text"
                  required
                  value={customerName}
                  onChange={(e) => setCustomerName(e.target.value)}
                  placeholder="Gopher Dev"
                />
              </label>
              <label>
                Email
                <input
                  type="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="gopher@example.com"
                />
              </label>
              <button
                type="submit"
                className="btn btn-primary btn-full"
                disabled={checkingOut}
              >
                {checkingOut ? 'Placing Order...' : 'Place Order'}
              </button>
            </form>
          </aside>
        </div>
      ) : (
        <div className="empty-state">
          <p>
            Your cart is empty. <Link to="/">Browse products</Link> to get started!
          </p>
        </div>
      )}
    </div>
  );
}
