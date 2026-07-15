---
name: cqrs-event-sourcing
description: "Separating read and write models (CQRS) and storing state as an append-only event log (Event Sourcing). Use when read and write loads diverge sharply or you need a full audit trail. Heavy machinery: do not reach for it on a standard CRUD service."
phase: [design]
category: architecture/patterns
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# CQRS & Event Sourcing

## Overview

CQRS separates read and write operations into different models.
Event Sourcing stores state as a sequence of events rather than current state.

## CQRS Pattern

```
Traditional CRUD:
┌──────────────────────────────────────┐
│              Application             │
│    ┌──────────────────────────┐     │
│    │      Single Model        │     │
│    │   (Read + Write)         │     │
│    └────────────┬─────────────┘     │
│                 │                    │
│    ┌────────────▼─────────────┐     │
│    │       Database           │     │
│    └──────────────────────────┘     │
└──────────────────────────────────────┘

CQRS:
┌──────────────────────────────────────────────────┐
│                   Application                     │
│  ┌─────────────────┐    ┌─────────────────────┐  │
│  │  Command Side   │    │    Query Side       │  │
│  │  (Write Model)  │    │   (Read Model)      │  │
│  └────────┬────────┘    └──────────┬──────────┘  │
│           │                        │             │
│  ┌────────▼────────┐    ┌──────────▼──────────┐  │
│  │  Write Database │───►│   Read Database     │  │
│  │  (Normalized)   │sync│  (Denormalized)     │  │
│  └─────────────────┘    └─────────────────────┘  │
└──────────────────────────────────────────────────┘
```

## Directory Structure

```
internal/
├── application/
│   ├── command/                  # Write side
│   │   ├── create_order.go       # command + handler
│   │   └── cancel_order.go
│   │
│   └── query/                    # Read side
│       ├── get_order.go
│       └── list_orders.go
│
├── domain/
│   ├── order.go                  # aggregate
│   ├── events.go
│   └── repository.go
│
├── infrastructure/
│   ├── write/
│   │   └── event_store.go        # write model storage
│   ├── read/
│   │   └── order_read_repository.go
│   └── projection/
│       └── order_projection.go
│
└── readmodel/
    └── order.go
```

## CQRS Implementation

### Commands

```go
// application/command/create_order.go
type CreateOrderCommand struct {
	CustomerID string
	Items      []CommandItem
}

type CommandItem struct {
	ProductID string
	Quantity  int
}

type CreateOrderHandler struct {
	orders    domain.OrderRepository
	publisher EventPublisher
}

func (h *CreateOrderHandler) Execute(ctx context.Context, command CreateOrderCommand) (string, error) {
	// Create the aggregate
	order, err := domain.NewOrder(h.orders.NextID(), command.CustomerID, command.Items)
	if err != nil {
		return "", err
	}

	// Save to the write model
	if err := h.orders.Save(ctx, order); err != nil {
		return "", err
	}

	// Publish events to sync the read model
	if err := h.publisher.PublishAll(ctx, order.PullDomainEvents()); err != nil {
		return "", err
	}
	return order.ID(), nil
}
```

### Queries

```go
// application/query/get_order.go
type GetOrderQuery struct {
	OrderID string
}

type GetOrderHandler struct {
	reads OrderReadRepository
}

func (h *GetOrderHandler) Execute(ctx context.Context, query GetOrderQuery) (*readmodel.Order, error) {
	// Query from the read model (optimized for reads)
	return h.reads.FindByID(ctx, query.OrderID)
}

// readmodel/order.go — denormalized, shaped for the UI
type Order struct {
	ID            string      `json:"id"`
	CustomerID    string      `json:"customerId"`
	CustomerName  string      `json:"customerName"`  // denormalized
	CustomerEmail string      `json:"customerEmail"` // denormalized
	Items         []OrderItem `json:"items"`
	Total         int64       `json:"total"`
	Status        string      `json:"status"`
	StatusLabel   string      `json:"statusLabel"` // computed
	CreatedAt     string      `json:"createdAt"`
	UpdatedAt     string      `json:"updatedAt"`
}

type OrderItem struct {
	ProductID   string `json:"productId"`
	ProductName string `json:"productName"` // denormalized
	Quantity    int    `json:"quantity"`
	UnitPrice   int64  `json:"unitPrice"`
	Subtotal    int64  `json:"subtotal"`
}
```

### Projections (Read Model Sync)

```go
// infrastructure/projection/order_projection.go
type OrderProjection struct {
	readDB    ReadDatabase
	customers CustomerService
	products  ProductService
}

// Register maps event types to projection methods.
func (p *OrderProjection) Register(bus EventBus) {
	bus.Subscribe("OrderCreated", func(ctx context.Context, e domain.DomainEvent) error {
		return p.onOrderCreated(ctx, e.(domain.OrderCreatedEvent))
	})
	bus.Subscribe("OrderConfirmed", func(ctx context.Context, e domain.DomainEvent) error {
		return p.onOrderConfirmed(ctx, e.(domain.OrderConfirmedEvent))
	})
	bus.Subscribe("OrderShipped", func(ctx context.Context, e domain.DomainEvent) error {
		return p.onOrderShipped(ctx, e.(domain.OrderShippedEvent))
	})
}

func (p *OrderProjection) onOrderCreated(ctx context.Context, event domain.OrderCreatedEvent) error {
	// Fetch additional data for denormalization
	customer, err := p.customers.FindByID(ctx, event.CustomerID)
	if err != nil {
		return err
	}

	items := make([]readmodel.OrderItem, len(event.Items))
	for i, item := range event.Items {
		product, err := p.products.FindByID(ctx, item.ProductID)
		if err != nil {
			return err
		}
		items[i] = readmodel.OrderItem{
			ProductID:   item.ProductID,
			ProductName: product.Name,
			Quantity:    item.Quantity,
			UnitPrice:   product.Price,
			Subtotal:    int64(item.Quantity) * product.Price,
		}
	}

	return p.readDB.Orders().Insert(ctx, readmodel.Order{
		ID:            event.OrderID,
		CustomerID:    event.CustomerID,
		CustomerName:  customer.Name,
		CustomerEmail: customer.Email,
		Items:         items,
		Total:         event.Total,
		Status:        "pending",
		StatusLabel:   "Pending",
		CreatedAt:     event.OccurredAt.Format(time.RFC3339),
		UpdatedAt:     event.OccurredAt.Format(time.RFC3339),
	})
}

func (p *OrderProjection) onOrderConfirmed(ctx context.Context, event domain.OrderConfirmedEvent) error {
	return p.readDB.Orders().Update(ctx, event.OrderID, map[string]any{
		"status":      "confirmed",
		"statusLabel": "Confirmed",
		"updatedAt":   event.OccurredAt.Format(time.RFC3339),
	})
}

func (p *OrderProjection) onOrderShipped(ctx context.Context, event domain.OrderShippedEvent) error {
	return p.readDB.Orders().Update(ctx, event.OrderID, map[string]any{
		"status":         "shipped",
		"statusLabel":    "Shipped - " + event.TrackingNumber,
		"trackingNumber": event.TrackingNumber,
		"updatedAt":      event.OccurredAt.Format(time.RFC3339),
	})
}
```

## Event Sourcing

```
Traditional State Storage:
┌─────────────┐
│ Orders      │
├─────────────┤
│ id: 1       │
│ status: paid│  ← Only current state
│ total: 100  │
└─────────────┘

Event Sourcing:
┌────────────────────────────────────────────────────┐
│ Events                                             │
├────────────────────────────────────────────────────┤
│ 1. OrderCreated { id: 1, items: [...] }           │
│ 2. OrderItemAdded { orderId: 1, productId: 5 }    │
│ 3. OrderConfirmed { orderId: 1 }                  │
│ 4. PaymentReceived { orderId: 1, amount: 100 }    │
└────────────────────────────────────────────────────┘
         │
         ▼
    Replay events to get the current state
```

### Event Store

```go
// infrastructure/write/event_store.go
type StoredEvent struct {
	ID            string
	AggregateID   string
	AggregateType string
	EventType     string
	EventData     json.RawMessage
	Metadata      EventMetadata
	Version       int
	OccurredAt    time.Time
}

type EventMetadata struct {
	UserID        string `json:"userId,omitempty"`
	CorrelationID string `json:"correlationId,omitempty"`
	CausationID   string `json:"causationId,omitempty"`
}

type EventStore struct {
	db    *sql.DB
	newID func() string
}

func (s *EventStore) Append(ctx context.Context, aggregateID string, events []domain.DomainEvent, expectedVersion int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit

	// Optimistic concurrency check
	current, err := s.currentVersion(ctx, tx, aggregateID)
	if err != nil {
		return err
	}
	if current != expectedVersion {
		return &ConcurrencyError{Expected: expectedVersion, Found: current}
	}

	for i, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO event_store
			 (id, aggregate_id, aggregate_type, event_type, event_data, version, occurred_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			s.newID(), aggregateID, event.AggregateType(), event.EventType(), data,
			expectedVersion+i+1, time.Now())
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *EventStore) GetEvents(ctx context.Context, aggregateID string) ([]StoredEvent, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT * FROM event_store WHERE aggregate_id = $1 ORDER BY version ASC`, aggregateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanStoredEvents(rows)
}

func (s *EventStore) currentVersion(ctx context.Context, tx *sql.Tx, aggregateID string) (int, error) {
	var version int
	err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM event_store WHERE aggregate_id = $1`, aggregateID).Scan(&version)
	return version, err
}
```

### Event-Sourced Aggregate

```go
// domain/order.go
// AggregateBase provides event-tracking behavior via embedding.
type AggregateBase struct {
	uncommitted []DomainEvent
	version     int
	apply       func(DomainEvent) // set by the concrete aggregate
}

func (a *AggregateBase) Version() int                 { return a.version }
func (a *AggregateBase) UncommittedEvents() []DomainEvent { return slices.Clone(a.uncommitted) }
func (a *AggregateBase) ClearUncommittedEvents()      { a.uncommitted = nil }

// Apply mutates state via the concrete handler and records the event.
func (a *AggregateBase) Apply(event DomainEvent) {
	a.apply(event)
	a.uncommitted = append(a.uncommitted, event)
	a.version++
}

type Order struct {
	AggregateBase
	id         string
	customerID string
	items      []OrderItem
	status     OrderStatus
}

func newOrder() *Order {
	o := &Order{}
	o.apply = o.applyEvent // wire the base to this aggregate's handler
	return o
}

func (o *Order) ID() string          { return o.id }
func (o *Order) Status() OrderStatus  { return o.status }

// Command methods apply events.
func NewOrder(id, customerID string, items []CreateOrderItem) *Order {
	o := newOrder()
	o.Apply(OrderCreatedEvent{OrderID: id, CustomerID: customerID, Items: items})
	return o
}

func (o *Order) Confirm() error {
	if o.status != OrderPending {
		return &InvalidOrderStateError{Msg: "only pending orders can be confirmed"}
	}
	o.Apply(OrderConfirmedEvent{OrderID: o.id})
	return nil
}

func (o *Order) AddItem(productID string, quantity int, price int64) error {
	if o.status != OrderPending {
		return &InvalidOrderStateError{Msg: "cannot add items to non-pending order"}
	}
	o.Apply(OrderItemAddedEvent{OrderID: o.id, ProductID: productID, Quantity: quantity, Price: price})
	return nil
}

// applyEvent updates state (no validation, no new events) — used both by
// command methods and when replaying history.
func (o *Order) applyEvent(event DomainEvent) {
	switch e := event.(type) {
	case OrderCreatedEvent:
		o.id = e.OrderID
		o.customerID = e.CustomerID
		o.items = toOrderItems(e.Items)
		o.status = OrderPending
	case OrderConfirmedEvent:
		o.status = OrderConfirmed
	case OrderItemAddedEvent:
		o.items = append(o.items, NewOrderItem(e.ProductID, e.Quantity, e.Price))
	}
}

// LoadOrderFromHistory reconstitutes an aggregate by replaying events.
func LoadOrderFromHistory(events []DomainEvent) *Order {
	o := newOrder()
	for _, event := range events {
		o.applyEvent(event)
		o.version++
	}
	return o
}
```

### Event-Sourced Repository

```go
// infrastructure/write/order_repository.go
type EventSourcedOrderRepository struct {
	store     *EventStore
	publisher EventPublisher
}

func (r *EventSourcedOrderRepository) Save(ctx context.Context, order *domain.Order) error {
	events := order.UncommittedEvents()
	if len(events) == 0 {
		return nil
	}

	// Append to the event store (expected version = before the new events)
	if err := r.store.Append(ctx, order.ID(), events, order.Version()-len(events)); err != nil {
		return err
	}

	// Publish events for projections
	for _, event := range events {
		if err := r.publisher.Publish(ctx, event); err != nil {
			return err
		}
	}
	order.ClearUncommittedEvents()
	return nil
}

func (r *EventSourcedOrderRepository) FindByID(ctx context.Context, id string) (*domain.Order, error) {
	stored, err := r.store.GetEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(stored) == 0 {
		return nil, nil
	}
	// Reconstitute the aggregate from its events
	events := make([]domain.DomainEvent, len(stored))
	for i, s := range stored {
		events[i], err = deserializeEvent(s)
		if err != nil {
			return nil, err
		}
	}
	return domain.LoadOrderFromHistory(events), nil
}

// deserializeEvent maps a stored event back to a typed domain event.
func deserializeEvent(stored StoredEvent) (domain.DomainEvent, error) {
	switch stored.EventType {
	case "OrderCreated":
		var e domain.OrderCreatedEvent
		return e, json.Unmarshal(stored.EventData, &e)
	case "OrderConfirmed":
		var e domain.OrderConfirmedEvent
		return e, json.Unmarshal(stored.EventData, &e)
	case "OrderItemAdded":
		var e domain.OrderItemAddedEvent
		return e, json.Unmarshal(stored.EventData, &e)
	default:
		return nil, fmt.Errorf("unknown event type: %s", stored.EventType)
	}
}
```

## Snapshots (Performance Optimization)

```go
// For aggregates with many events, periodically save snapshots.
type SnapshotStore struct {
	db *sql.DB
}

type Snapshot struct {
	AggregateID string
	State       json.RawMessage
	Version     int
	CreatedAt   time.Time
}

func (s *SnapshotStore) Save(ctx context.Context, aggregateID string, state any, version int) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO snapshots (aggregate_id, state, version, created_at) VALUES ($1, $2, $3, NOW())
		 ON CONFLICT (aggregate_id) DO UPDATE SET state = $2, version = $3, created_at = NOW()`,
		aggregateID, data, version)
	return err
}

func (s *SnapshotStore) Latest(ctx context.Context, aggregateID string) (*Snapshot, error) {
	var snap Snapshot
	err := s.db.QueryRowContext(ctx,
		`SELECT aggregate_id, state, version, created_at FROM snapshots WHERE aggregate_id = $1`, aggregateID).
		Scan(&snap.AggregateID, &snap.State, &snap.Version, &snap.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &snap, err
}

const SnapshotThreshold = 100

// Repository FindByID with snapshot support
func (r *EventSourcedOrderRepository) FindByIDWithSnapshot(ctx context.Context, id string) (*domain.Order, error) {
	// Try a snapshot first
	snapshot, err := r.snapshots.Latest(ctx, id)
	if err != nil {
		return nil, err
	}

	fromVersion := 0
	if snapshot != nil {
		fromVersion = snapshot.Version
	}
	stored, err := r.store.GetEventsAfterVersion(ctx, id, fromVersion)
	if err != nil {
		return nil, err
	}
	if snapshot == nil && len(stored) == 0 {
		return nil, nil
	}

	// Reconstitute from snapshot + subsequent events
	var order *domain.Order
	if snapshot != nil {
		order = domain.OrderFromSnapshot(snapshot.State)
	} else {
		order = domain.NewEmptyOrder()
	}
	for _, s := range stored {
		event, err := deserializeEvent(s)
		if err != nil {
			return nil, err
		}
		order.ApplyForReplay(event)
	}

	// Take a new snapshot if many events have accumulated
	if len(stored) > SnapshotThreshold {
		_ = r.snapshots.Save(ctx, id, order.ToSnapshot(), order.Version())
	}
	return order, nil
}
```

## When to Use

### CQRS Benefits
- Different read/write scaling
- Optimized read models
- Complex domain logic separation
- Eventual consistency acceptable

### Event Sourcing Benefits
- Complete audit trail
- Temporal queries (state at any point)
- Event replay for debugging
- Rebuild read models from events

### When NOT to Use
- Simple CRUD applications
- Strong consistency required everywhere
- Small, simple domains
- Team unfamiliar with the patterns
