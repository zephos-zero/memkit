---
name: event-driven-architecture
description: "Event-driven architecture: event types, event bus, sourcing, projections, schema evolution, dead-letter queues, choreography vs orchestration. Use when designing loosely-coupled async systems. For the in-process Observer pattern instead, see design-patterns/behavioral/observer.md."
phase: [design]
category: architecture/distributed-systems
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Event-Driven Architecture

## Overview

Event-driven architecture (EDA) is a software design pattern where the flow
of the program is determined by events. It promotes loose coupling, scalability,
and real-time responsiveness.

## Core Concepts

```
┌─────────────────────────────────────────────────────────────┐
│                  EVENT-DRIVEN ARCHITECTURE                   │
│                                                             │
│  ┌─────────┐    Event    ┌─────────┐    Event   ┌─────────┐│
│  │Producer │ ──────────► │ Broker  │ ─────────► │Consumer ││
│  └─────────┘             └─────────┘            └─────────┘│
│                                                             │
│  Producers emit events → Brokers route → Consumers react    │
└─────────────────────────────────────────────────────────────┘
```

## Event Types

```go
// Event is the common interface all events satisfy.
type Event interface {
	EventID() string
	EventType() string
	Version() string
	Timestamp() time.Time
}

// baseEvent provides the common fields via embedding.
type baseEvent struct {
	ID   string
	Time time.Time
}

func (e baseEvent) EventID() string      { return e.ID }
func (e baseEvent) Timestamp() time.Time { return e.Time }

func newBase(newID func() string, now func() time.Time) baseEvent {
	return baseEvent{ID: newID(), Time: now()}
}

// Domain Event — a business fact that happened
type OrderPlacedEvent struct {
	baseEvent
	OrderID    string
	CustomerID string
	Items      []OrderItem
	Total      int64
}

func (OrderPlacedEvent) EventType() string { return "order.placed" }
func (OrderPlacedEvent) Version() string    { return "1.0" }

// Integration Event — for cross-service communication
type OrderPlacedIntegrationEvent struct {
	baseEvent
	OrderID     string
	CustomerID  string
	TotalAmount int64
	Currency    string
}

func (OrderPlacedIntegrationEvent) EventType() string { return "integration.order.placed" }
func (OrderPlacedIntegrationEvent) Version() string    { return "1.0" }

// Command Event — a request to perform an action
type ProcessPaymentCommand struct {
	baseEvent
	OrderID       string
	Amount        int64
	PaymentMethod string
}

func (ProcessPaymentCommand) EventType() string { return "command.process.payment" }
func (ProcessPaymentCommand) Version() string    { return "1.0" }

// Notification Event — informs about a state change
type PaymentProcessedNotification struct {
	baseEvent
	PaymentID string
	OrderID   string
	Status    string // "success" | "failed"
}

func (PaymentProcessedNotification) EventType() string { return "notification.payment.processed" }
func (PaymentProcessedNotification) Version() string    { return "1.0" }
```

## Event Bus Implementation

```go
type EventHandler interface {
	Handle(ctx context.Context, event Event) error
}

type EventBus interface {
	Publish(ctx context.Context, event Event) error
	Subscribe(eventType string, handler EventHandler)
	Unsubscribe(eventType string, handler EventHandler)
}

// In-memory event bus (single process)
type InMemoryEventBus struct {
	mu       sync.RWMutex
	handlers map[string][]EventHandler
}

func NewInMemoryEventBus() *InMemoryEventBus {
	return &InMemoryEventBus{handlers: make(map[string][]EventHandler)}
}

func (b *InMemoryEventBus) Publish(ctx context.Context, event Event) error {
	b.mu.RLock()
	handlers := slices.Clone(b.handlers[event.EventType()])
	b.mu.RUnlock()

	var wg sync.WaitGroup
	for _, handler := range handlers {
		wg.Add(1)
		go func(h EventHandler) {
			defer wg.Done()
			if err := h.Handle(ctx, event); err != nil {
				log.Printf("handler error for %s: %v", event.EventType(), err)
			}
		}(handler)
	}
	wg.Wait()
	return nil
}

func (b *InMemoryEventBus) Subscribe(eventType string, handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[eventType] = append(b.handlers[eventType], handler)
}

func (b *InMemoryEventBus) Unsubscribe(eventType string, handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[eventType] = slices.DeleteFunc(b.handlers[eventType], func(h EventHandler) bool { return h == handler })
}

// Distributed event bus (over a message broker)
type DistributedEventBus struct {
	broker     MessageBroker
	serializer EventSerializer
}

func (b *DistributedEventBus) Publish(ctx context.Context, event Event) error {
	value, err := b.serializer.Serialize(event)
	if err != nil {
		return err
	}
	return b.broker.Publish(ctx, event.EventType(), BrokerMessage{
		Key:   event.EventID(),
		Value: value,
		Headers: map[string]string{
			"event-type":    event.EventType(),
			"event-version": event.Version(),
			"timestamp":     event.Timestamp().Format(time.RFC3339),
		},
	})
}

func (b *DistributedEventBus) Subscribe(eventType string, handler EventHandler) {
	b.broker.Subscribe(context.Background(), eventType, func(ctx context.Context, msg BrokerMessage) error {
		event, err := b.serializer.Deserialize(eventType, msg.Value)
		if err != nil {
			return err
		}
		return handler.Handle(ctx, event)
	})
}
```

## Event Sourcing

```go
// Event store interface
type EventStore interface {
	Append(ctx context.Context, streamID string, events []Event, expectedVersion int) error
	GetEvents(ctx context.Context, streamID string, fromVersion int) ([]StoredEvent, error)
	GetSnapshot(ctx context.Context, streamID string) (*Snapshot, error)
	SaveSnapshot(ctx context.Context, snapshot Snapshot) error
}

type StoredEvent struct {
	EventID   string
	StreamID  string
	Version   int
	EventType string
	Data      json.RawMessage
	Timestamp time.Time
}

type Snapshot struct {
	StreamID  string
	Version   int
	State     json.RawMessage
	Timestamp time.Time
}

// PostgreSQL event store
type PostgresEventStore struct {
	db *sql.DB
}

func (s *PostgresEventStore) Append(ctx context.Context, streamID string, events []Event, expectedVersion int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit

	// Optimistic concurrency check
	current, err := s.currentVersion(ctx, tx, streamID)
	if err != nil {
		return err
	}
	if current != expectedVersion {
		return &ConcurrencyError{Expected: expectedVersion, Found: current}
	}

	version := expectedVersion
	for _, event := range events {
		version++
		data, err := json.Marshal(event)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO events (event_id, stream_id, version, event_type, data, timestamp)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			event.EventID(), streamID, version, event.EventType(), data, event.Timestamp())
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *PostgresEventStore) GetEvents(ctx context.Context, streamID string, fromVersion int) ([]StoredEvent, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT event_id, stream_id, version, event_type, data, timestamp
		 FROM events WHERE stream_id = $1 AND version > $2 ORDER BY version ASC`, streamID, fromVersion)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanStoredEvents(rows)
}

func (s *PostgresEventStore) currentVersion(ctx context.Context, tx *sql.Tx, streamID string) (int, error) {
	var version int
	err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM events WHERE stream_id = $1`, streamID).Scan(&version)
	return version, err
}

// Event-sourced aggregate
type AggregateRoot struct {
	uncommitted []Event
	version     int
	when        func(Event) // set by the concrete aggregate
}

func (a *AggregateRoot) Version() int { return a.version }

func (a *AggregateRoot) apply(event Event) {
	a.when(event)
	a.version++
	a.uncommitted = append(a.uncommitted, event)
}

func (a *AggregateRoot) LoadFromHistory(events []StoredEvent, deserialize func(StoredEvent) Event) {
	for _, stored := range events {
		a.when(deserialize(stored))
		a.version = stored.Version
	}
}

func (a *AggregateRoot) UncommittedEvents() []Event { return slices.Clone(a.uncommitted) }
func (a *AggregateRoot) ClearUncommittedEvents()    { a.uncommitted = nil }

// Order aggregate with event sourcing
type Order struct {
	AggregateRoot
	id         string
	customerID string
	items      []OrderItem
	status     OrderStatus
	total      int64
	newID      func() string
	now        func() time.Time
}

func newOrder(newID func() string, now func() time.Time) *Order {
	o := &Order{newID: newID, now: now}
	o.when = o.apply2 // wire the base to this aggregate's state mutation
	return o
}

func (o *Order) ID() string { return o.id }

func CreateOrder(customerID string, items []OrderItem, newID func() string, now func() time.Time) *Order {
	o := newOrder(newID, now)
	var total int64
	for _, item := range items {
		total += item.Price * int64(item.Quantity)
	}
	o.apply(OrderCreatedEvent{baseEvent: newBase(newID, now), OrderID: newID(), CustomerID: customerID, Items: items, Total: total})
	return o
}

func (o *Order) Place() error {
	if o.status != OrderDraft {
		return &InvalidOperationError{Msg: "only draft orders can be placed"}
	}
	o.apply(OrderPlacedEvent{baseEvent: newBase(o.newID, o.now), OrderID: o.id, CustomerID: o.customerID, Items: o.items, Total: o.total})
	return nil
}

func (o *Order) Ship(trackingNumber string) error {
	if o.status != OrderPlaced {
		return &InvalidOperationError{Msg: "only placed orders can be shipped"}
	}
	o.apply(OrderShippedEvent{baseEvent: newBase(o.newID, o.now), OrderID: o.id, TrackingNumber: trackingNumber})
	return nil
}

// apply2 mutates state for an event (both new commands and replay).
func (o *Order) apply2(event Event) {
	switch e := event.(type) {
	case OrderCreatedEvent:
		o.id = e.OrderID
		o.customerID = e.CustomerID
		o.items = e.Items
		o.total = e.Total
		o.status = OrderDraft
	case OrderPlacedEvent:
		o.status = OrderPlaced
	case OrderShippedEvent:
		o.status = OrderShipped
	}
}

// Repository using the event store
type EventSourcedOrderRepository struct {
	store             EventStore
	snapshotFrequency int
	now               func() time.Time
}

func (r *EventSourcedOrderRepository) Save(ctx context.Context, order *Order) error {
	events := order.UncommittedEvents()
	if err := r.store.Append(ctx, "order-"+order.ID(), events, order.Version()-len(events)); err != nil {
		return err
	}
	order.ClearUncommittedEvents()

	// Snapshot periodically
	if r.snapshotFrequency > 0 && order.Version()%r.snapshotFrequency == 0 {
		state, _ := json.Marshal(order)
		return r.store.SaveSnapshot(ctx, Snapshot{
			StreamID: "order-" + order.ID(), Version: order.Version(), State: state, Timestamp: r.now(),
		})
	}
	return nil
}

func (r *EventSourcedOrderRepository) GetByID(ctx context.Context, orderID string) (*Order, error) {
	streamID := "order-" + orderID
	snapshot, err := r.store.GetSnapshot(ctx, streamID)
	if err != nil {
		return nil, err
	}

	order := newOrder(uuid.NewString, r.now)
	fromVersion := 0
	if snapshot != nil {
		json.Unmarshal(snapshot.State, order)
		order.version = snapshot.Version
		fromVersion = snapshot.Version
	}

	events, err := r.store.GetEvents(ctx, streamID, fromVersion)
	if err != nil {
		return nil, err
	}
	if snapshot == nil && len(events) == 0 {
		return nil, nil
	}
	order.LoadFromHistory(events, deserializeOrderEvent)
	return order, nil
}
```

## Event Handlers and Projections

```go
// Typed handler interface
type TypedEventHandler interface {
	EventType() string
	Handle(ctx context.Context, event Event) error
}

// Order read-model projection
type OrderReadModelProjection struct {
	readDB *sql.DB
}

func (OrderReadModelProjection) EventType() string { return "order.placed" }

func (p OrderReadModelProjection) Handle(ctx context.Context, event Event) error {
	e := event.(OrderPlacedEvent)
	_, err := p.readDB.ExecContext(ctx,
		`INSERT INTO order_read_model (id, customer_id, status, total, item_count, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (id) DO UPDATE SET status = $3`,
		e.OrderID, e.CustomerID, "placed", e.Total, len(e.Items), e.Timestamp())
	return err
}

// Notification handler
type OrderNotificationHandler struct {
	notifications NotificationService
	customers     CustomerService
}

func (OrderNotificationHandler) EventType() string { return "order.placed" }

func (h OrderNotificationHandler) Handle(ctx context.Context, event Event) error {
	e := event.(OrderPlacedEvent)
	customer, err := h.customers.GetByID(ctx, e.CustomerID)
	if err != nil {
		return err
	}
	return h.notifications.Send(ctx, Notification{
		To:       customer.Email,
		Template: "order-confirmation",
		Data:     map[string]any{"orderId": e.OrderID, "total": e.Total, "items": e.Items},
	})
}

// Handler registry
type EventHandlerRegistry struct {
	mu       sync.RWMutex
	handlers map[string][]TypedEventHandler
}

func (r *EventHandlerRegistry) Register(handler TypedEventHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.handlers == nil {
		r.handlers = make(map[string][]TypedEventHandler)
	}
	r.handlers[handler.EventType()] = append(r.handlers[handler.EventType()], handler)
}

func (r *EventHandlerRegistry) Dispatch(ctx context.Context, event Event) {
	r.mu.RLock()
	handlers := slices.Clone(r.handlers[event.EventType()])
	r.mu.RUnlock()

	var wg sync.WaitGroup
	for _, handler := range handlers {
		wg.Add(1)
		go func(h TypedEventHandler) {
			defer wg.Done()
			if err := h.Handle(ctx, event); err != nil {
				log.Printf("handler error for %s: %v", event.EventType(), err)
				// Consider a dead-letter queue for failed events
			}
		}(handler)
	}
	wg.Wait()
}
```

## Event Schema Evolution

```go
// Event versioning via upcasting
type EventUpcaster interface {
	FromVersion() string
	ToVersion() string
	Upcast(raw map[string]any) map[string]any
}

type EventUpcasterChain struct {
	byVersion map[string]EventUpcaster
}

func (c *EventUpcasterChain) Register(upcaster EventUpcaster) {
	if c.byVersion == nil {
		c.byVersion = make(map[string]EventUpcaster)
	}
	c.byVersion[upcaster.FromVersion()] = upcaster
}

func (c *EventUpcasterChain) Upcast(raw map[string]any, targetVersion string) (map[string]any, error) {
	current := raw
	version, _ := current["version"].(string)
	for version != targetVersion {
		upcaster, ok := c.byVersion[version]
		if !ok {
			return nil, fmt.Errorf("no upcaster found for version %s", version)
		}
		current = upcaster.Upcast(current)
		version = upcaster.ToVersion()
	}
	return current, nil
}

// Example: OrderPlaced evolution
// V1: items as an array of product-ID strings
// V2: items as an array of OrderItem objects
type OrderPlacedV1ToV2Upcaster struct{}

func (OrderPlacedV1ToV2Upcaster) FromVersion() string { return "1.0" }
func (OrderPlacedV1ToV2Upcaster) ToVersion() string   { return "2.0" }

func (OrderPlacedV1ToV2Upcaster) Upcast(raw map[string]any) map[string]any {
	ids, _ := raw["items"].([]any)
	items := make([]map[string]any, len(ids))
	for i, id := range ids {
		items[i] = map[string]any{"productId": id, "quantity": 1, "price": 0} // price unknown, would need lookup
	}
	raw["items"] = items
	raw["version"] = "2.0"
	return raw
}
```

## Dead Letter Queue

```go
// Dead-letter handling for failed events
type DeadLetterEntry struct {
	ID           string
	Event        Event
	Error        string
	Attempts     int
	FirstFailure time.Time
	LastFailure  time.Time
	Handler      string
}

type DeadLetterQueue struct {
	storage DeadLetterStorage
	bus     EventBus
	now     func() time.Time
	newID   func() string
}

func (q *DeadLetterQueue) Add(ctx context.Context, event Event, handlerErr error, handler string) error {
	existing, err := q.storage.FindByEventID(ctx, event.EventID())
	if err != nil {
		return err
	}
	if existing != nil {
		existing.Attempts++
		existing.LastFailure = q.now()
		existing.Error = handlerErr.Error()
		return q.storage.Update(ctx, *existing)
	}
	return q.storage.Create(ctx, DeadLetterEntry{
		ID: q.newID(), Event: event, Error: handlerErr.Error(),
		Attempts: 1, FirstFailure: q.now(), LastFailure: q.now(), Handler: handler,
	})
}

func (q *DeadLetterQueue) Retry(ctx context.Context, entryID string) error {
	entry, err := q.storage.FindByID(ctx, entryID)
	if err != nil {
		return err
	}
	if entry == nil {
		return errors.New("entry not found")
	}
	if err := q.bus.Publish(ctx, entry.Event); err != nil {
		entry.Attempts++
		entry.LastFailure = q.now()
		entry.Error = err.Error()
		q.storage.Update(ctx, *entry)
		return err
	}
	return q.storage.Delete(ctx, entryID)
}

// Resilient handler that routes non-transient failures to the DLQ.
type ResilientEventHandler struct {
	handler EventHandler
	dlq     *DeadLetterQueue
	name    string
}

func (h *ResilientEventHandler) Handle(ctx context.Context, event Event) error {
	err := h.handler.Handle(ctx, event)
	if err == nil {
		return nil
	}
	if isTransient(err) {
		return err // let the broker retry
	}
	return h.dlq.Add(ctx, event, err, h.name)
}

func isTransient(err error) bool {
	return errors.Is(err, ErrNetwork) || errors.Is(err, context.DeadlineExceeded)
}
```

## Event Choreography vs Orchestration

```go
// Choreography: services react to events independently (no central coordinator).

// Orchestration: a central coordinator manages the workflow.
type OrderWorkflowOrchestrator struct {
	bus       EventBus
	workflows WorkflowStore
}

func NewOrchestrator(bus EventBus, workflows WorkflowStore) *OrderWorkflowOrchestrator {
	o := &OrderWorkflowOrchestrator{bus: bus, workflows: workflows}
	bus.Subscribe("order.created", handlerFunc(o.handleOrderCreated))
	bus.Subscribe("payment.completed", handlerFunc(o.handlePaymentCompleted))
	bus.Subscribe("payment.failed", handlerFunc(o.handlePaymentFailed))
	bus.Subscribe("inventory.reserved", handlerFunc(o.handleInventoryReserved))
	bus.Subscribe("inventory.failed", handlerFunc(o.handleInventoryFailed))
	return o
}

func (o *OrderWorkflowOrchestrator) handleOrderCreated(ctx context.Context, event Event) error {
	e := event.(OrderCreatedEvent)
	if _, err := o.workflows.Create(ctx, Workflow{
		OrderID: e.OrderID,
		Status:  "pending_payment",
		Steps: []WorkflowStep{
			{Name: "payment", Status: "pending"},
			{Name: "inventory", Status: "pending"},
			{Name: "shipping", Status: "pending"},
		},
	}); err != nil {
		return err
	}
	return o.bus.Publish(ctx, ProcessPaymentCommand{OrderID: e.OrderID, Amount: e.Total, PaymentMethod: "credit_card"})
}

func (o *OrderWorkflowOrchestrator) handlePaymentCompleted(ctx context.Context, event Event) error {
	e := event.(PaymentCompletedEvent)
	wf, err := o.workflows.FindByOrderID(ctx, e.OrderID)
	if err != nil {
		return err
	}
	wf.UpdateStep("payment", "completed")
	wf.Status = "pending_inventory"
	if err := o.workflows.Update(ctx, wf); err != nil {
		return err
	}
	return o.bus.Publish(ctx, ReserveInventoryCommand{OrderID: e.OrderID, Items: wf.Items})
}

func (o *OrderWorkflowOrchestrator) handlePaymentFailed(ctx context.Context, event Event) error {
	e := event.(PaymentFailedEvent)
	wf, err := o.workflows.FindByOrderID(ctx, e.OrderID)
	if err != nil {
		return err
	}
	wf.UpdateStep("payment", "failed")
	wf.Status = "failed"
	if err := o.workflows.Update(ctx, wf); err != nil {
		return err
	}
	// Compensating action
	return o.bus.Publish(ctx, CancelOrderCommand{OrderID: e.OrderID, Reason: "Payment failed"})
}

func (o *OrderWorkflowOrchestrator) handleInventoryReserved(ctx context.Context, event Event) error {
	e := event.(InventoryReservedEvent)
	wf, err := o.workflows.FindByOrderID(ctx, e.OrderID)
	if err != nil {
		return err
	}
	wf.UpdateStep("inventory", "completed")
	wf.Status = "ready_for_shipping"
	if err := o.workflows.Update(ctx, wf); err != nil {
		return err
	}
	return o.bus.Publish(ctx, CreateShipmentCommand{OrderID: e.OrderID, Address: wf.ShippingAddress})
}

func (o *OrderWorkflowOrchestrator) handleInventoryFailed(ctx context.Context, event Event) error {
	e := event.(InventoryFailedEvent)
	wf, err := o.workflows.FindByOrderID(ctx, e.OrderID)
	if err != nil {
		return err
	}
	wf.UpdateStep("inventory", "failed")
	wf.Status = "compensating"
	if err := o.workflows.Update(ctx, wf); err != nil {
		return err
	}
	// Compensating actions
	if err := o.bus.Publish(ctx, RefundPaymentCommand{OrderID: e.OrderID}); err != nil {
		return err
	}
	return o.bus.Publish(ctx, CancelOrderCommand{OrderID: e.OrderID, Reason: "Inventory unavailable"})
}

// handlerFunc adapts a function to the EventHandler interface.
type handlerFunc func(ctx context.Context, event Event) error

func (f handlerFunc) Handle(ctx context.Context, event Event) error { return f(ctx, event) }
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Loose Coupling | Services communicate through events, not direct calls |
| Scalability | Easy to add new consumers without changing producers |
| Resilience | Async processing handles temporary failures |
| Audit Trail | Events provide a complete history of state changes |
| Real-time | Immediate reaction to business events |

## When to Use

- Microservices needing loose coupling
- Real-time analytics and notifications
- Audit logging requirements
- Complex business workflows
- Event sourcing for complete state history
