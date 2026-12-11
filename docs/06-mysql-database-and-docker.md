# 06 — MySQL (`database/sql`), Migrations, and Docker Compose

This guide explains how GoShop connects to MySQL using Go's `database/sql` standard library package, runs embedded SQL migrations, prevents overselling with row-level transactions, and packages everything with Docker Compose.

---

## 1. Go's `database/sql` Architecture

Go separates the **generic SQL API** (`database/sql`) from the **driver implementation** (`github.com/go-sql-driver/mysql`):

- In `internal/store/mysql.go`, we import `_ "github.com/go-sql-driver/mysql"` (or `mysql.ParseDSN`) which registers the `"mysql"` driver with `database/sql`.
- `*sql.DB` is **not** a single connection—it is a thread-safe **connection pool**:
  - `db.SetMaxOpenConns(25)` limits simultaneous database connections.
  - `db.SetMaxIdleConns(10)` keeps warm connections ready.
  - `db.SetConnMaxLifetime(5 * time.Minute)` recycles aging connections cleanly.

### Always Use `?` Parameterized Queries

All queries in `internal/store/mysql.go` pass user input as bind parameters (`WHERE id = ?`) rather than concatenating strings—preventing SQL injection completely.

---

## 2. Automatic `goshop` Database Creation & Migrations

In `internal/store/mysql.go`:

1. **`OpenMySQL(ctx, dsn)`** parses the DSN, connects without a database name first (`ensureDatabase`), waits with retries for MySQL readiness, and runs:
   ```sql
   CREATE DATABASE IF NOT EXISTS `goshop` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
   ```
   This guarantees it works even against a bare `mysql-test` container that did not set `MYSQL_DATABASE=goshop`.
2. **`RunMigrations(ctx, db, migrations.FS)`** reads embedded SQL files from `migrations/`:
   - `migrations/001_init_schema.sql` — creates `products`, `orders`, `order_items` (with `FOREIGN KEY ... ON DELETE CASCADE`), and `cart_items`.
   - `migrations/002_seed_products.sql` — idempotently seeds the 6 starter products using `ON DUPLICATE KEY UPDATE id = id`.
   - Applied files are tracked in `schema_migrations` so each migration runs once.

---

## 3. ACID Transactions & `SELECT ... FOR UPDATE`

In `MySQLProductStore.ReserveStock` (`internal/store/mysql.go`), checkout uses a database transaction instead of an in-memory mutex:

```go
tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
if err != nil {
	return nil, 0, err
}
defer func() { _ = tx.Rollback() }()
```

1. `SELECT name, price_cents, stock FROM products WHERE id = ? FOR UPDATE` locks each product row until the transaction commits or rolls back.
2. If any item lacks stock, returning early triggers `defer tx.Rollback()`—zero partial stock deductions occur.
3. Calling `tx.Commit()` persists all stock updates atomically.

---

## 4. Interface Swapping (Dependency Inversion)

`internal/web/handlers.go` depends only on `domain.ProductStore`, `domain.OrderStore`, and `domain.CartStore`.
- `cmd/shop/main.go` defaults to `-storage=mysql`, injecting `MySQLProductStore`, `MySQLOrderStore`, and `MySQLCartStore`.
- Fast unit tests (`internal/web/handlers_test.go`) or `-storage=memory` inject the in-memory stores without changing a single line of HTTP handler logic.

---

## 5. Running with Docker Compose or Existing `mysql-test`

### Option A: Connect to your existing `mysql-test` container

If `mysql-test` is already running on `localhost:3306` with root password `qwepoiqwe123`:

```bash
go run ./cmd/shop
```

GoShop automatically creates the `goshop` database, runs `migrations/*.sql`, seeds the catalog, and listens on `http://localhost:8080`.

### Option B: Full Docker Compose stack

Run both MySQL and the GoShop web container together:

```bash
docker compose up --build
```

- `mysql` runs `mysql:latest` with `MYSQL_DATABASE=goshop`, persistent volume `mysql_data`, and a `mysqladmin ping` healthcheck.
- `app` waits until `mysql` is healthy, then starts GoShop connected via `root:qwepoiqwe123@tcp(mysql:3306)/goshop?parseTime=true&loc=UTC`.
