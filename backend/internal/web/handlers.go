package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"goshop/internal/domain"
	"goshop/internal/worker"
)

const sessionCookieName = "goshop_session"

// Server bundles all HTTP dependencies cleanly via interfaces (dependency inversion).
type Server struct {
	products  domain.ProductStore
	orders    domain.OrderStore
	carts     domain.CartStore
	processor *worker.OrderProcessor
	broker    *worker.EventBroker
	logger    *slog.Logger
	orderSeq  atomic.Uint64
	healthFn  func(context.Context) error
}

// NewServer constructs the API web server.
func NewServer(
	products domain.ProductStore,
	orders domain.OrderStore,
	carts domain.CartStore,
	processor *worker.OrderProcessor,
	broker *worker.EventBroker,
	logger *slog.Logger,
) (*Server, error) {
	if logger == nil {
		logger = slog.Default()
	}

	return &Server{
		products:  products,
		orders:    orders,
		carts:     carts,
		processor: processor,
		broker:    broker,
		logger:    logger,
	}, nil
}

// SetHealthCheck attaches an optional readiness probe (e.g. db.PingContext) to /healthz.
func (s *Server) SetHealthCheck(fn func(context.Context) error) {
	s.healthFn = fn
}

// Handler builds the Go 1.22+ ServeMux with JSON APIs, SSE, and React SPA fallback routing.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Catalog REST API
	mux.HandleFunc("GET /api/products", s.handleAPIProducts)
	mux.HandleFunc("GET /api/products/{id}", s.handleAPIProductByID)

	// Session Cart REST API (persisted via cookie session in MySQL or Memory)
	mux.HandleFunc("GET /api/cart", s.handleAPIGetCart)
	mux.HandleFunc("POST /api/cart/items", s.handleAPIAddCartItem)
	mux.HandleFunc("PATCH /api/cart/items/{id}", s.handleAPIUpdateCartItem)
	mux.HandleFunc("DELETE /api/cart/items/{id}", s.handleAPIRemoveCartItem)

	// Checkout & Orders REST API
	mux.HandleFunc("POST /api/checkout", s.handleAPICheckout)
	mux.HandleFunc("GET /api/orders", s.handleAPIOrders)
	mux.HandleFunc("POST /api/orders", s.handleAPICreateOrder)
	mux.HandleFunc("GET /api/orders/{id}", s.handleAPIOrderByID)

	// Server-Sent Events (SSE) live stream + health & API root
	mux.HandleFunc("GET /events", s.handleSSEEvents)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /{$}", s.handleAPIRoot)

	return Chain(
		mux,
		RecoverMiddleware(s.logger),
		CORSMiddleware,
		RequestIDMiddleware,
		LoggingMiddleware(s.logger),
	)
}

func (s *Server) handleAPIRoot(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "goshop-backend",
		"status":  "ok",
		"endpoints": []string{
			"GET /healthz",
			"GET /api/products",
			"GET /api/products/{id}",
			"GET /api/cart",
			"POST /api/cart/items",
			"PATCH /api/cart/items/{id}",
			"DELETE /api/cart/items/{id}",
			"POST /api/checkout",
			"GET /api/orders",
			"POST /api/orders",
			"GET /api/orders/{id}",
			"GET /events",
		},
	})
}

// --- Catalog JSON API ---

func (s *Server) handleAPIProducts(w http.ResponseWriter, r *http.Request) {
	products, err := s.products.Search(
		r.Context(),
		r.URL.Query().Get("q"),
		r.URL.Query().Get("category"),
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	categories, err := s.products.Categories(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if products == nil {
		products = []domain.Product{}
	}
	if categories == nil {
		categories = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"products":   products,
		"categories": categories,
	})
}

func (s *Server) handleAPIProductByID(w http.ResponseWriter, r *http.Request) {
	prod, err := s.products.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.handleDomainErrorJSON(w, err)
		return
	}
	writeJSON(w, http.StatusOK, prod)
}

// --- Cart JSON API ---

func (s *Server) handleAPIGetCart(w http.ResponseWriter, r *http.Request) {
	sessionID := s.ensureSession(w, r)
	view, err := s.buildCartView(r.Context(), sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type addCartItemRequest struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

func (s *Server) handleAPIAddCartItem(w http.ResponseWriter, r *http.Request) {
	sessionID := s.ensureSession(w, r)

	var req addCartItemRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	if req.Quantity <= 0 {
		req.Quantity = 1
	}

	prod, err := s.products.Get(r.Context(), req.ProductID)
	if err != nil {
		s.handleDomainErrorJSON(w, err)
		return
	}

	// Check current cart quantity + requested quantity against available stock.
	existingItems, err := s.carts.Items(r.Context(), sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	currentQty := 0
	for _, ci := range existingItems {
		if ci.ProductID == req.ProductID {
			currentQty = ci.Quantity
			break
		}
	}
	if prod.Stock < currentQty+req.Quantity {
		s.handleDomainErrorJSON(w, &domain.InsufficientStockError{
			ProductID:   prod.ID,
			ProductName: prod.Name,
			Requested:   currentQty + req.Quantity,
			Available:   prod.Stock,
		})
		return
	}

	if err := s.carts.Add(r.Context(), sessionID, req.ProductID, req.Quantity); err != nil {
		s.handleDomainErrorJSON(w, err)
		return
	}

	view, err := s.buildCartView(r.Context(), sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type updateCartItemRequest struct {
	Quantity int `json:"quantity"`
}

func (s *Server) handleAPIUpdateCartItem(w http.ResponseWriter, r *http.Request) {
	sessionID := s.ensureSession(w, r)
	productID := r.PathValue("id")

	var req updateCartItemRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}

	if req.Quantity > 0 {
		prod, err := s.products.Get(r.Context(), productID)
		if err != nil {
			s.handleDomainErrorJSON(w, err)
			return
		}
		if prod.Stock < req.Quantity {
			s.handleDomainErrorJSON(w, &domain.InsufficientStockError{
				ProductID:   prod.ID,
				ProductName: prod.Name,
				Requested:   req.Quantity,
				Available:   prod.Stock,
			})
			return
		}
	}

	if err := s.carts.Set(r.Context(), sessionID, productID, req.Quantity); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	view, err := s.buildCartView(r.Context(), sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAPIRemoveCartItem(w http.ResponseWriter, r *http.Request) {
	sessionID := s.ensureSession(w, r)
	if err := s.carts.Remove(r.Context(), sessionID, r.PathValue("id")); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	view, err := s.buildCartView(r.Context(), sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// --- Checkout & Orders JSON API ---

type checkoutRequest struct {
	CustomerName string `json:"customer_name"`
	Email        string `json:"email"`
}

func (s *Server) handleAPICheckout(w http.ResponseWriter, r *http.Request) {
	sessionID := s.ensureSession(w, r)

	var req checkoutRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}

	items, err := s.carts.Items(r.Context(), sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	order, err := s.placeOrder(r.Context(), req.CustomerName, req.Email, items)
	if err != nil {
		s.handleDomainErrorJSON(w, err)
		return
	}

	if err := s.carts.Clear(r.Context(), sessionID); err != nil {
		s.logger.Warn("failed clearing cart after checkout", "session_id", sessionID, "error", err)
	}

	writeJSON(w, http.StatusCreated, order)
}

func (s *Server) handleAPIOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := s.orders.ListNewest(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if orders == nil {
		orders = []domain.Order{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": orders})
}

func (s *Server) handleAPIOrderByID(w http.ResponseWriter, r *http.Request) {
	order, err := s.orders.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.handleDomainErrorJSON(w, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

type createOrderRequest struct {
	CustomerName string            `json:"customer_name"`
	Email        string            `json:"email"`
	Items        []domain.CartItem `json:"items"`
}

func (s *Server) handleAPICreateOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}

	order, err := s.placeOrder(r.Context(), req.CustomerName, req.Email, req.Items)
	if err != nil {
		s.handleDomainErrorJSON(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, order)
}

// --- Real-Time SSE & Health Handlers ---

// handleSSEEvents streams live OrderEvents to connected browsers via Server-Sent Events.
func (s *Server) handleSSEEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	events, unsubscribe := s.broker.Subscribe()
	defer unsubscribe()

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case evt, ok := <-events:
			if !ok {
				return
			}
			payload, err := json.Marshal(evt)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: order\ndata: %s\n\n", payload)
			flusher.Flush()
		}
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if s.healthFn != nil {
		if err := s.healthFn(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status": "unhealthy",
				"error":  err.Error(),
				"time":   time.Now().UTC().Format(time.RFC3339),
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

// --- Shared Business & Helper Methods ---

func (s *Server) placeOrder(ctx context.Context, customerName, email string, items []domain.CartItem) (domain.Order, error) {
	customerName = strings.TrimSpace(customerName)
	email = strings.TrimSpace(email)
	if customerName == "" {
		return domain.Order{}, &domain.ValidationError{Field: "customer_name", Message: "is required"}
	}
	if !strings.Contains(email, "@") {
		return domain.Order{}, &domain.ValidationError{Field: "email", Message: "must be a valid email address"}
	}

	orderItems, total, err := s.products.ReserveStock(ctx, items)
	if err != nil {
		return domain.Order{}, err
	}

	seq := s.orderSeq.Add(1)
	now := time.Now().UTC()
	order := domain.Order{
		ID:           fmt.Sprintf("ORD-%s-%04d", strings.ToUpper(randomHex(2)), seq),
		CustomerName: customerName,
		Email:        email,
		Items:        orderItems,
		Total:        total,
		Status:       domain.StatusPending,
	}
	order.Touch(now)

	if err := s.orders.Save(ctx, order); err != nil {
		return domain.Order{}, fmt.Errorf("save order: %w", err)
	}

	if s.broker != nil {
		s.broker.Publish(domain.OrderEvent{
			OrderID:   order.ID,
			Status:    order.Status,
			Message:   "Order received and queued for fulfillment",
			Timestamp: now,
		})
	}

	if s.processor != nil {
		if err := s.processor.Submit(ctx, order.ID); err != nil {
			s.logger.Warn("failed to enqueue order worker job", "order_id", order.ID, "error", err)
		}
	}

	return order, nil
}

func (s *Server) buildCartView(ctx context.Context, sessionID string) (domain.CartView, error) {
	cartItems, err := s.carts.Items(ctx, sessionID)
	if err != nil {
		return domain.CartView{}, err
	}
	view := domain.CartView{
		Items: make([]domain.CartLineView, 0, len(cartItems)),
	}

	for _, ci := range cartItems {
		prod, err := s.products.Get(ctx, ci.ProductID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				_ = s.carts.Remove(ctx, sessionID, ci.ProductID)
				continue
			}
			return domain.CartView{}, err
		}
		lineTotal := prod.Price.Multiply(ci.Quantity)
		view.Items = append(view.Items, domain.CartLineView{
			Product:   prod,
			Quantity:  ci.Quantity,
			LineTotal: lineTotal,
		})
		view.TotalItems += ci.Quantity
		view.Subtotal += lineTotal
	}
	return view, nil
}

func (s *Server) ensureSession(w http.ResponseWriter, r *http.Request) string {
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	id := randomHex(12)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return id
}

func (s *Server) handleDomainErrorJSON(w http.ResponseWriter, err error) {
	var stockErr *domain.InsufficientStockError
	var valErr *domain.ValidationError

	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.As(err, &stockErr):
		writeJSONErrorWithExtra(w, http.StatusConflict, stockErr.Error(), map[string]any{
			"product":   stockErr.ProductID,
			"requested": stockErr.Requested,
			"available": stockErr.Available,
		})
	case errors.As(err, &valErr):
		writeJSONErrorWithExtra(w, http.StatusBadRequest, valErr.Error(), map[string]any{
			"field": valErr.Field,
		})
	case errors.Is(err, domain.ErrEmptyCart):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	}
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSONErrorWithExtra(w http.ResponseWriter, status int, msg string, extra map[string]any) {
	payload := map[string]any{"error": msg}
	for k, v := range extra {
		payload[k] = v
	}
	writeJSON(w, status, payload)
}
