package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"goshop/internal/domain"
	"goshop/internal/store"
)

func TestReserveStockConcurrentSafety(t *testing.T) {
	ctx := context.Background()
	products := store.NewProductMemoryStore()

	// Seed a limited-edition item with stock = 3.
	err := products.Save(ctx, domain.Product{
		ID:       "limited-gopher",
		Name:     "Limited Gopher",
		Category: "Collectibles",
		Price:    1000,
		Stock:    3,
	})
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	const buyers = 10
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		succeeded int
		outStock  int
	)

	// Launch 10 concurrent goroutines each trying to buy 1 unit.
	// Run with `go test -race ./...` to verify zero data races.
	for range buyers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := products.ReserveStock(ctx, []domain.CartItem{
				{ProductID: "limited-gopher", Quantity: 1},
			})

			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, domain.ErrOutOfStock):
				outStock++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()

	if succeeded != 3 {
		t.Fatalf("succeeded = %d, want 3", succeeded)
	}
	if outStock != 7 {
		t.Fatalf("outStock = %d, want 7", outStock)
	}
}

func TestExportSnapshot(t *testing.T) {
	ctx := context.Background()
	products := store.NewProductMemoryStore()
	orders := store.NewOrderMemoryStore()
	dir := t.TempDir()

	if err := store.ExportSnapshot(ctx, dir, products, orders); err != nil {
		t.Fatalf("ExportSnapshot failed: %v", err)
	}

	for _, name := range []string{"products.json", "orders.json"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("missing exported file %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("exported file %s is empty", name)
		}
	}
}

func BenchmarkProductSearch(b *testing.B) {
	ctx := context.Background()
	products := store.NewProductMemoryStore()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := products.Search(ctx, "gopher", "all"); err != nil {
			b.Fatal(err)
		}
	}
}
