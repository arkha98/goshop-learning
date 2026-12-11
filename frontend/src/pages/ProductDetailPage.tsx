import { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { addCartItem } from '../store/cartSlice';
import { fetchProductById } from '../store/catalogSlice';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { formatMoney } from '../utils/format';

export function ProductDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const dispatch = useAppDispatch();
  const { selectedProduct: product, detailLoading, error } = useAppSelector((s) => s.catalog);
  const mutatingProductId = useAppSelector((s) => s.cart.mutatingProductId);
  const [quantity, setQuantity] = useState(1);

  useEffect(() => {
    if (id) {
      void dispatch(fetchProductById(id));
    }
  }, [dispatch, id]);

  if (detailLoading) {
    return <div className="empty-state">Loading product...</div>;
  }

  if (error || !product) {
    return (
      <div className="empty-state">
        <p>{error ?? 'Product not found.'}</p>
        <Link to="/">← Back to Catalog</Link>
      </div>
    );
  }

  const busy = mutatingProductId === product.id;

  const handleAdd = async (goToCart: boolean) => {
    const res = await dispatch(
      addCartItem({
        productId: product.id,
        quantity,
        productName: product.name,
      }),
    );
    if (goToCart && addCartItem.fulfilled.match(res)) {
      navigate('/cart');
    }
  };

  return (
    <div>
      <div className="breadcrumb">
        <Link to="/">← Back to Catalog</Link>
      </div>

      <section className="product-detail card">
        <div className="detail-emoji">{product.image_emoji}</div>
        <div className="detail-info">
          <span className="badge">{product.category}</span>
          <h1>{product.name}</h1>
          <p className="detail-desc">{product.description}</p>
          <div className="detail-meta">
            <span className="price-lg">{formatMoney(product.price_cents)}</span>
            <span className={`stock ${product.stock === 0 ? 'out' : ''}`}>
              {product.stock > 0 ? `${product.stock} available` : 'Out of stock'}
            </span>
          </div>

          <div className="add-form">
            <label>
              Quantity
              <input
                type="number"
                min={1}
                max={Math.max(1, product.stock)}
                value={quantity}
                disabled={product.stock === 0}
                onChange={(e) => setQuantity(Math.max(1, Number(e.target.value) || 1))}
              />
            </label>
            <button
              type="button"
              className="btn btn-primary"
              disabled={product.stock === 0 || busy}
              onClick={() => void handleAdd(false)}
            >
              {busy ? 'Adding...' : 'Add to Cart'}
            </button>
            <button
              type="button"
              className="btn btn-secondary"
              disabled={product.stock === 0 || busy}
              onClick={() => void handleAdd(true)}
            >
              Add &amp; Go to Cart
            </button>
          </div>

          <p className="api-hint">
            JSON endpoint:{' '}
            <a href={`/api/products/${product.id}`} target="_blank" rel="noreferrer">
              <code>GET /api/products/{product.id}</code>
            </a>
          </p>
        </div>
      </section>
    </div>
  );
}
