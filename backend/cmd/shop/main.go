package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"goshop/internal/domain"
	"goshop/internal/store"
	"goshop/internal/web"
	"goshop/internal/worker"
	"goshop/migrations"
)

func main() {
	defaultAddr := envOrDefault("GOSHOP_ADDR", ":8080")
	defaultStorage := envOrDefault("GOSHOP_STORAGE", "mysql")
	defaultDSN := envOrDefault(
		"GOSHOP_DSN",
		"root:qwepoiqwe123@tcp(127.0.0.1:3306)/goshop?parseTime=true&loc=UTC",
	)

	addr := flag.String("addr", defaultAddr, "HTTP listen address (e.g. :8080)")
	storageMode := flag.String("storage", defaultStorage, "storage backend: mysql or memory")
	dsn := flag.String("dsn", defaultDSN, "MySQL DSN (used when -storage=mysql)")
	workers := flag.Int("workers", 2, "number of background order worker goroutines")
	stepDelay := flag.Duration("step-delay", 1500*time.Millisecond, "delay per order fulfillment stage")
	exportDir := flag.String("export-dir", "", "optional directory to export JSON snapshots on shutdown")
	jsonLogs := flag.Bool("json-logs", false, "emit structured JSON logs instead of text")
	flag.Parse()

	logger := newLogger(*jsonLogs)

	// Root context cancels automatically on SIGINT (Ctrl+C) or SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		products domain.ProductStore
		orders   domain.OrderStore
		carts    domain.CartStore
		db       *sql.DB
		healthFn func(context.Context) error
	)

	switch *storageMode {
	case "mysql":
		var err error
		db, err = store.OpenMySQL(ctx, *dsn)
		if err != nil {
			logger.Error("failed to connect to MySQL", "error", err)
			os.Exit(1)
		}
		defer db.Close()

		if err := store.RunMigrations(ctx, db, migrations.FS); err != nil {
			logger.Error("failed to run MySQL migrations", "error", err)
			os.Exit(1)
		}
		logger.Info("MySQL connected and migrations applied", "database", "goshop")

		products = store.NewMySQLProductStore(db)
		orders = store.NewMySQLOrderStore(db)
		carts = store.NewMySQLCartStore(db)
		healthFn = db.PingContext
	case "memory":
		products = store.NewProductMemoryStore()
		orders = store.NewOrderMemoryStore()
		carts = store.NewCartMemoryStore()
		logger.Info("using in-memory storage backend")
	default:
		logger.Error("unsupported storage backend", "storage", *storageMode)
		os.Exit(1)
	}

	broker := worker.NewEventBroker()
	processor := worker.NewOrderProcessor(orders, broker, logger, *stepDelay)
	processor.Start(ctx, *workers)

	webServer, err := web.NewServer(products, orders, carts, processor, broker, logger)
	if err != nil {
		logger.Error("failed to initialize web server", "error", err)
		os.Exit(1)
	}
	if healthFn != nil {
		webServer.SetHealthCheck(healthFn)
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           webServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("GoShop server listening", "addr", "http://localhost"+*addr, "storage", *storageMode)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			logger.Error("http server crashed", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining server...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful http shutdown failed", "error", err)
	}

	processor.Wait()

	if *exportDir != "" {
		if err := store.ExportSnapshot(shutdownCtx, *exportDir, products, orders); err != nil {
			logger.Error("failed to export snapshot", "dir", *exportDir, "error", err)
		} else {
			logger.Info("exported JSON snapshot", "dir", *exportDir)
		}
	}

	logger.Info("GoShop stopped cleanly")
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func newLogger(useJSON bool) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if useJSON {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
