package domain

import "context"

// Identifiable is a generic type constraint requiring entities to expose an ID.
// It can be used both as a type parameter constraint and a regular interface.
type Identifiable interface {
	GetID() string
}

// Repository is a generic CRUD interface parameterized by any Identifiable type T.
// Notice how Go interfaces are satisfied implicitly—implementations don't write "implements".
type Repository[T Identifiable] interface {
	Get(ctx context.Context, id string) (T, error)
	List(ctx context.Context) ([]T, error)
	Save(ctx context.Context, item T) error
	Delete(ctx context.Context, id string) error
}

// ProductStore extends generic Repository[Product] with shop-specific inventory behavior.
// This demonstrates interface embedding/composition.
type ProductStore interface {
	Repository[Product]
	Search(ctx context.Context, query, category string) ([]Product, error)
	Categories(ctx context.Context) ([]string, error)
	ReserveStock(ctx context.Context, items []CartItem) ([]OrderItem, Money, error)
}

// OrderStore defines persistence operations specific to customer orders.
type OrderStore interface {
	Repository[Order]
	ListNewest(ctx context.Context) ([]Order, error)
	UpdateStatus(ctx context.Context, id string, status OrderStatus) (Order, error)
}

// CartStore persists per-session shopping carts (in memory or in MySQL).
type CartStore interface {
	Add(ctx context.Context, sessionID, productID string, qty int) error
	Set(ctx context.Context, sessionID, productID string, qty int) error
	Remove(ctx context.Context, sessionID, productID string) error
	Clear(ctx context.Context, sessionID string) error
	Items(ctx context.Context, sessionID string) ([]CartItem, error)
	TotalCount(ctx context.Context, sessionID string) (int, error)
}

// EventPublisher decouples order state producers from consumers (SSE, loggers, metrics).
type EventPublisher interface {
	Publish(event OrderEvent)
	Subscribe() (<-chan OrderEvent, func())
}
