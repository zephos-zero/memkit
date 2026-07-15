---
name: data-consistency
description: "Keeping data consistent across services: consistency models, saga, 2PC, outbox, CDC, conflict resolution, plus a selection guide. Use when a workflow spans multiple services or databases and one transaction cannot cover it. Not relevant to single-database apps."
phase: [design]
category: architecture/distributed-systems
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Data Consistency Patterns

## Overview

In distributed systems, maintaining data consistency across services is challenging.
Different consistency models offer trade-offs between availability, performance,
and correctness.

## Consistency Models

```
┌─────────────────────────────────────────────────────────────┐
│              CONSISTENCY SPECTRUM                           │
│                                                             │
│  Strong ◄──────────────────────────────────────► Eventual   │
│                                                             │
│  • Linearizable    • Causal      • Read-your-   • Eventual  │
│  • Sequential      • Session     writes                     │
│                                                             │
│  ◄─── Consistency                    Availability ───►      │
│  ◄─── Latency                        Performance ───►       │
└─────────────────────────────────────────────────────────────┘
```

## Saga Pattern

### Choreography-Based Saga

```go
// Each service listens for events and publishes results — no central coordinator.

// Order service
type OrderService struct {
	bus    EventBus
	orders OrderRepository
}

func NewOrderService(bus EventBus, orders OrderRepository) *OrderService {
	s := &OrderService{bus: bus, orders: orders}
	bus.Subscribe("payment.completed", handlerFunc(s.handlePaymentCompleted))
	bus.Subscribe("payment.failed", handlerFunc(s.handlePaymentFailed))
	bus.Subscribe("inventory.reserved", handlerFunc(s.handleInventoryReserved))
	bus.Subscribe("inventory.failed", handlerFunc(s.handleInventoryFailed))
	return s
}

func (s *OrderService) CreateOrder(ctx context.Context, data CreateOrderData) (*Order, error) {
	order, err := s.orders.Create(ctx, data, "pending")
	if err != nil {
		return nil, err
	}
	// Start the saga by publishing an event
	if err := s.bus.Publish(ctx, OrderCreatedEvent{OrderID: order.ID, Items: data.Items, Total: data.Total}); err != nil {
		return nil, err
	}
	return order, nil
}

func (s *OrderService) handlePaymentCompleted(ctx context.Context, event Event) error {
	return s.orders.UpdateStatus(ctx, event.(PaymentCompletedEvent).OrderID, "payment_completed")
}

func (s *OrderService) handlePaymentFailed(ctx context.Context, event Event) error {
	e := event.(PaymentFailedEvent)
	if err := s.orders.UpdateStatus(ctx, e.OrderID, "payment_failed"); err != nil {
		return err
	}
	return s.cancelOrder(ctx, e.OrderID) // compensating action
}

func (s *OrderService) handleInventoryReserved(ctx context.Context, event Event) error {
	return s.orders.UpdateStatus(ctx, event.(InventoryReservedEvent).OrderID, "confirmed")
}

func (s *OrderService) handleInventoryFailed(ctx context.Context, event Event) error {
	e := event.(InventoryFailedEvent)
	// Compensating action: refund the payment
	if err := s.bus.Publish(ctx, RefundRequestedEvent{OrderID: e.OrderID}); err != nil {
		return err
	}
	return s.orders.UpdateStatus(ctx, e.OrderID, "cancelled")
}

// Payment service
type PaymentService struct {
	bus EventBus
}

func NewPaymentService(bus EventBus) *PaymentService {
	s := &PaymentService{bus: bus}
	bus.Subscribe("order.created", handlerFunc(s.handleOrderCreated))
	bus.Subscribe("refund.requested", handlerFunc(s.handleRefundRequested))
	return s
}

func (s *PaymentService) handleOrderCreated(ctx context.Context, event Event) error {
	e := event.(OrderCreatedEvent)
	payment, err := s.processPayment(ctx, e.OrderID, e.Total)
	if err != nil {
		return s.bus.Publish(ctx, PaymentFailedEvent{OrderID: e.OrderID, Reason: err.Error()})
	}
	return s.bus.Publish(ctx, PaymentCompletedEvent{OrderID: e.OrderID, PaymentID: payment.ID})
}

func (s *PaymentService) handleRefundRequested(ctx context.Context, event Event) error {
	return s.processRefund(ctx, event.(RefundRequestedEvent).OrderID)
}
```

### Orchestration-Based Saga

```go
// A central coordinator manages the workflow.
type SagaStep[T any] struct {
	Name       string
	Execute    func(ctx context.Context, sc *T) error
	Compensate func(ctx context.Context, sc *T) error
}

type SagaOrchestrator[T any] struct {
	steps []SagaStep[T]
}

func (o *SagaOrchestrator[T]) AddStep(step SagaStep[T]) *SagaOrchestrator[T] {
	o.steps = append(o.steps, step)
	return o
}

func (o *SagaOrchestrator[T]) Execute(ctx context.Context, sc *T) error {
	var executed []SagaStep[T]
	for _, step := range o.steps {
		if err := step.Execute(ctx, sc); err != nil {
			o.compensate(ctx, sc, executed)
			return &SagaExecutionError{Step: step.Name, Err: err}
		}
		executed = append(executed, step)
	}
	return nil
}

func (o *SagaOrchestrator[T]) compensate(ctx context.Context, sc *T, executed []SagaStep[T]) {
	// Compensate in reverse order
	for i := len(executed) - 1; i >= 0; i-- {
		if err := executed[i].Compensate(ctx, sc); err != nil {
			log.Printf("compensation failed for %s: %v", executed[i].Name, err)
		}
	}
}

// Order-placement saga
type OrderSagaContext struct {
	OrderID       string
	CustomerID    string
	Items         []OrderItem
	Total         int64
	PaymentID     string
	ReservationID string
	ShipmentID    string
}

orderSaga := (&SagaOrchestrator[OrderSagaContext]{}).
	AddStep(SagaStep[OrderSagaContext]{
		Name: "CreateOrder",
		Execute: func(ctx context.Context, sc *OrderSagaContext) error {
			id, err := orderService.Create(ctx, *sc)
			sc.OrderID = id
			return err
		},
		Compensate: func(ctx context.Context, sc *OrderSagaContext) error {
			return orderService.Cancel(ctx, sc.OrderID)
		},
	}).
	AddStep(SagaStep[OrderSagaContext]{
		Name: "ProcessPayment",
		Execute: func(ctx context.Context, sc *OrderSagaContext) error {
			id, err := paymentService.Charge(ctx, sc.CustomerID, sc.Total)
			sc.PaymentID = id
			return err
		},
		Compensate: func(ctx context.Context, sc *OrderSagaContext) error {
			if sc.PaymentID != "" {
				return paymentService.Refund(ctx, sc.PaymentID)
			}
			return nil
		},
	}).
	AddStep(SagaStep[OrderSagaContext]{
		Name: "ReserveInventory",
		Execute: func(ctx context.Context, sc *OrderSagaContext) error {
			id, err := inventoryService.Reserve(ctx, sc.Items)
			sc.ReservationID = id
			return err
		},
		Compensate: func(ctx context.Context, sc *OrderSagaContext) error {
			if sc.ReservationID != "" {
				return inventoryService.Release(ctx, sc.ReservationID)
			}
			return nil
		},
	})

// Usage
sc := &OrderSagaContext{CustomerID: "cust-123", Items: orderItems, Total: 9999}
if err := orderSaga.Execute(ctx, sc); err != nil {
	// Saga failed and compensated
	log.Printf("order saga failed: %v", err)
}
```

## Two-Phase Commit (2PC)

```go
// Distributed transaction coordinator
type TransactionParticipant interface {
	Prepare(ctx context.Context, txID string) (bool, error)
	Commit(ctx context.Context, txID string) error
	Rollback(ctx context.Context, txID string) error
}

type TwoPhaseCommitCoordinator struct {
	participants []TransactionParticipant
}

func (c *TwoPhaseCommitCoordinator) AddParticipant(p TransactionParticipant) {
	c.participants = append(c.participants, p)
}

func (c *TwoPhaseCommitCoordinator) Execute(ctx context.Context, txID string) error {
	prepared, ready := c.preparePhase(ctx, txID)
	if ready {
		return c.commitPhase(ctx, txID, prepared)
	}
	c.rollbackPhase(ctx, txID, prepared)
	return &TransactionAbortedError{TxID: txID}
}

func (c *TwoPhaseCommitCoordinator) preparePhase(ctx context.Context, txID string) ([]TransactionParticipant, bool) {
	var prepared []TransactionParticipant
	for _, p := range c.participants {
		ready, err := p.Prepare(ctx, txID)
		if err != nil || !ready {
			return prepared, false
		}
		prepared = append(prepared, p)
	}
	return prepared, true
}

func (c *TwoPhaseCommitCoordinator) commitPhase(ctx context.Context, txID string, prepared []TransactionParticipant) error {
	for _, p := range prepared {
		if err := p.Commit(ctx, txID); err != nil {
			return err
		}
	}
	return nil
}

func (c *TwoPhaseCommitCoordinator) rollbackPhase(ctx context.Context, txID string, prepared []TransactionParticipant) {
	for _, p := range prepared {
		if err := p.Rollback(ctx, txID); err != nil {
			log.Printf("rollback failed for participant: %v", err)
		}
	}
}

// Participant implementation
type OrderParticipant struct {
	mu      sync.Mutex
	pending map[string]*Order
	orders  OrderRepository
}

func (p *OrderParticipant) Prepare(ctx context.Context, txID string) (bool, error) {
	order, err := p.orders.FindByTransactionID(ctx, txID)
	if err != nil || order == nil {
		return false, err
	}
	if err := p.orders.Lock(ctx, order.ID); err != nil {
		return false, err
	}
	p.mu.Lock()
	p.pending[txID] = order
	p.mu.Unlock()
	return true, nil
}

func (p *OrderParticipant) Commit(ctx context.Context, txID string) error {
	p.mu.Lock()
	order := p.pending[txID]
	delete(p.pending, txID)
	p.mu.Unlock()
	if order == nil {
		return nil
	}
	if err := p.orders.Confirm(ctx, order.ID); err != nil {
		return err
	}
	return p.orders.Unlock(ctx, order.ID)
}

func (p *OrderParticipant) Rollback(ctx context.Context, txID string) error {
	p.mu.Lock()
	order := p.pending[txID]
	delete(p.pending, txID)
	p.mu.Unlock()
	if order == nil {
		return nil
	}
	if err := p.orders.Cancel(ctx, order.ID); err != nil {
		return err
	}
	return p.orders.Unlock(ctx, order.ID)
}
```

## Eventual Consistency with the Outbox Pattern

```go
// The outbox pattern writes events in the SAME transaction as the state change,
// guaranteeing they are never lost.
type OutboxMessage struct {
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       json.RawMessage
	CreatedAt     time.Time
	ProcessedAt   *time.Time
}

type OutboxRepository struct{}

func (r *OutboxRepository) Save(ctx context.Context, tx *sql.Tx, msg OutboxMessage) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO outbox (id, aggregate_type, aggregate_id, event_type, payload, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		msg.ID, msg.AggregateType, msg.AggregateID, msg.EventType, msg.Payload, msg.CreatedAt)
	return err
}

func (r *OutboxRepository) GetUnprocessed(ctx context.Context, db *sql.DB, limit int) ([]OutboxMessage, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT id, aggregate_type, aggregate_id, event_type, payload, created_at FROM outbox
		 WHERE processed_at IS NULL ORDER BY created_at ASC LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOutbox(rows)
}

func (r *OutboxRepository) MarkProcessed(ctx context.Context, db *sql.DB, id string) error {
	_, err := db.ExecContext(ctx, `UPDATE outbox SET processed_at = NOW() WHERE id = $1`, id)
	return err
}

// Service using the outbox pattern
type OrderService struct {
	db     *sql.DB
	orders OrderRepository
	outbox *OutboxRepository
	newID  func() string
	now    func() time.Time
}

func (s *OrderService) CreateOrder(ctx context.Context, data CreateOrderData) (*Order, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // no-op after Commit

	order, err := s.orders.CreateTx(ctx, tx, data)
	if err != nil {
		return nil, err
	}

	// Add the event to the outbox in the SAME transaction
	payload, _ := json.Marshal(map[string]any{
		"orderId": order.ID, "customerId": data.CustomerID, "items": data.Items, "total": data.Total,
	})
	err = s.outbox.Save(ctx, tx, OutboxMessage{
		ID: s.newID(), AggregateType: "Order", AggregateID: order.ID,
		EventType: "OrderCreated", Payload: payload, CreatedAt: s.now(),
	})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return order, nil
}

// Outbox processor (separate goroutine/process) — relay events to the bus.
type OutboxProcessor struct {
	db     *sql.DB
	outbox *OutboxRepository
	bus    EventBus
}

func (p *OutboxProcessor) Process(ctx context.Context) error {
	messages, err := p.outbox.GetUnprocessed(ctx, p.db, 100)
	if err != nil {
		return err
	}
	for _, msg := range messages {
		if err := p.bus.PublishRaw(ctx, msg.EventType, msg.Payload); err != nil {
			log.Printf("failed to process outbox message %s: %v", msg.ID, err)
			continue // retried on the next run
		}
		p.outbox.MarkProcessed(ctx, p.db, msg.ID)
	}
	return nil
}

// StartPolling runs Process on an interval until ctx is cancelled.
func (p *OutboxProcessor) StartPolling(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			p.Process(ctx)
		case <-ctx.Done():
			return
		}
	}
}
```

## Change Data Capture (CDC)

```go
// CDC using a Debezium-style change event
type ChangeEvent struct {
	Source    ChangeSource
	Operation string // "c" create, "u" update, "d" delete
	Before    map[string]any
	After     map[string]any
}

type ChangeSource struct {
	Table     string
	DB        string
	Timestamp int64
}

type ChangeHandler func(ctx context.Context, event ChangeEvent) error

type CDCProcessor struct {
	mu       sync.RWMutex
	handlers map[string][]ChangeHandler
}

func (p *CDCProcessor) OnTable(table string, handler ChangeHandler) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handlers == nil {
		p.handlers = make(map[string][]ChangeHandler)
	}
	p.handlers[table] = append(p.handlers[table], handler)
}

func (p *CDCProcessor) ProcessChange(ctx context.Context, event ChangeEvent) {
	p.mu.RLock()
	handlers := p.handlers[event.Source.Table]
	p.mu.RUnlock()
	for _, handler := range handlers {
		if err := handler(ctx, event); err != nil {
			log.Printf("CDC handler error for %s: %v", event.Source.Table, err)
		}
	}
}

// Usage: sync order data to a search index
cdc := &CDCProcessor{}

cdc.OnTable("orders", func(ctx context.Context, event ChangeEvent) error {
	switch event.Operation {
	case "c", "u":
		return searchIndex.Upsert(ctx, "orders", event.After["id"].(string), event.After)
	case "d":
		return searchIndex.Delete(ctx, "orders", event.Before["id"].(string))
	}
	return nil
})

// Usage: maintain a materialized view
cdc.OnTable("order_items", func(ctx context.Context, event ChangeEvent) error {
	row := event.After
	if row == nil {
		row = event.Before
	}
	return orderStatsService.Recalculate(ctx, row["order_id"].(string))
})
```

## CQRS with Eventual Consistency

```go
// Command side (write model)
type OrderCommandHandler struct {
	orders     OrderRepository
	eventStore EventStore
}

func (h *OrderCommandHandler) Handle(ctx context.Context, command PlaceOrderCommand) (string, error) {
	order := PlaceOrder(command.CustomerID, command.Items, command.ShippingAddress)

	// Save to the write model
	if err := h.orders.Save(ctx, order); err != nil {
		return "", err
	}
	// Publish events for read-model updates
	for _, event := range order.PullDomainEvents() {
		if err := h.eventStore.Append(ctx, event); err != nil {
			return "", err
		}
	}
	return order.ID(), nil
}

// Query side (read model)
type OrderQueryService struct {
	readDB *sql.DB
}

func (s *OrderQueryService) GetOrderSummary(ctx context.Context, orderID string) (OrderSummaryDTO, error) {
	var dto OrderSummaryDTO
	err := s.readDB.QueryRowContext(ctx, `SELECT * FROM order_summary_view WHERE id = $1`, orderID).Scan(&dto)
	return dto, err
}

func (s *OrderQueryService) GetCustomerOrders(ctx context.Context, customerID string) ([]OrderListDTO, error) {
	rows, err := s.readDB.QueryContext(ctx,
		`SELECT * FROM customer_orders_view WHERE customer_id = $1 ORDER BY created_at DESC`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderList(rows)
}

// Event projector maintains the read models
type OrderProjector struct {
	readDB *sql.DB
}

func (p *OrderProjector) Project(ctx context.Context, event DomainEvent) error {
	switch e := event.(type) {
	case OrderPlacedEvent:
		return p.handleOrderPlaced(ctx, e)
	case OrderShippedEvent:
		return p.handleOrderShipped(ctx, e)
	default:
		return nil
	}
}

func (p *OrderProjector) handleOrderPlaced(ctx context.Context, e OrderPlacedEvent) error {
	if _, err := p.readDB.ExecContext(ctx,
		`INSERT INTO order_summary_view (id, customer_id, status, total, item_count, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		e.OrderID, e.CustomerID, "placed", e.Total, len(e.Items), e.OccurredOn()); err != nil {
		return err
	}
	_, err := p.readDB.ExecContext(ctx,
		`INSERT INTO customer_orders_view (order_id, customer_id, status, total, created_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		e.OrderID, e.CustomerID, "placed", e.Total, e.OccurredOn())
	return err
}

func (p *OrderProjector) handleOrderShipped(ctx context.Context, e OrderShippedEvent) error {
	if _, err := p.readDB.ExecContext(ctx,
		`UPDATE order_summary_view SET status = 'shipped', tracking_number = $2, shipped_at = $3 WHERE id = $1`,
		e.OrderID, e.TrackingNumber, e.OccurredOn()); err != nil {
		return err
	}
	_, err := p.readDB.ExecContext(ctx,
		`UPDATE customer_orders_view SET status = 'shipped' WHERE order_id = $1`, e.OrderID)
	return err
}
```

## Conflict Resolution

```go
// Last-Write-Wins (LWW)
type VersionedEntity struct {
	ID        string
	Version   int
	Timestamp time.Time
	Data      any
}

func ResolveLWW(local, remote VersionedEntity) VersionedEntity {
	// The latest timestamp wins
	if local.Timestamp.After(remote.Timestamp) {
		return local
	}
	return remote
}

// CRDT: G-Counter (grow-only counter)
type GCounter struct {
	nodeID string
	counts map[string]int
}

func NewGCounter(nodeID string) *GCounter {
	return &GCounter{nodeID: nodeID, counts: make(map[string]int)}
}

func (c *GCounter) Increment(amount int) {
	c.counts[c.nodeID] += amount
}

func (c *GCounter) Value() int {
	total := 0
	for _, count := range c.counts {
		total += count
	}
	return total
}

// Merge takes the per-node maximum — commutative, associative, idempotent.
func (c *GCounter) Merge(other *GCounter) {
	for nodeID, count := range other.counts {
		c.counts[nodeID] = max(c.counts[nodeID], count)
	}
}

// CRDT: LWW-Register
type LWWRegister[T any] struct {
	value     T
	timestamp int64
}

func NewLWWRegister[T any](initial T, now func() int64) *LWWRegister[T] {
	return &LWWRegister[T]{value: initial, timestamp: now()}
}

func (r *LWWRegister[T]) Set(value T, now func() int64) {
	r.value = value
	r.timestamp = now()
}

func (r *LWWRegister[T]) Get() T { return r.value }

func (r *LWWRegister[T]) Merge(other *LWWRegister[T]) {
	if other.timestamp > r.timestamp {
		r.value = other.value
		r.timestamp = other.timestamp
	}
}
```

## Pattern Selection Guide

| Pattern | Consistency | Performance | Complexity | Use Case |
|---------|-------------|-------------|------------|----------|
| 2PC | Strong | Low | High | Financial transactions |
| Saga | Eventual | High | Medium | Long-running workflows |
| Outbox | Eventual | High | Low | Event publishing |
| CDC | Eventual | Very High | Medium | Data synchronization |
| CRDT | Strong Eventual | High | Medium | Collaborative editing |

## When to Use

- **2PC**: When strong consistency is required and latency is acceptable
- **Saga**: Long-running transactions across services
- **Outbox**: Reliable event publishing with local transactions
- **CDC**: Real-time data synchronization across systems
- **CRDT**: Distributed data with offline support
