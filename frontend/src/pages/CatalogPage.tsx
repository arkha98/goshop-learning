import { useEffect } from 'react';
import { Link } from 'react-router-dom';
import { addCartItem } from '../store/cartSlice';
import { fetchProducts, setActiveCategory, setQuery } from '../store/catalogSlice';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { formatMoney } from '../utils/format';

export function CatalogPage() {
  const dispatch = useAppDispatch();
  const { items, categories, query, activeCategory, loading, error } = useAppSelector(
    (s) => s.catalog,
  );
  const mutatingProductId = useAppSelector((s) => s.cart.mutatingProductId);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void dispatch(fetchProducts({ query, category: activeCategory }));
    }, 150);
    return () => window.clearTimeout(timer);
  }, [dispatch, query, activeCategory]);

  return (
    <div>
      <section className="hero">
        <div>
          <h1>Learn Go + React + Redux</h1>
          <p>
            Go + MySQL backend with instant React, TypeScript &amp; Redux Toolkit state updates.
          </p>
        </div>
        <div className="search-form">
          <input
            type="search"
            value={query}
            onChange={(e) => dispatch(setQuery(e.target.value))}
            placeholder="Search Go merch..."
            aria-label="Search products"
          />
          <select
            value={activeCategory}
            onChange={(e) => dispatch(setActiveCategory(e.target.value))}
            aria-label="Filter by category"
          >
            <option value="all">All Categories</option>
            {categories.map((cat) => (
              <option key={cat} value={cat}>
                {cat}
              </option>
            ))}
          </select>
        </div>
      </section>

      <div className="category-chips">
        <button
          type="button"
          className={`chip ${activeCategory === 'all' ? 'active' : ''}`}
          onClick={() => dispatch(setActiveCategory('all'))}
        >
          All
        </button>
        {categories.map((cat) => (
          <button
            key={cat}
            type="button"
            className={`chip ${activeCategory === cat ? 'active' : ''}`}
            onClick={() => dispatch(setActiveCategory(cat))}
          >
            {cat}
          </button>
        ))}
      </div>

      {error && <div className="alert alert-error">{error}</div>}

      {loading && items.length === 0 ? (
        <div className="empty-state">Loading catalog...</div>
      ) : items.length > 0 ? (
        <section className="product-grid">
          {items.map((prod) => {
            const adding = mutatingProductId === prod.id;
            return (
              <article key={prod.id} className="card">
                <div className="card-emoji">{prod.image_emoji}</div>
                <div className="card-body">
                  <span className="badge">{prod.category}</span>
                  <h2>
                    <Link to={`/products/${prod.id}`}>{prod.name}</Link>
                  </h2>
                  <p className="card-desc">{prod.description}</p>
                </div>
                <div className="card-footer">
                  <div>
                    <div className="price">{formatMoney(prod.price_cents)}</div>
                    <div className={`stock ${prod.stock === 0 ? 'out' : ''}`}>
                      {prod.stock > 0 ? `${prod.stock} in stock` : 'Out of stock'}
                    </div>
                  </div>
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={prod.stock === 0 || adding}
                    onClick={() =>
                      void dispatch(
                        addCartItem({
                          productId: prod.id,
                          quantity: 1,
                          productName: prod.name,
                        }),
                      )
                    }
                  >
                    {adding ? 'Adding...' : 'Add to Cart'}
                  </button>
                </div>
              </article>
            );
          })}
        </section>
      ) : (
        <div className="empty-state">
          <p>
            No products matched your filter.{' '}
            <button
              type="button"
              className="link-btn"
              onClick={() => {
                dispatch(setQuery(''));
                dispatch(setActiveCategory('all'));
              }}
            >
              Reset filters
            </button>
          </p>
        </div>
      )}
    </div>
  );
}
