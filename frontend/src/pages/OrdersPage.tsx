import { useEffect } from 'react';
import { Link } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { clearLastPlacedOrder, fetchOrders } from '../store/ordersSlice';
import { formatMoney, formatTime } from '../utils/format';

export function OrdersPage() {
  const dispatch = useAppDispatch();
  const { items, liveFeed, sseConnected, lastPlacedOrderId, loading, error } = useAppSelector(
    (s) => s.orders,
  );

  useEffect(() => {
    void dispatch(fetchOrders());
    return () => {
      dispatch(clearLastPlacedOrder());
    };
  }, [dispatch]);

  return (
    <div>
      <div className="orders-header">
        <div>
          <h1>Orders &amp; Live Fulfillment</h1>
          <p>
            Orders transition asynchronously from{' '}
            <strong>Pending → Processing → Confirmed</strong> via Go worker goroutines and push
            real-time updates into Redux over SSE (<code>/events</code>).
          </p>
        </div>
        <span className={`sse-pill ${sseConnected ? 'connected' : ''}`}>
          {sseConnected ? 'Live SSE Connected' : 'SSE Reconnecting...'}
        </span>
      </div>

      {lastPlacedOrderId && (
        <div className="alert alert-success">
          Order <strong>{lastPlacedOrderId}</strong> placed! Watch its status update in real time
          below.
        </div>
      )}

      {error && <div className="alert alert-error">{error}</div>}

      {liveFeed.length > 0 && (
        <div className="live-feed">
          {liveFeed.map((evt, idx) => (
            <div key={`${evt.order_id}-${evt.timestamp}-${idx}`} className="feed-item">
              <strong>{evt.order_id}</strong> → {evt.status}: {evt.message}
            </div>
          ))}
        </div>
      )}

      {loading && items.length === 0 ? (
        <div className="empty-state">Loading orders...</div>
      ) : items.length > 0 ? (
        <div className="orders-list">
          {items.map((order) => (
            <article key={order.id} className="card order-card">
              <div className="order-top">
                <div>
                  <strong>{order.id}</strong>{' '}
                  <span className="muted">
                    · {order.customer_name} ({order.email})
                  </span>
                </div>
                <span className={`status-badge status-${order.status.toLowerCase()}`}>
                  {order.status}
                </span>
              </div>
              <ul className="order-items">
                {order.items.map((item, idx) => (
                  <li key={`${item.product_id}-${idx}`}>
                    {item.quantity} × {item.name} ({formatMoney(item.unit_price_cents)})
                  </li>
                ))}
              </ul>
              <div className="order-bottom">
                <span className="muted">Created {formatTime(order.created_at)}</span>
                <strong>Total: {formatMoney(order.total_cents)}</strong>
              </div>
            </article>
          ))}
        </div>
      ) : (
        <div className="empty-state">
          <p>
            No orders yet. <Link to="/">Add an item to your cart</Link> and check out!
          </p>
        </div>
      )}
    </div>
  );
}
