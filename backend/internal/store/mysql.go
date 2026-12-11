package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"goshop/internal/domain"
)

// Compile-time checks ensure our MySQL types satisfy every domain interface.
var (
	_ domain.ProductStore = (*MySQLProductStore)(nil)
	_ domain.OrderStore   = (*MySQLOrderStore)(nil)
	_ domain.CartStore    = (*MySQLCartStore)(nil)
)

// OpenMySQL ensures the target database exists (defaulting to "goshop"), opens a
// connection pool, and waits briefly for MySQL to become reachable.
func OpenMySQL(ctx context.Context, dsn string) (*sql.DB, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse mysql dsn: %w", err)
	}
	if cfg.DBName == "" {
		cfg.DBName = "goshop"
	}
	cfg.ParseTime = true
	if cfg.Loc == nil {
		cfg.Loc = time.UTC
	}

	if err := ensureDatabase(ctx, cfg); err != nil {
		return nil, err
	}

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("open mysql pool: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping mysql database %q: %w", cfg.DBName, err)
	}
	return db, nil
}

// ensureDatabase connects without selecting a database first and runs
// CREATE DATABASE IF NOT EXISTS so fresh MySQL containers (like mysql-test) work out of the box.
func ensureDatabase(ctx context.Context, target *mysql.Config) error {
	bootstrapCfg := *target
	dbName := target.DBName
	bootstrapCfg.DBName = ""

	bootDB, err := sql.Open("mysql", bootstrapCfg.FormatDSN())
	if err != nil {
		return fmt.Errorf("open bootstrap mysql connection: %w", err)
	}
	defer bootDB.Close()

	if err := pingWithRetry(ctx, bootDB, 15, time.Second); err != nil {
		return fmt.Errorf("connect to mysql server: %w", err)
	}

	// Sanitize identifier backticks just in case a custom db name was supplied.
	safeName := strings.ReplaceAll(dbName, "`", "")
	createSQL := fmt.Sprintf(
		"CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci",
		safeName,
	)
	if _, err := bootDB.ExecContext(ctx, createSQL); err != nil {
		return fmt.Errorf("create database %q: %w", safeName, err)
	}
	return nil
}

func pingWithRetry(ctx context.Context, db *sql.DB, attempts int, delay time.Duration) error {
	var lastErr error
	for i := range attempts {
		if err := db.PingContext(ctx); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if i == attempts-1 {
			break
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

// RunMigrations executes embedded *.sql files in lexicographical order exactly once,
// recording applied versions in the schema_migrations table.
func RunMigrations(ctx context.Context, db *sql.DB, migrationsFS fs.FS) error {
	const createTracking = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(255) NOT NULL PRIMARY KEY,
			applied_at DATETIME(6) NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

	if _, err := db.ExecContext(ctx, createTracking); err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}

	entries, err := fs.Glob(migrationsFS, "*.sql")
	if err != nil {
		return fmt.Errorf("list migration files: %w", err)
	}
	slices.Sort(entries)

	for _, name := range entries {
		var exists int
		err := db.QueryRowContext(ctx, "SELECT 1 FROM schema_migrations WHERE version = ?", name).Scan(&exists)
		if err == nil {
			continue // Already applied.
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check migration %s: %w", name, err)
		}

		raw, err := fs.ReadFile(migrationsFS, name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		for _, stmt := range splitSQLStatements(string(raw)) {
			if _, err := db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("execute migration %s (%s): %w", name, stmt, err)
			}
		}

		if _, err := db.ExecContext(
			ctx,
			"INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)",
			name,
			time.Now().UTC(),
		); err != nil {
			return fmt.Errorf("record migration %s: %w", name, err)
		}
	}
	return nil
}

func splitSQLStatements(sqlText string) []string {
	parts := strings.Split(sqlText, ";")
	stmts := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			stmts = append(stmts, trimmed)
		}
	}
	return stmts
}

// --- MySQLProductStore ---

type MySQLProductStore struct {
	db *sql.DB
}

func NewMySQLProductStore(db *sql.DB) *MySQLProductStore {
	return &MySQLProductStore{db: db}
}

func (s *MySQLProductStore) Get(ctx context.Context, id string) (domain.Product, error) {
	const q = `
		SELECT id, name, category, description, price_cents, stock, image_emoji, created_at, updated_at
		FROM products
		WHERE id = ?`

	var p domain.Product
	err := s.db.QueryRowContext(ctx, q, id).Scan(
		&p.ID, &p.Name, &p.Category, &p.Description, &p.Price, &p.Stock, &p.ImageEmoji,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Product{}, &domain.NotFoundError{Resource: "product", ID: id}
	}
	if err != nil {
		return domain.Product{}, fmt.Errorf("query product %s: %w", id, err)
	}
	return p, nil
}

func (s *MySQLProductStore) List(ctx context.Context) ([]domain.Product, error) {
	const q = `
		SELECT id, name, category, description, price_cents, stock, image_emoji, created_at, updated_at
		FROM products
		ORDER BY id ASC`
	return s.queryProducts(ctx, q)
}

func (s *MySQLProductStore) Search(ctx context.Context, query, category string) ([]domain.Product, error) {
	var (
		clauses []string
		args    []any
	)

	cat := strings.TrimSpace(category)
	if cat != "" && !strings.EqualFold(cat, "all") {
		clauses = append(clauses, "LOWER(category) = LOWER(?)")
		args = append(args, cat)
	}

	q := strings.TrimSpace(query)
	if q != "" {
		like := "%" + strings.ToLower(q) + "%"
		clauses = append(clauses, "(LOWER(name) LIKE ? OR LOWER(description) LIKE ? OR LOWER(category) LIKE ?)")
		args = append(args, like, like, like)
	}

	sqlStr := `
		SELECT id, name, category, description, price_cents, stock, image_emoji, created_at, updated_at
		FROM products`
	if len(clauses) > 0 {
		sqlStr += " WHERE " + strings.Join(clauses, " AND ")
	}
	sqlStr += " ORDER BY name ASC"

	return s.queryProducts(ctx, sqlStr, args...)
}

func (s *MySQLProductStore) queryProducts(ctx context.Context, sqlStr string, args ...any) ([]domain.Product, error) {
	rows, err := s.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, fmt.Errorf("query products: %w", err)
	}
	defer rows.Close()

	var products []domain.Product
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(
			&p.ID, &p.Name, &p.Category, &p.Description, &p.Price, &p.Stock, &p.ImageEmoji,
			&p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return products, nil
}

func (s *MySQLProductStore) Categories(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT category FROM products ORDER BY category ASC")
	if err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	defer rows.Close()

	var cats []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		cats = append(cats, c)
	}
	return cats, rows.Err()
}

func (s *MySQLProductStore) Save(ctx context.Context, p domain.Product) error {
	if err := p.Validate(); err != nil {
		return err
	}
	now := time.Now().UTC()
	p.Touch(now)

	const q = `
		INSERT INTO products (id, name, category, description, price_cents, stock, image_emoji, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			name = VALUES(name),
			category = VALUES(category),
			description = VALUES(description),
			price_cents = VALUES(price_cents),
			stock = VALUES(stock),
			image_emoji = VALUES(image_emoji),
			updated_at = VALUES(updated_at)`

	_, err := s.db.ExecContext(ctx, q,
		p.ID, p.Name, p.Category, p.Description, p.Price, p.Stock, p.ImageEmoji,
		p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("save product %s: %w", p.ID, err)
	}
	return nil
}

func (s *MySQLProductStore) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM products WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete product %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected deleting product %s: %w", id, err)
	}
	if n == 0 {
		return &domain.NotFoundError{Resource: "product", ID: id}
	}
	return nil
}

// ReserveStock locks product rows using SELECT ... FOR UPDATE inside an ACID transaction
// so concurrent checkouts cannot oversell limited inventory.
func (s *MySQLProductStore) ReserveStock(ctx context.Context, items []domain.CartItem) ([]domain.OrderItem, domain.Money, error) {
	if len(items) == 0 {
		return nil, 0, domain.ErrEmptyCart
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, 0, fmt.Errorf("begin stock transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	orderItems := make([]domain.OrderItem, 0, len(items))
	var total domain.Money
	now := time.Now().UTC()

	for _, ci := range items {
		if ci.Quantity <= 0 {
			return nil, 0, &domain.ValidationError{Field: "quantity", Message: "must be positive"}
		}

		var (
			name  string
			price domain.Money
			stock int
		)
		err := tx.QueryRowContext(
			ctx,
			"SELECT name, price_cents, stock FROM products WHERE id = ? FOR UPDATE",
			ci.ProductID,
		).Scan(&name, &price, &stock)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, 0, &domain.NotFoundError{Resource: "product", ID: ci.ProductID}
		}
		if err != nil {
			return nil, 0, fmt.Errorf("lock product %s: %w", ci.ProductID, err)
		}

		if stock < ci.Quantity {
			return nil, 0, &domain.InsufficientStockError{
				ProductID:   ci.ProductID,
				ProductName: name,
				Requested:   ci.Quantity,
				Available:   stock,
			}
		}

		if _, err := tx.ExecContext(
			ctx,
			"UPDATE products SET stock = stock - ?, updated_at = ? WHERE id = ?",
			ci.Quantity, now, ci.ProductID,
		); err != nil {
			return nil, 0, fmt.Errorf("deduct stock for %s: %w", ci.ProductID, err)
		}

		orderItems = append(orderItems, domain.OrderItem{
			ProductID: ci.ProductID,
			Name:      name,
			UnitPrice: price,
			Quantity:  ci.Quantity,
		})
		total += price.Multiply(ci.Quantity)
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf("commit stock reservation: %w", err)
	}
	return orderItems, total, nil
}

// --- MySQLOrderStore ---

type MySQLOrderStore struct {
	db *sql.DB
}

func NewMySQLOrderStore(db *sql.DB) *MySQLOrderStore {
	return &MySQLOrderStore{db: db}
}

func (s *MySQLOrderStore) Save(ctx context.Context, o domain.Order) error {
	if strings.TrimSpace(o.ID) == "" {
		return &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	now := time.Now().UTC()
	o.Touch(now)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save order tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const upsertOrder = `
		INSERT INTO orders (id, customer_name, email, total_cents, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			customer_name = VALUES(customer_name),
			email = VALUES(email),
			total_cents = VALUES(total_cents),
			status = VALUES(status),
			updated_at = VALUES(updated_at)`

	if _, err := tx.ExecContext(ctx, upsertOrder,
		o.ID, o.CustomerName, o.Email, o.Total, int(o.Status), o.CreatedAt, o.UpdatedAt,
	); err != nil {
		return fmt.Errorf("upsert order %s: %w", o.ID, err)
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM order_items WHERE order_id = ?", o.ID); err != nil {
		return fmt.Errorf("clear items for order %s: %w", o.ID, err)
	}

	const insertItem = `
		INSERT INTO order_items (order_id, product_id, product_name, unit_price_cents, quantity)
		VALUES (?, ?, ?, ?, ?)`

	for _, item := range o.Items {
		if _, err := tx.ExecContext(ctx, insertItem,
			o.ID, item.ProductID, item.Name, item.UnitPrice, item.Quantity,
		); err != nil {
			return fmt.Errorf("insert item %s for order %s: %w", item.ProductID, o.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit order %s: %w", o.ID, err)
	}
	return nil
}

func (s *MySQLOrderStore) Get(ctx context.Context, id string) (domain.Order, error) {
	const q = `
		SELECT id, customer_name, email, total_cents, status, created_at, updated_at
		FROM orders
		WHERE id = ?`

	var (
		o      domain.Order
		status int
	)
	err := s.db.QueryRowContext(ctx, q, id).Scan(
		&o.ID, &o.CustomerName, &o.Email, &o.Total, &status, &o.CreatedAt, &o.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Order{}, &domain.NotFoundError{Resource: "order", ID: id}
	}
	if err != nil {
		return domain.Order{}, fmt.Errorf("query order %s: %w", id, err)
	}
	o.Status = domain.OrderStatus(status)

	items, err := s.loadOrderItems(ctx, o.ID)
	if err != nil {
		return domain.Order{}, err
	}
	o.Items = items
	return o, nil
}

func (s *MySQLOrderStore) List(ctx context.Context) ([]domain.Order, error) {
	return s.listOrders(ctx, "ORDER BY id ASC")
}

func (s *MySQLOrderStore) ListNewest(ctx context.Context) ([]domain.Order, error) {
	return s.listOrders(ctx, "ORDER BY created_at DESC")
}

func (s *MySQLOrderStore) listOrders(ctx context.Context, orderBy string) ([]domain.Order, error) {
	q := `
		SELECT id, customer_name, email, total_cents, status, created_at, updated_at
		FROM orders ` + orderBy

	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	var orders []domain.Order
	for rows.Next() {
		var (
			o      domain.Order
			status int
		)
		if err := rows.Scan(
			&o.ID, &o.CustomerName, &o.Email, &o.Total, &status, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		o.Status = domain.OrderStatus(status)
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate orders: %w", err)
	}

	for i := range orders {
		items, err := s.loadOrderItems(ctx, orders[i].ID)
		if err != nil {
			return nil, err
		}
		orders[i].Items = items
	}
	return orders, nil
}

func (s *MySQLOrderStore) loadOrderItems(ctx context.Context, orderID string) ([]domain.OrderItem, error) {
	const q = `
		SELECT product_id, product_name, unit_price_cents, quantity
		FROM order_items
		WHERE order_id = ?
		ORDER BY id ASC`

	rows, err := s.db.QueryContext(ctx, q, orderID)
	if err != nil {
		return nil, fmt.Errorf("query items for order %s: %w", orderID, err)
	}
	defer rows.Close()

	var items []domain.OrderItem
	for rows.Next() {
		var it domain.OrderItem
		if err := rows.Scan(&it.ProductID, &it.Name, &it.UnitPrice, &it.Quantity); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (s *MySQLOrderStore) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM orders WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete order %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected deleting order %s: %w", id, err)
	}
	if n == 0 {
		return &domain.NotFoundError{Resource: "order", ID: id}
	}
	return nil
}

func (s *MySQLOrderStore) UpdateStatus(ctx context.Context, id string, status domain.OrderStatus) (domain.Order, error) {
	res, err := s.db.ExecContext(
		ctx,
		"UPDATE orders SET status = ?, updated_at = ? WHERE id = ?",
		int(status), time.Now().UTC(), id,
	)
	if err != nil {
		return domain.Order{}, fmt.Errorf("update status for order %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return domain.Order{}, fmt.Errorf("rows affected updating order %s: %w", id, err)
	}
	if n == 0 {
		return domain.Order{}, &domain.NotFoundError{Resource: "order", ID: id}
	}
	return s.Get(ctx, id)
}

// --- MySQLCartStore ---

type MySQLCartStore struct {
	db *sql.DB
}

func NewMySQLCartStore(db *sql.DB) *MySQLCartStore {
	return &MySQLCartStore{db: db}
}

func (c *MySQLCartStore) Add(ctx context.Context, sessionID, productID string, qty int) error {
	if qty <= 0 {
		return &domain.ValidationError{Field: "quantity", Message: "must be positive"}
	}
	const q = `
		INSERT INTO cart_items (session_id, product_id, quantity, updated_at)
		VALUES (?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			quantity = quantity + VALUES(quantity),
			updated_at = VALUES(updated_at)`

	if _, err := c.db.ExecContext(ctx, q, sessionID, productID, qty, time.Now().UTC()); err != nil {
		return fmt.Errorf("add cart item: %w", err)
	}
	return nil
}

func (c *MySQLCartStore) Set(ctx context.Context, sessionID, productID string, qty int) error {
	if qty <= 0 {
		return c.Remove(ctx, sessionID, productID)
	}
	const q = `
		INSERT INTO cart_items (session_id, product_id, quantity, updated_at)
		VALUES (?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			quantity = VALUES(quantity),
			updated_at = VALUES(updated_at)`

	if _, err := c.db.ExecContext(ctx, q, sessionID, productID, qty, time.Now().UTC()); err != nil {
		return fmt.Errorf("set cart item: %w", err)
	}
	return nil
}

func (c *MySQLCartStore) Remove(ctx context.Context, sessionID, productID string) error {
	if _, err := c.db.ExecContext(
		ctx,
		"DELETE FROM cart_items WHERE session_id = ? AND product_id = ?",
		sessionID, productID,
	); err != nil {
		return fmt.Errorf("remove cart item: %w", err)
	}
	return nil
}

func (c *MySQLCartStore) Clear(ctx context.Context, sessionID string) error {
	if _, err := c.db.ExecContext(ctx, "DELETE FROM cart_items WHERE session_id = ?", sessionID); err != nil {
		return fmt.Errorf("clear cart: %w", err)
	}
	return nil
}

func (c *MySQLCartStore) Items(ctx context.Context, sessionID string) ([]domain.CartItem, error) {
	rows, err := c.db.QueryContext(
		ctx,
		"SELECT product_id, quantity FROM cart_items WHERE session_id = ? ORDER BY product_id ASC",
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("query cart items: %w", err)
	}
	defer rows.Close()

	var items []domain.CartItem
	for rows.Next() {
		var ci domain.CartItem
		if err := rows.Scan(&ci.ProductID, &ci.Quantity); err != nil {
			return nil, fmt.Errorf("scan cart item: %w", err)
		}
		items = append(items, ci)
	}
	return items, rows.Err()
}

func (c *MySQLCartStore) TotalCount(ctx context.Context, sessionID string) (int, error) {
	var total int
	err := c.db.QueryRowContext(
		ctx,
		"SELECT COALESCE(SUM(quantity), 0) FROM cart_items WHERE session_id = ?",
		sessionID,
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count cart items: %w", err)
	}
	return total, nil
}
