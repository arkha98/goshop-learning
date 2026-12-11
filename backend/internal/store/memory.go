package store

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"goshop/internal/domain"
)

// MemoryRepo is a generic, thread-safe in-memory repository for any Identifiable type.
// It uses a read-write mutex (sync.RWMutex) so multiple readers can proceed concurrently
// while writers take an exclusive lock.
type MemoryRepo[T domain.Identifiable] struct {
	mu       sync.RWMutex
	resource string
	items    map[string]T
}

// NewMemoryRepo constructs an empty generic repository.
func NewMemoryRepo[T domain.Identifiable](resource string) *MemoryRepo[T] {
	return &MemoryRepo[T]{
		resource: resource,
		items:    make(map[string]T),
	}
}

// Get retrieves a single item by ID, respecting context cancellation.
func (r *MemoryRepo[T]) Get(ctx context.Context, id string) (T, error) {
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	item, ok := r.items[id]
	if !ok {
		var zero T
		return zero, &domain.NotFoundError{Resource: r.resource, ID: id}
	}
	return item, nil
}

// List returns all stored items sorted deterministically by ID.
func (r *MemoryRepo[T]) List(ctx context.Context) ([]T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]T, 0, len(r.items))
	for _, item := range r.items {
		result = append(result, item)
	}

	slices.SortFunc(result, func(a, b T) int {
		return cmp.Compare(a.GetID(), b.GetID())
	})
	return result, nil
}

// Save inserts or overwrites an item by its GetID() key.
func (r *MemoryRepo[T]) Save(ctx context.Context, item T) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(item.GetID()) == "" {
		return &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.items[item.GetID()] = item
	return nil
}

// Delete removes an item by ID or returns NotFoundError if absent.
func (r *MemoryRepo[T]) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.items[id]; !ok {
		return &domain.NotFoundError{Resource: r.resource, ID: id}
	}
	delete(r.items, id)
	return nil
}

// ProductMemoryStore embeds MemoryRepo[domain.Product] to inherit generic CRUD
// and adds domain-specific search and atomic stock reservation.
type ProductMemoryStore struct {
	*MemoryRepo[domain.Product]
	seedOnce sync.Once
}

// NewProductMemoryStore initializes a product store with default sample items.
func NewProductMemoryStore() *ProductMemoryStore {
	s := &ProductMemoryStore{
		MemoryRepo: NewMemoryRepo[domain.Product]("product"),
	}
	s.SeedDefaults()
	return s
}

// SeedDefaults populates sample catalog items exactly once using sync.Once.
func (s *ProductMemoryStore) SeedDefaults() {
	s.seedOnce.Do(func() {
		now := time.Now().UTC()
		defaults := []domain.Product{
			{
				ID:          "gopher-mug",
				Name:        "Gopher Ceramic Mug",
				Category:    "Accessories",
				Description: "Matte cyan 350ml mug with classic Go Gopher illustration. Dishwasher safe.",
				Price:       1850,
				Stock:       15,
				ImageEmoji:  "☕",
			},
			{
				ID:          "concurrency-tee",
				Name:        "Channels & Goroutines Tee",
				Category:    "Apparel",
				Description: "100% combed cotton t-shirt celebrating 'Don't communicate by sharing memory'.",
				Price:       2900,
				Stock:       12,
				ImageEmoji:  "👕",
			},
			{
				ID:          "stdlib-handbook",
				Name:        "Go Stdlib Field Guide",
				Category:    "Books",
				Description: "Pocket reference covering net/http, sync, context, and io interfaces.",
				Price:       3499,
				Stock:       8,
				ImageEmoji:  "📘",
			},
			{
				ID:          "mechanical-keycap",
				Name:        "Go Blue Artisan Keycap",
				Category:    "Hardware",
				Description: "PBT Cherry-profile ESC keycap in signature Go cyan.",
				Price:       2400,
				Stock:       20,
				ImageEmoji:  "⌨️",
			},
			{
				ID:          "sticker-pack",
				Name:        "Gopher Sticker Pack (10x)",
				Category:    "Accessories",
				Description: "Weatherproof vinyl laptop stickers featuring 10 classic Gopher poses.",
				Price:       899,
				Stock:       40,
				ImageEmoji:  "🏷️",
			},
			{
				ID:          "gopher-hoodie",
				Name:        "Zero-Dependency Hoodie",
				Category:    "Apparel",
				Description: "Heavyweight fleece hoodie built to compile in any weather.",
				Price:       5800,
				Stock:       6,
				ImageEmoji:  "🧥",
			},
		}

		s.mu.Lock()
		defer s.mu.Unlock()
		for _, p := range defaults {
			p.Touch(now)
			s.items[p.ID] = p
		}
	})
}

// Search filters products by substring query and optional category.
func (s *ProductMemoryStore) Search(ctx context.Context, query, category string) ([]domain.Product, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	q := strings.ToLower(strings.TrimSpace(query))
	cat := strings.ToLower(strings.TrimSpace(category))

	s.mu.RLock()
	defer s.mu.RUnlock()

	var matches []domain.Product
	for _, p := range s.items {
		if cat != "" && cat != "all" && strings.ToLower(p.Category) != cat {
			continue
		}
		if q != "" {
			haystack := strings.ToLower(p.Name + " " + p.Description + " " + p.Category)
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		matches = append(matches, p)
	}

	slices.SortFunc(matches, func(a, b domain.Product) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return matches, nil
}

// Categories returns sorted unique product categories.
func (s *ProductMemoryStore) Categories(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	seen := make(map[string]struct{})
	for _, p := range s.items {
		seen[p.Category] = struct{}{}
	}
	cats := make([]string, 0, len(seen))
	for c := range seen {
		cats = append(cats, c)
	}
	slices.Sort(cats)
	return cats, nil
}

// ReserveStock atomically validates all cart items and deducts inventory under a single write lock.
// If any product is missing or lacks stock, zero inventory changes are persisted.
func (s *ProductMemoryStore) ReserveStock(ctx context.Context, items []domain.CartItem) ([]domain.OrderItem, domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if len(items) == 0 {
		return nil, 0, domain.ErrEmptyCart
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Phase 1: Validate every item before mutating any stock (all-or-nothing).
	orderItems := make([]domain.OrderItem, 0, len(items))
	var total domain.Money

	for _, ci := range items {
		if ci.Quantity <= 0 {
			return nil, 0, &domain.ValidationError{Field: "quantity", Message: "must be positive"}
		}
		prod, ok := s.items[ci.ProductID]
		if !ok {
			return nil, 0, &domain.NotFoundError{Resource: "product", ID: ci.ProductID}
		}
		if prod.Stock < ci.Quantity {
			return nil, 0, &domain.InsufficientStockError{
				ProductID:   prod.ID,
				ProductName: prod.Name,
				Requested:   ci.Quantity,
				Available:   prod.Stock,
			}
		}
		orderItems = append(orderItems, domain.OrderItem{
			ProductID: prod.ID,
			Name:      prod.Name,
			UnitPrice: prod.Price,
			Quantity:  ci.Quantity,
		})
		total += prod.Price.Multiply(ci.Quantity)
	}

	// Phase 2: Commit stock deductions now that all checks passed.
	now := time.Now().UTC()
	for _, ci := range items {
		prod := s.items[ci.ProductID]
		prod.Stock -= ci.Quantity
		prod.Touch(now)
		s.items[ci.ProductID] = prod
	}

	return orderItems, total, nil
}

// OrderMemoryStore embeds MemoryRepo[domain.Order] and supports status transitions.
type OrderMemoryStore struct {
	*MemoryRepo[domain.Order]
}

// NewOrderMemoryStore initializes an empty order repository.
func NewOrderMemoryStore() *OrderMemoryStore {
	return &OrderMemoryStore{
		MemoryRepo: NewMemoryRepo[domain.Order]("order"),
	}
}

// ListNewest returns orders sorted newest-first.
func (s *OrderMemoryStore) ListNewest(ctx context.Context) ([]domain.Order, error) {
	orders, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(orders, func(a, b domain.Order) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return orders, nil
}

// UpdateStatus transitions an order's status and updates its timestamp.
func (s *OrderMemoryStore) UpdateStatus(ctx context.Context, id string, status domain.OrderStatus) (domain.Order, error) {
	if err := ctx.Err(); err != nil {
		return domain.Order{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	order, ok := s.items[id]
	if !ok {
		return domain.Order{}, &domain.NotFoundError{Resource: "order", ID: id}
	}
	order.Status = status
	order.Touch(time.Now().UTC())
	s.items[id] = order
	return order, nil
}

// CartMemoryStore keeps per-session shopping carts safe for concurrent HTTP requests.
type CartMemoryStore struct {
	mu    sync.RWMutex
	carts map[string]map[string]int // sessionID -> productID -> quantity
}

// NewCartMemoryStore constructs a session cart store.
func NewCartMemoryStore() *CartMemoryStore {
	return &CartMemoryStore{
		carts: make(map[string]map[string]int),
	}
}

// Add increments the quantity of productID in sessionID's cart.
func (c *CartMemoryStore) Add(ctx context.Context, sessionID, productID string, qty int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if qty <= 0 {
		return &domain.ValidationError{Field: "quantity", Message: "must be positive"}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.carts[sessionID] == nil {
		c.carts[sessionID] = make(map[string]int)
	}
	c.carts[sessionID][productID] += qty
	return nil
}

// Set replaces the quantity of productID, or removes it if qty <= 0.
func (c *CartMemoryStore) Set(ctx context.Context, sessionID, productID string, qty int) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	sessionCart := c.carts[sessionID]
	if sessionCart == nil {
		if qty <= 0 {
			return nil
		}
		sessionCart = make(map[string]int)
		c.carts[sessionID] = sessionCart
	}
	if qty <= 0 {
		delete(sessionCart, productID)
		return nil
	}
	sessionCart[productID] = qty
	return nil
}

// Remove deletes a single product from the session's cart.
func (c *CartMemoryStore) Remove(ctx context.Context, sessionID, productID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if sessionCart := c.carts[sessionID]; sessionCart != nil {
		delete(sessionCart, productID)
	}
	return nil
}

// Clear empties a session's cart (called after successful checkout).
func (c *CartMemoryStore) Clear(ctx context.Context, sessionID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.carts, sessionID)
	return nil
}

// Items returns a deterministic snapshot of the session's cart items.
func (c *CartMemoryStore) Items(ctx context.Context, sessionID string) ([]domain.CartItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	sessionCart := c.carts[sessionID]
	items := make([]domain.CartItem, 0, len(sessionCart))
	for pid, qty := range sessionCart {
		items = append(items, domain.CartItem{ProductID: pid, Quantity: qty})
	}
	slices.SortFunc(items, func(a, b domain.CartItem) int {
		return cmp.Compare(a.ProductID, b.ProductID)
	})
	return items, nil
}

// TotalCount returns the total number of units in a session's cart.
func (c *CartMemoryStore) TotalCount(ctx context.Context, sessionID string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	total := 0
	for _, qty := range c.carts[sessionID] {
		total += qty
	}
	return total, nil
}

// ExportSnapshot demonstrates encoding/json, os.WriteFile, and sync.WaitGroup
// by exporting products and orders concurrently into JSON files.
func ExportSnapshot(ctx context.Context, dir string, products domain.ProductStore, orders domain.OrderStore) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create export directory: %w", err)
	}

	var (
		wg   sync.WaitGroup
		errs = make(chan error, 2)
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		list, err := products.List(ctx)
		if err != nil {
			errs <- fmt.Errorf("list products: %w", err)
			return
		}
		errs <- writeJSONFile(filepath.Join(dir, "products.json"), list)
	}()

	go func() {
		defer wg.Done()
		list, err := orders.List(ctx)
		if err != nil {
			errs <- fmt.Errorf("list orders: %w", err)
			return
		}
		errs <- writeJSONFile(filepath.Join(dir, "orders.json"), list)
	}()

	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func writeJSONFile(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
