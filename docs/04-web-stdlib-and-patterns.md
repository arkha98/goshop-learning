# 04 — Standard Library Web Patterns

Go's `net/http` package is production-grade out of the box—you don't need a third-party router or web framework to build clean web apps and APIs.

---

## 1. Go 1.22+ `http.ServeMux` Routing

In `internal/web/handlers.go`, `Server.Handler()` uses Go 1.22's enhanced routing patterns:

- **`GET /{$}`**: The `{$}` anchor matches *only* the exact root path `/` (otherwise `/` in `ServeMux` acts as a catch-all prefix).
- **`GET /products/{id}`**: Matches the HTTP method and extracts `{id}` with `r.PathValue("id")`.
- **`POST /api/orders`**: Automatically rejects wrong methods (e.g., `DELETE /api/orders` returns `405 Method Not Allowed`).

---

## 2. Middleware Chaining & `defer` / `recover()`

In `internal/web/middleware.go`, middleware is simply a function that wraps an `http.Handler`:

```go
type Middleware func(http.Handler) http.Handler
```

We chain three middlewares around the router:
1. **`RecoverMiddleware`**: Uses `defer` + `recover()` to catch unexpected panics in any handler, log the stack trace (`debug.Stack()`), and return `500 Internal Server Error` instead of crashing the entire server process.
2. **`RequestIDMiddleware`**: Generates a random hex trace ID via `crypto/rand` and injects it into `r.Context()` and the `X-Request-ID` header.
3. **`LoggingMiddleware`**: Wraps `http.ResponseWriter` in a `statusRecorder` struct (which also implements `http.Flusher` so SSE streaming still works!) to log method, path, HTTP status, and latency via `log/slog`.

---

## 3. `embed.FS` & `html/template`

In `internal/web/assets.go`:

```go
//go:embed templates/*.html static/*
var EmbeddedAssets embed.FS
```

The `//go:embed` compiler directive packs all HTML templates and CSS directly into the compiled Go binary! You can move the single `goshop` executable anywhere and run it without copying a `templates/` folder alongside it.

In `NewServer`:
- Each page template (`home.html`, `product.html`, `cart.html`, `orders.html`) is parsed together with `templates/layout.html` once at startup.
- Custom template helpers (`formatMoney`, `formatTime`, `statusClass`) are registered via `template.FuncMap`.
- `html/template` automatically escapes dynamic values based on HTML/URL/JS context, preventing XSS by default.

---

## 4. `encoding/json` & Request Safety

In `handleAPICreateOrder`:
- `http.MaxBytesReader(w, r.Body, 1<<20)` caps incoming JSON bodies at 1 MiB to protect memory.
- `dec := json.NewDecoder(r.Body)` with `dec.DisallowUnknownFields()` rejects unexpected JSON keys cleanly.

---

## 5. Server-Sent Events (SSE)

`handleSSEEvents` (`GET /events`) streams live order status updates over plain HTTP without WebSockets:
- Sets `Content-Type: text/event-stream`.
- Subscribes to `EventBroker` and forwards `OrderEvent`s formatted as `event: order\ndata: {...}\n\n`.
- Calls `flusher.Flush()` after each event and sends periodic `: ping` heartbeats using `time.NewTicker` (with `defer heartbeat.Stop()`).

---

## 6. `flag` & `log/slog`

In `cmd/shop/main.go`:
- `flag.String`, `flag.Int`, `flag.Duration`, and `flag.Bool` provide standard CLI configuration (`-addr`, `-workers`, `-step-delay`, `-export-dir`, `-json-logs`).
- `log/slog` (introduced in Go 1.21) provides zero-dependency structured key-value logging in both human-readable text and machine-parseable JSON formats.
