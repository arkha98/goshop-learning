package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"goshop/internal/domain"
	"goshop/internal/store"
	"goshop/internal/web"
	"goshop/internal/worker"
)

func newTestHandler(t *testing.T) (http.Handler, *store.OrderMemoryStore) {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	products := store.NewProductMemoryStore()
	orders := store.NewOrderMemoryStore()
	carts := store.NewCartMemoryStore()
	broker := worker.NewEventBroker()

	ctx, cancel := context.WithCancel(context.Background())

	processor := worker.NewOrderProcessor(orders, broker, logger, 20*time.Millisecond)
	processor.Start(ctx, 1)
	t.Cleanup(func() {
		cancel()
		processor.Wait()
	})

	srv, err := web.NewServer(products, orders, carts, processor, broker, logger)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	return srv.Handler(), orders
}

func TestRootAndProductsAPI(t *testing.T) {
	handler, _ := newTestHandler(t)

	// Root endpoint returns API metadata JSON and CORS/Request-ID headers.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("expected application/json content-type, got %q", rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("expected CORS header to echo origin")
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatalf("expected X-Request-ID header from middleware")
	}

	// JSON catalog endpoint should return products + categories.
	apiReq := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	apiRec := httptest.NewRecorder()
	handler.ServeHTTP(apiRec, apiReq)

	if apiRec.Code != http.StatusOK {
		t.Fatalf("GET /api/products status = %d", apiRec.Code)
	}
	var resp struct {
		Products   []domain.Product `json:"products"`
		Categories []string         `json:"categories"`
	}
	if err := json.Unmarshal(apiRec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode /api/products: %v", err)
	}
	if len(resp.Products) == 0 || len(resp.Categories) == 0 {
		t.Fatalf("expected seeded products and categories, got %+v", resp)
	}
}

func TestAPICartAndCheckoutFlow(t *testing.T) {
	handler, orders := newTestHandler(t)

	// 1. Add item to cart.
	addReq := httptest.NewRequest(
		http.MethodPost,
		"/api/cart/items",
		bytes.NewBufferString(`{"product_id":"gopher-mug","quantity":2}`),
	)
	addRec := httptest.NewRecorder()
	handler.ServeHTTP(addRec, addReq)

	if addRec.Code != http.StatusOK {
		t.Fatalf("POST /api/cart/items status = %d, body = %s", addRec.Code, addRec.Body.String())
	}

	cookies := addRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected goshop_session cookie to be set")
	}

	var cart domain.CartView
	if err := json.Unmarshal(addRec.Body.Bytes(), &cart); err != nil {
		t.Fatalf("decode cart view: %v", err)
	}
	if cart.TotalItems != 2 || cart.Subtotal != 3700 {
		t.Fatalf("unexpected cart view: %+v", cart)
	}

	// 2. Checkout using the same session cookie.
	chkReq := httptest.NewRequest(
		http.MethodPost,
		"/api/checkout",
		bytes.NewBufferString(`{"customer_name":"Grace Hopper","email":"grace@example.com"}`),
	)
	for _, c := range cookies {
		chkReq.AddCookie(c)
	}
	chkRec := httptest.NewRecorder()
	handler.ServeHTTP(chkRec, chkReq)

	if chkRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/checkout status = %d, body = %s", chkRec.Code, chkRec.Body.String())
	}

	var order domain.Order
	if err := json.Unmarshal(chkRec.Body.Bytes(), &order); err != nil {
		t.Fatalf("decode checkout order: %v", err)
	}
	if order.Total != 3700 {
		t.Fatalf("order total = %d, want 3700", order.Total)
	}

	// 3. Verify cart is cleared after checkout.
	getCartReq := httptest.NewRequest(http.MethodGet, "/api/cart", nil)
	for _, c := range cookies {
		getCartReq.AddCookie(c)
	}
	getCartRec := httptest.NewRecorder()
	handler.ServeHTTP(getCartRec, getCartReq)

	var emptyCart domain.CartView
	_ = json.Unmarshal(getCartRec.Body.Bytes(), &emptyCart)
	if emptyCart.TotalItems != 0 {
		t.Fatalf("expected empty cart after checkout, got %d items", emptyCart.TotalItems)
	}

	// 4. Verify async order worker confirms the order.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		got, err := orders.Get(context.Background(), order.ID)
		if err == nil && got.Status == domain.StatusConfirmed {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("order %s did not reach Confirmed status in time", order.ID)
}

func TestAPICreateOrderAndAsyncFulfillment(t *testing.T) {
	handler, orders := newTestHandler(t)

	body := `{"customer_name":"Ada Lovelace","email":"ada@example.com","items":[{"product_id":"gopher-mug","quantity":2}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/orders status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var created domain.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode order JSON: %v", err)
	}
	if created.Total != 3700 {
		t.Fatalf("order total = %d, want 3700", created.Total)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		got, err := orders.Get(context.Background(), created.ID)
		if err == nil && got.Status == domain.StatusConfirmed {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("order %s did not reach Confirmed status in time", created.ID)
}

func TestAPICreateOrderOutOfStockReturnsConflict(t *testing.T) {
	handler, _ := newTestHandler(t)

	body := `{"customer_name":"Bob","email":"bob@example.com","items":[{"product_id":"gopher-hoodie","quantity":999}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for insufficient stock, got %d", rec.Code)
	}
}

func TestRecoverMiddlewareHandlesPanics(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	panicHandler := web.RecoverMiddleware(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	rec := httptest.NewRecorder()
	panicHandler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 after panic recovery, got %d", rec.Code)
	}
}
