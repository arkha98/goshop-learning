# 03 — Concurrency, Synchronization, and Context

Go is famous for lightweight concurrency ("Don't communicate by sharing memory; share memory by communicating") alongside classic synchronization primitives when shared state is genuinely needed. GoShop demonstrates both.

---

## 1. Goroutines, Channels, and `select`

Look at `internal/worker/processor.go`:

```go
func (p *OrderProcessor) Start(ctx context.Context, numWorkers int) {
	for i := 1; i <= numWorkers; i++ {
		p.wg.Add(1)
		go p.runWorker(ctx, i)
	}
}
```

- `go p.runWorker(ctx, i)` starts a goroutine (a lightweight user-space thread managed by Go's runtime scheduler).
- `jobs chan string` is a **buffered channel** (`make(chan string, 64)`). Checkout submits an order ID without waiting for fulfillment to finish.
- Inside `runWorker`, `select` waits on multiple channel operations simultaneously:
  ```go
  select {
  case <-ctx.Done():
      return
  case orderID, ok := <-p.jobs:
      if !ok {
          return
      }
      p.processOrder(ctx, workerID, orderID)
  }
  ```

### Fan-Out Pub/Sub with Non-Blocking `select`

`EventBroker` (`internal/worker/processor.go`) broadcasts `OrderEvent`s to every browser connected to `/events`:

```go
select {
case ch <- event:
default:
}
```

Including a `default:` branch makes the channel send **non-blocking**: if a browser tab slows down or its buffer fills up, `Publish` drops that event for that slow subscriber instead of stalling the whole order pipeline.

---

## 2. Shared-State Synchronization (`sync` & `sync/atomic`)

When multiple HTTP requests access maps concurrently, Go's map type is **not** thread-safe (concurrent reads + writes cause a fatal runtime panic). GoShop shows the right `sync` tool for each job:

1. **`sync.RWMutex`** (`internal/store/memory.go`):
   - `RLock()` / `RUnlock()` in `Get`, `List`, `Search` allows many concurrent readers.
   - `Lock()` / `Unlock()` in `Save`, `Delete`, `ReserveStock` guarantees exclusive write access.
   - `ReserveStock` holds one write lock across **check + deduct** so two concurrent buyers can never oversell the last item in stock (proven by `TestReserveStockConcurrentSafety` with `-race`).
2. **`sync.Once`** (`ProductMemoryStore.SeedDefaults`):
   - Guarantees catalog seeding executes **at most once**, even if called concurrently.
3. **`sync.WaitGroup`** (`OrderProcessor` & `ExportSnapshot`):
   - Tracks active goroutines (`wg.Add`, `defer wg.Done()`) and blocks via `wg.Wait()` until all workers finish.
4. **`atomic.Uint64`** (`Server.orderSeq` in `internal/web/handlers.go`):
   - Lock-free atomic counter for generating sequential order IDs (`ORD-0001`, `ORD-0002`, ...).

---

## 3. `context.Context` & Graceful Shutdown

`context.Context` carries deadlines, cancellation signals, and request-scoped values across API boundaries:

1. **Request-scoped cancellation**: In `handleSSEEvents`, `<-r.Context().Done()` fires immediately when the user closes their browser tab, allowing the handler to `defer unsubscribe()` and exit cleanly.
2. **Request-scoped values**: `RequestIDMiddleware` (`internal/web/middleware.go`) uses an unexported `contextKey` type with `context.WithValue` so every log line can correlate back to the same HTTP request.
3. **Graceful server shutdown** (`cmd/shop/main.go`):
   - `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` cancels the root context when you press `Ctrl+C`.
   - `httpServer.Shutdown(shutdownCtx)` stops accepting new connections and waits up to 10 seconds (`context.WithTimeout`) for active requests to finish.
   - `processor.Wait()` ensures background worker goroutines exit before `main()` returns.
