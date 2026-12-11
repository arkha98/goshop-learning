package store_test

import (
	"context"
	"io/fs"
	"os"
	"testing"
	"time"

	"goshop/internal/domain"
	"goshop/internal/store"
	"goshop/migrations"
)

func TestEmbeddedMigrationsPresent(t *testing.T) {
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatalf("glob embedded migrations: %v", err)
	}
	if len(files) < 2 {
		t.Fatalf("expected at least 2 SQL migration files, got %v", files)
	}
}

// TestMySQLIntegration verifies OpenMySQL, RunMigrations, and CRUD/stock reservation
// when GOSHOP_TEST_DSN is set (e.g. root:qwepoiqwe123@tcp(127.0.0.1:3306)/goshop).
func TestMySQLIntegration(t *testing.T) {
	dsn := os.Getenv("GOSHOP_TEST_DSN")
	if dsn == "" {
		t.Skip("set GOSHOP_TEST_DSN to run live MySQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := store.OpenMySQL(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenMySQL failed: %v", err)
	}
	defer db.Close()

	if err := store.RunMigrations(ctx, db, migrations.FS); err != nil {
		t.Fatalf("RunMigrations failed: %v", err)
	}

	products := store.NewMySQLProductStore(db)
	list, err := products.List(ctx)
	if err != nil {
		t.Fatalf("List products failed: %v", err)
	}
	if len(list) == 0 {
		t.Fatalf("expected seeded products after migration")
	}

	carts := store.NewMySQLCartStore(db)
	sessionID := "test-session-" + time.Now().Format("150405.000")
	if err := carts.Add(ctx, sessionID, list[0].ID, 2); err != nil {
		t.Fatalf("cart Add failed: %v", err)
	}
	t.Cleanup(func() { _ = carts.Clear(context.Background(), sessionID) })

	count, err := carts.TotalCount(ctx, sessionID)
	if err != nil || count != 2 {
		t.Fatalf("TotalCount = %d, err = %v; want 2", count, err)
	}

	orders := store.NewMySQLOrderStore(db)
	order := domain.Order{
		ID:           "TEST-ORD-" + time.Now().Format("150405"),
		CustomerName: "Test Gopher",
		Email:        "test@example.com",
		Items: []domain.OrderItem{{
			ProductID: list[0].ID,
			Name:      list[0].Name,
			UnitPrice: list[0].Price,
			Quantity:  1,
		}},
		Total:  list[0].Price,
		Status: domain.StatusPending,
	}
	if err := orders.Save(ctx, order); err != nil {
		t.Fatalf("Save order failed: %v", err)
	}
	t.Cleanup(func() { _ = orders.Delete(context.Background(), order.ID) })

	got, err := orders.Get(ctx, order.ID)
	if err != nil {
		t.Fatalf("Get order failed: %v", err)
	}
	if got.CustomerName != order.CustomerName || len(got.Items) != 1 {
		t.Fatalf("unexpected order loaded from MySQL: %+v", got)
	}
}
