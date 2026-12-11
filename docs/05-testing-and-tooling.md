# 05 — Testing, Benchmarks, and Go Tooling

Go includes a complete testing, benchmarking, race-detection, formatting, and static-analysis toolchain right in the `go` command.

---

## 1. Table-Driven Tests (`t.Run`)

Look at `TestMoneyFormat` in `internal/domain/models_test.go`:

```go
tests := []struct {
	name  string
	money domain.Money
	want  string
}{
	{name: "zero", money: 0, want: "$0.00"},
	{name: "cents only", money: 99, want: "$0.99"},
	...
}

for _, tc := range tests {
	t.Run(tc.name, func(t *testing.T) {
		if got := tc.money.Format(); got != tc.want {
			t.Fatalf(...)
		}
	})
}
```

- Defining test cases as a slice of structs keeps assertions DRY and readable.
- `t.Run(tc.name, ...)` creates named subtests so you can run a single case with `go test -run TestMoneyFormat/negative ./internal/domain`.
- Naming test packages `package domain_test` (external test package) ensures tests exercise only the **exported public API** of the package.

---

## 2. Testing Concurrency with `-race`

`TestReserveStockConcurrentSafety` in `internal/store/memory_test.go` spawns 10 goroutines racing to buy an item with stock `3`, verifying that exactly 3 succeed and 7 receive `ErrOutOfStock`.

Run Go's built-in **Data Race Detector** to prove there are no unsynchronized memory accesses:

```bash
go test -race ./...
```

Notice also `t.TempDir()` in `TestExportSnapshot`: Go automatically creates a temporary directory and deletes it when the test finishes.

---

## 3. HTTP Testing with `net/http/httptest`

`internal/web/handlers_test.go` tests the real router, middleware, JSON marshaling, and background worker without binding a TCP port:

```go
req := httptest.NewRequest(http.MethodGet, "/", nil)
rec := httptest.NewRecorder()
handler.ServeHTTP(rec, req)
```

`t.Helper()` marks `newTestHandler` as a helper so failure line numbers point to the test case, not the helper. `t.Cleanup(...)` automatically cancels the worker context and waits for goroutines to exit after each test.

---

## 4. Benchmarks (`BenchmarkProductSearch`)

Functions starting with `Benchmark` in `*_test.go` measure performance and allocations:

```bash
go test -bench=. -benchmem ./internal/store
```

---

## 5. Essential Go CLI Commands

| Command | Purpose |
|---|---|
| `gofmt -w .` | Format all `.go` files to the universal Go style |
| `go vet ./...` | Run static analysis for common bugs (shadowed vars, printf mismatches, lock copies) |
| `go test -v -race ./...` | Run all unit & integration tests with race detection |
| `go test -cover ./...` | Print test coverage percentage per package |
| `go build ./cmd/shop` | Compile the binary |
| `go doc goshop/internal/domain.Money` | Read package documentation directly in the terminal |
