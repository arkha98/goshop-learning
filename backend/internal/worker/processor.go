package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"goshop/internal/domain"
)

// EventBroker implements domain.EventPublisher using Go channels and a mutex-guarded
// subscriber registry. It demonstrates fan-out pub/sub without external brokers.
type EventBroker struct {
	mu     sync.Mutex
	nextID int
	subs   map[int]chan domain.OrderEvent
}

// NewEventBroker creates a ready-to-use EventBroker.
func NewEventBroker() *EventBroker {
	return &EventBroker{
		subs: make(map[int]chan domain.OrderEvent),
	}
}

// Subscribe registers a listener and returns a receive-only channel plus a cleanup function.
// Callers should always defer the returned unsubscribe function to prevent leaks.
func (b *EventBroker) Subscribe() (<-chan domain.OrderEvent, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()

	id := b.nextID
	b.nextID++

	ch := make(chan domain.OrderEvent, 16)
	b.subs[id] = ch

	unsubscribe := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if sub, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(sub)
		}
	}
	return ch, unsubscribe
}

// Publish broadcasts an event to all subscribers without blocking on slow consumers.
func (b *EventBroker) Publish(event domain.OrderEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, ch := range b.subs {
		select {
		case ch <- event:
		default:
			// Drop if a subscriber buffer is full so one slow client never stalls checkout.
		}
	}
}

// OrderProcessor runs a pool of worker goroutines that transition newly placed orders
// through Pending -> Processing -> Confirmed asynchronously.
type OrderProcessor struct {
	orders    domain.OrderStore
	publisher domain.EventPublisher
	logger    *slog.Logger
	jobs      chan string
	stepDelay time.Duration
	wg        sync.WaitGroup
}

// NewOrderProcessor builds an OrderProcessor with a buffered job queue.
func NewOrderProcessor(orders domain.OrderStore, publisher domain.EventPublisher, logger *slog.Logger, stepDelay time.Duration) *OrderProcessor {
	if logger == nil {
		logger = slog.Default()
	}
	if stepDelay <= 0 {
		stepDelay = 1200 * time.Millisecond
	}
	return &OrderProcessor{
		orders:    orders,
		publisher: publisher,
		logger:    logger,
		jobs:      make(chan string, 64),
		stepDelay: stepDelay,
	}
}

// Start launches numWorkers goroutines. They exit cleanly when ctx is cancelled.
func (p *OrderProcessor) Start(ctx context.Context, numWorkers int) {
	if numWorkers < 1 {
		numWorkers = 1
	}

	for i := 1; i <= numWorkers; i++ {
		p.wg.Add(1)
		go p.runWorker(ctx, i)
	}
}

// Wait blocks until all worker goroutines finish draining or exit.
func (p *OrderProcessor) Wait() {
	p.wg.Wait()
}

// Submit enqueues an order ID for asynchronous fulfillment, honoring ctx cancellation.
func (p *OrderProcessor) Submit(ctx context.Context, orderID string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case p.jobs <- orderID:
		return nil
	}
}

func (p *OrderProcessor) runWorker(ctx context.Context, workerID int) {
	defer p.wg.Done()
	p.logger.Info("order worker started", "worker_id", workerID)

	for {
		select {
		case <-ctx.Done():
			p.logger.Info("order worker stopping", "worker_id", workerID)
			return
		case orderID, ok := <-p.jobs:
			if !ok {
				return
			}
			p.processOrder(ctx, workerID, orderID)
		}
	}
}

func (p *OrderProcessor) processOrder(ctx context.Context, workerID int, orderID string) {
	steps := []struct {
		status domain.OrderStatus
		msg    string
	}{
		{domain.StatusProcessing, "Packing items and verifying payment"},
		{domain.StatusConfirmed, "Order confirmed and ready for dispatch"},
	}

	for _, step := range steps {
		if !sleepWithContext(ctx, p.stepDelay) {
			return
		}

		updated, err := p.orders.UpdateStatus(ctx, orderID, step.status)
		if err != nil {
			p.logger.Error("failed updating order status",
				"worker_id", workerID,
				"order_id", orderID,
				"error", err,
			)
			return
		}

		event := domain.OrderEvent{
			OrderID:   updated.ID,
			Status:    updated.Status,
			Message:   fmt.Sprintf("[worker-%d] %s", workerID, step.msg),
			Timestamp: time.Now().UTC(),
		}
		p.publisher.Publish(event)
		p.logger.Info("order progressed",
			"worker_id", workerID,
			"order_id", updated.ID,
			"status", updated.Status.String(),
		)
	}
}

// sleepWithContext waits for d unless ctx is cancelled first, avoiding timer leaks.
func sleepWithContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
