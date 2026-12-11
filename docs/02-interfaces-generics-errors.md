# 02 — Interfaces, Generics, and Error Handling

This guide covers Go's approach to polymorphism, generic programming, and explicit error values.

---

## 1. Implicit Interfaces & Composition

In `internal/domain/interfaces.go`:

```go
type Identifiable interface {
	GetID() string
}

type Repository[T Identifiable] interface {
	Get(ctx context.Context, id string) (T, error)
	List(ctx context.Context) ([]T, error)
	Save(ctx context.Context, item T) error
	Delete(ctx context.Context, id string) error
}
```

Key Go idioms shown here:
- **No `implements` keyword**: Any type with matching methods automatically satisfies an interface. `ProductMemoryStore` satisfies `domain.ProductStore` simply by having those methods.
- **Small, focused interfaces**: `EventPublisher` has just two methods (`Publish` and `Subscribe`). Small interfaces are easy to mock or swap (e.g., swapping in-memory storage for PostgreSQL later without changing HTTP handlers).
- **Interface embedding**: `ProductStore` embeds `Repository[Product]` and adds `Search` and `ReserveStock`.

---

## 2. Go Generics (`[T domain.Identifiable]`)

Before Go 1.18, you would have had to write separate `ProductMemoryRepo` and `OrderMemoryRepo` implementations—or sacrifice type safety with `any`.

In `internal/store/memory.go`, we write the CRUD logic **once**:

```go
type MemoryRepo[T domain.Identifiable] struct {
	mu       sync.RWMutex
	resource string
	items    map[string]T
}
```

- `T` is constrained by `domain.Identifiable`, meaning inside `MemoryRepo[T]`, the compiler guarantees `item.GetID()` exists and returns `string`.
- Notice `var zero T` in `Get`: when returning an error for a generic type `T`, declaring `var zero T` cleanly gives the zero value of whatever `T` is (`Product{}` or `Order{}`).
- We also use the Go standard library generic helpers `slices.SortFunc` and `cmp.Compare` so `List()` works deterministically for any `T`.

---

## 3. Explicit Error Handling (`errors.Is`, `errors.As`, `%w`)

Go treats errors as ordinary return values rather than throwing exceptions.

In `internal/domain/errors.go`, GoShop combines **sentinel errors** with **typed error structs**:

```go
var ErrNotFound = errors.New("resource not found")

type NotFoundError struct {
	Resource string
	ID       string
}

func (e *NotFoundError) Unwrap() error {
	return ErrNotFound
}
```

Why both?
1. **`errors.Is(err, domain.ErrNotFound)`**: Walks the error chain (via `Unwrap()` or `fmt.Errorf("...: %w", err)`) to check *what category* of failure happened—returning HTTP `404 Not Found`.
2. **`errors.As(err, &stockErr)`**: Extracts the typed `*domain.InsufficientStockError` struct in `internal/web/handlers.go` (`handleDomainErrorJSON`) so the JSON API can return structured fields:
   ```json
   {
     "error": "not enough stock for ...",
     "product": "gopher-hoodie",
     "requested": 999,
     "available": 6
   }
   ```

Always wrap lower-level errors with `fmt.Errorf("context: %w", err)` instead of `%v` so callers retain the ability to inspect root causes with `errors.Is` and `errors.As`.
