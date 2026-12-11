# GoShop — Learn Go by Building a Shopping Website

**GoShop** is a full-stack e-commerce web application combining a **Go (`go 1.25`) + MySQL** backend (`net/http`, `database/sql`, `embed.FS`, goroutines, channels, `log/slog`, SSE) with a responsive **React + TypeScript + Redux Toolkit** frontend, embedded SQL migrations, and **Docker Compose**.

---

## Features

- **React + TypeScript + Redux Toolkit SPA (`frontend/`)**: Responsive single-page storefront with instant category/search filtering, optimistic cart quantity steppers, toast notifications, and live Redux state synced to Go's Server-Sent Events (`/events`).
- **JSON REST API**: Query products and create/inspect orders via JSON endpoints.
- **Asynchronous Order Fulfillment**: Background worker goroutines process orders (`Pending` → `Processing` → `Confirmed`) using buffered channels and `select`.
- **Real-Time Live Order Feed (SSE)**: Server-Sent Events (`/events`) stream order status transitions directly to the Orders page.
- **MySQL Relational Persistence (`database/sql`)**: Stores products, carts, orders, and order line items in the `goshop` MySQL database with `SELECT ... FOR UPDATE` ACID checkout transactions.
- **Automatic Embedded Migrations (`migrations/*.sql`)**: Automatically creates the `goshop` database, applies versioned SQL schema & seed migrations on startup, and tracks them in `schema_migrations`.
- **Docker & Docker Compose**: Multi-stage `Dockerfile` and `docker-compose.yml` matching your `mysql-test` MySQL setup.
- **In-Memory Fallback Mode**: Run with `-storage=memory` anytime for fast zero-database local demos or unit tests.
- **Graceful Shutdown & Structured Logging**: `signal.NotifyContext` + `http.Server.Shutdown` + `log/slog`.

---

## Quick Start

> **Requires Go 1.25+ (for local runs) or Docker Compose.**

### Option 1: Full Stack with Docker Compose

```bash
docker compose up --build
```
This starts three services:
- **MySQL** (`mysql-test`, database `goshop`, volume `mysql_data`) on `localhost:3306`
- **Go Backend API** (`goshop-backend`) on [http://localhost:8080](http://localhost:8080)
- **React Frontend (Nginx)** (`goshop-frontend`) on [http://localhost:3000](http://localhost:3000)

### Option 2: Run Backend & Frontend Separately in Dev Mode

1. **Start the Go + MySQL backend** (requires `mysql-test` on `localhost:3306`):
   ```bash
   cd backend
   go run ./cmd/shop
   ```
2. **Start the React + Vite dev server with hot reload**:
   ```bash
   cd frontend
   npm install
   npm run dev
   ```
   Open [http://localhost:5173](http://localhost:5173) (Vite proxies `/api` and `/events` to `localhost:8080`).

### Option 3: Run Backend Without MySQL (In-Memory Mode)

```bash
cd backend
go run ./cmd/shop -storage=memory
```

### Tests & Benchmarks

1. **Run unit tests (with race detector)**:
   ```bash
   cd backend
   go test -v -race ./...
   ```

2. **Run live MySQL integration tests**:
   ```bash
   cd backend
   GOSHOP_TEST_DSN="root:qwepoiqwe123@tcp(127.0.0.1:3306)/goshop?parseTime=true&loc=UTC" go test -v ./internal/store -run TestMySQLIntegration
   ```

3. **Run benchmarks**:
   ```bash
   cd backend
   go test -bench=. ./internal/store
   ```

---

## Project Structure

```text
.
├── docker-compose.yml                # MySQL (goshop DB) + Go backend + React Nginx frontend
├── backend/                          # Go REST API + SSE + MySQL service
│   ├── Dockerfile                    # Multi-stage static Go build
│   ├── go.mod
│   ├── go.sum
│   ├── migrations/
│   │   ├── embed.go                  # //go:embed *.sql
│   │   ├── 001_init_schema.sql       # products, orders, order_items, cart_items tables
│   │   └── 002_seed_products.sql     # Idempotent initial catalog seed
│   ├── cmd/shop/main.go              # Entry point: flags, MySQL/memory wiring, slog, shutdown
│   └── internal/
│       ├── domain/
│       │   ├── errors.go             # Sentinel errors, custom error structs, Unwrap()
│       │   ├── interfaces.go         # Implicit interfaces, interface embedding, generic constraints
│       │   ├── models.go             # Defined types, iota enums, struct embedding, validation
│       │   └── models_test.go        # Table-driven tests, errors.Is / errors.As tests
│       ├── store/
│       │   ├── memory.go             # Generic MemoryRepo[T], RWMutex, sync.Once, WaitGroup export
│       │   ├── memory_test.go        # Concurrent race test, t.TempDir(), benchmarks
│       │   ├── mysql.go              # database/sql MySQL stores, migrations, SELECT FOR UPDATE
│       │   └── mysql_test.go         # Embedded migration check & live MySQL integration test
│       ├── worker/
│       │   └── processor.go          # EventBroker pub/sub, worker pool goroutines, channels & select
│       └── web/
│           ├── middleware.go         # Middleware chaining, CORS, context.WithValue, defer/recover, slog
│           ├── handlers.go           # Go 1.22 ServeMux routing, JSON REST APIs, SSE
│           └── handlers_test.go      # httptest integration tests (API, Cart, Checkout, Orders)
├── frontend/                         # React + TypeScript + Redux Toolkit + Vite SPA
│   ├── Dockerfile                    # Multi-stage Node 22 build -> Nginx Alpine
│   ├── nginx.conf                    # Reverse-proxies /api & /events to backend:8080
│   ├── package.json
│   ├── tsconfig.json
│   ├── vite.config.ts                # Proxies /api & /events in dev; builds to frontend/dist
│   └── src/
│       ├── api/client.ts             # Typed fetch API client
│       ├── store/                    # Redux Toolkit slices (catalog, cart, orders, ui)
│       ├── pages/                    # CatalogPage, ProductDetailPage, CartPage, OrdersPage
│       ├── components/               # Header, ToastContainer
│       └── types/shop.ts             # TypeScript domain models
└── docs/
    ├── 01-go-basics-and-types.md
    ├── 02-interfaces-generics-errors.md
    ├── 03-concurrency-and-context.md
    ├── 04-web-stdlib-and-patterns.md
    ├── 05-testing-and-tooling.md
    ├── 06-mysql-database-and-docker.md
    └── 07-react-redux-frontend.md
```

---

## Go Feature Map (Where to Look)

| Go Concept | Where It Lives | Guide |
|---|---|---|
| Modules, packages, `internal/` visibility | `go.mod`, all packages | [01 Basics & Types](docs/01-go-basics-and-types.md) |
| Defined types & `fmt.Stringer` (`Money`) | `internal/domain/models.go` | [01 Basics & Types](docs/01-go-basics-and-types.md) |
| `iota` enums & `MarshalText` (`OrderStatus`) | `internal/domain/models.go` | [01 Basics & Types](docs/01-go-basics-and-types.md) |
| Struct embedding (`Auditable`, `MemoryRepo`) | `internal/domain/models.go`, `internal/store/memory.go` | [01 Basics & Types](docs/01-go-basics-and-types.md) |
| Pointer vs value receivers | `internal/domain/models.go` (`Touch` vs `Format`) | [01 Basics & Types](docs/01-go-basics-and-types.md) |
| Implicit interfaces & composition | `internal/domain/interfaces.go` | [02 Interfaces, Generics & Errors](docs/02-interfaces-generics-errors.md) |
| Generics (`Repository[T Identifiable]`) | `internal/domain/interfaces.go`, `internal/store/memory.go` | [02 Interfaces, Generics & Errors](docs/02-interfaces-generics-errors.md) |
| Sentinel & typed errors (`errors.Is` / `As`) | `internal/domain/errors.go`, `internal/web/handlers.go` | [02 Interfaces, Generics & Errors](docs/02-interfaces-generics-errors.md) |
| Goroutines, channels & `select` | `internal/worker/processor.go` | [03 Concurrency & Context](docs/03-concurrency-and-context.md) |
| `sync.RWMutex`, `sync.Once`, `sync.WaitGroup` | `internal/store/memory.go`, `internal/worker/processor.go` | [03 Concurrency & Context](docs/03-concurrency-and-context.md) |
| `sync/atomic` (`atomic.Uint64`) | `internal/web/handlers.go` | [03 Concurrency & Context](docs/03-concurrency-and-context.md) |
| `context.Context` & graceful shutdown | `cmd/shop/main.go`, `internal/web/middleware.go` | [03 Concurrency & Context](docs/03-concurrency-and-context.md) |
| Go 1.22 `http.ServeMux` (`GET /products/{id}`) | `internal/web/handlers.go` | [04 Web Stdlib & Patterns](docs/04-web-stdlib-and-patterns.md) |
| Middleware chaining & `defer`/`recover()` | `internal/web/middleware.go` | [04 Web Stdlib & Patterns](docs/04-web-stdlib-and-patterns.md) |
| `embed.FS` & `html/template` | `internal/web/assets.go`, `internal/web/handlers.go` | [04 Web Stdlib & Patterns](docs/04-web-stdlib-and-patterns.md) |
| `encoding/json` & `http.MaxBytesReader` | `internal/web/handlers.go`, `internal/store/memory.go` | [04 Web Stdlib & Patterns](docs/04-web-stdlib-and-patterns.md) |
| `log/slog` structured logging & `flag` | `cmd/shop/main.go`, `internal/web/middleware.go` | [04 Web Stdlib & Patterns](docs/04-web-stdlib-and-patterns.md) |
| Server-Sent Events (SSE) with `http.Flusher` | `internal/web/handlers.go` (`handleSSEEvents`) | [04 Web Stdlib & Patterns](docs/04-web-stdlib-and-patterns.md) |
| Table-driven tests, `httptest`, `-race`, benchmarks | `*_test.go` | [05 Testing & Tooling](docs/05-testing-and-tooling.md) |
| `database/sql`, MySQL pooling, `SELECT FOR UPDATE`, migrations, Docker | `internal/store/mysql.go`, `migrations/`, `docker-compose.yml` | [06 MySQL & Docker](docs/06-mysql-database-and-docker.md) |
| React 18, TypeScript, Redux Toolkit, optimistic cart & SSE sync | `frontend/src/store/`, `frontend/src/pages/` | [07 React & Redux Frontend](docs/07-react-redux-frontend.md) |

---

## JSON API Cheat Sheet

- `GET /healthz` — Health check
- `GET /api/products?q=mug&category=Accessories` — List / filter products and categories
- `GET /api/products/{id}` — Get a single product
- `GET /api/cart` — Get current session cart
- `POST /api/cart/items` — Add product to session cart (`{"product_id":"gopher-mug","quantity":1}`)
- `PATCH /api/cart/items/{id}` — Update item quantity (`{"quantity":3}`)
- `DELETE /api/cart/items/{id}` — Remove item from cart
- `POST /api/checkout` — Checkout current session cart (`{"customer_name":"Ada","email":"ada@example.com"}`)
- `GET /api/orders` — List all orders
- `GET /api/orders/{id}` — Get a single order
- `POST /api/orders` — Create an order directly:
  ```bash
  curl -X POST http://localhost:8080/api/orders \
    -H "Content-Type: application/json" \
    -d '{"customer_name":"Ada","email":"ada@example.com","items":[{"product_id":"gopher-mug","quantity":2}]}'
  ```
- `GET /events` — Live Server-Sent Events stream of `OrderEvent` updates
