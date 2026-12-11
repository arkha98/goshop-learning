# 01 — Go Basics, Packages, and the Type System

This guide explains how Go organizes code and models domain data in **GoShop**.

---

## 1. Modules, Packages, and `internal/`

- **`go.mod`** declares the module path (`module goshop`) and minimum Go version (`go 1.22`).
- Every directory of `.go` files is a **package**. For example, `internal/domain/*.go` all begin with `package domain`.
- **Visibility by capitalization**:
  - Identifiers starting with an **Uppercase** letter (like `Product`, `Format()`, `StatusPending`) are **exported** (public to other packages).
  - Identifiers starting with a **lowercase** letter (like `requestIDKey`, `runWorker`) are **unexported** (private to that package).
- **`internal/` is enforced by the Go compiler**: packages inside `internal/` can only be imported by code inside the `goshop` module, preventing accidental external coupling.

---

## 2. Defined Types (`Money`)

In `internal/domain/models.go`:

```go
type Money int64

func (m Money) Format() string { ... }
func (m Money) String() string { return m.Format() }
```

Why define `type Money int64` instead of using `float64`?
1. Floating-point math (`0.1 + 0.2 == 0.30000000000000004`) causes penny errors in billing. Storing cents as `int64` is exact.
2. Defining a new type lets us attach domain methods (`Format`, `Multiply`, `String`) and prevent accidentally mixing raw counts (`int`) with money values at compile time.
3. Implementing `String() string` satisfies `fmt.Stringer`, so `fmt.Println(price)` and HTML templates format it automatically.

---

## 3. Enums with `iota`

Go has no `enum` keyword. Instead, it uses typed constants with `iota` (`internal/domain/models.go`):

```go
type OrderStatus int

const (
	StatusPending OrderStatus = iota // 0
	StatusProcessing                 // 1
	StatusConfirmed                  // 2
	StatusCancelled                  // 3
)
```

We also implement:
- `String() string` (`fmt.Stringer`) so statuses render as `"Pending"` instead of `0`.
- `MarshalText() ([]byte, error)` (`encoding.TextMarshaler`) so `encoding/json` serializes `"status": "Confirmed"` instead of `"status": 2`.

---

## 4. Structs, Tags, and Composition (Embedding)

Go uses **composition instead of class inheritance**. Look at `Auditable` and `Product` in `internal/domain/models.go`:

```go
type Auditable struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Product struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Price Money  `json:"price_cents"`
	Auditable
}
```

- Because `Auditable` is embedded anonymously inside `Product`, `product.CreatedAt` and `product.Touch(now)` are **promoted** directly onto `Product`.
- Backtick **struct tags** (`` `json:"price_cents"` ``) instruct `encoding/json` how to name fields when serializing/deserializing.

We use the exact same embedding pattern in `internal/store/memory.go` where `ProductMemoryStore` embeds `*MemoryRepo[domain.Product]` to inherit `Get`, `List`, `Save`, and `Delete`.

---

## 5. Value Receivers vs. Pointer Receivers

Compare these two methods in `internal/domain/models.go`:

- **Value receiver** — `func (m Money) Format() string` or `func (p Product) Validate() error`:
  Receives a copy. Safe for read-only inspection and small immutable values.
- **Pointer receiver** — `func (a *Auditable) Touch(now time.Time)`:
  Receives a pointer (`*Auditable`) so mutations to `a.UpdatedAt` persist on the caller's struct.

**Rule of thumb**: Use a pointer receiver if the method mutates the receiver, if the struct contains a `sync.Mutex` (mutexes must never be copied!), or if the struct is large.
