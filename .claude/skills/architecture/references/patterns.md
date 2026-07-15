# Architecture Patterns Reference

## Clean Architecture

### Layer Structure

```
internal/
├── domain/                    # Innermost - business logic
│   ├── entity.go              # Core business objects
│   ├── value_objects.go       # Immutable value types
│   ├── repository.go          # Interfaces (ports) only!
│   ├── services.go            # Domain services
│   └── errors.go              # Domain errors
│
├── application/               # Use cases
│   ├── use_cases.go           # Application services
│   ├── dto.go                 # Data transfer objects
│   ├── mapper.go              # Entity <-> DTO mapping
│   └── ports.go               # Ports for external services
│
├── infrastructure/            # External implementations
│   ├── postgres/              # Database implementations
│   ├── external/              # Third-party integrations
│   ├── cache/                 # Caching layer
│   └── config/                # Configuration
│
└── presentation/              # Outermost - delivery
    ├── http/                  # REST handlers
    ├── grpc/                  # gRPC servers
    └── cli/                   # CLI commands
```

### Dependency Rule

```
OUTER layers can depend on INNER layers
INNER layers NEVER depend on OUTER layers

✅ Handler → Use Case → Entity
✅ Repository Impl → Repository Interface
❌ Entity → Repository Implementation
❌ Use Case → Handler
```

### Implementation Example

```go
// Domain entity
type Order struct {
	id     string
	items  []OrderItem
	status OrderStatus
}

func NewOrder(items []OrderItem, newID func() string) (*Order, error) {
	if len(items) == 0 {
		return nil, &DomainError{Msg: "order must have items"}
	}
	return &Order{id: newID(), items: items, status: OrderPending}, nil
}

func (o *Order) Total() Money {
	sum := ZeroMoney("USD")
	for _, item := range o.items {
		sum = sum.Add(item.Subtotal())
	}
	return sum
}

func (o *Order) Confirm() error {
	if o.status != OrderPending {
		return &DomainError{Msg: "only pending orders can be confirmed"}
	}
	o.status = OrderConfirmed
	return nil
}

// Domain repository interface
type OrderRepository interface {
	Save(ctx context.Context, order *Order) error
	FindByID(ctx context.Context, id string) (*Order, error)
}

// Application use case
type CreateOrderUseCase struct {
	orders OrderRepository
	newID  func() string
}

func (uc *CreateOrderUseCase) Execute(ctx context.Context, dto CreateOrderDTO) (OrderResponseDTO, error) {
	items := make([]OrderItem, len(dto.Items))
	for i, it := range dto.Items {
		items[i] = NewOrderItem(it.ProductID, it.Quantity, it.Price)
	}
	order, err := NewOrder(items, uc.newID)
	if err != nil {
		return OrderResponseDTO{}, err
	}
	if err := uc.orders.Save(ctx, order); err != nil {
		return OrderResponseDTO{}, err
	}
	return OrderToDTO(order), nil
}

// Infrastructure repository implementation
type PostgresOrderRepository struct {
	db *sql.DB
}

func (r *PostgresOrderRepository) Save(ctx context.Context, order *Order) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO orders ...`, toPersistence(order)...)
	return err
}

func (r *PostgresOrderRepository) FindByID(ctx context.Context, id string) (*Order, error) {
	row := r.db.QueryRowContext(ctx, `SELECT * FROM orders WHERE id = $1`, id)
	return scanOrder(row)
}

// Presentation handler
type OrderHandler struct {
	createOrder *CreateOrderUseCase
}

func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var dto CreateOrderDTO
	json.NewDecoder(r.Body).Decode(&dto)
	resp, err := h.createOrder.Execute(r.Context(), dto)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, resp)
}
```

## Domain-Driven Design

### Building Blocks

```go
// Value Object — immutable, identity by value
type Money struct {
	amount   int64
	currency string
}

func NewMoney(amount int64, currency string) (Money, error) {
	if amount < 0 {
		return Money{}, errors.New("amount cannot be negative")
	}
	return Money{amount: amount, currency: currency}, nil
}

func (m Money) Add(other Money) Money {
	m.ensureSameCurrency(other)
	return Money{amount: m.amount + other.amount, currency: m.currency}
}

func (m Money) Equals(other Money) bool { return m == other } // structural equality

// Entity — identity + lifecycle; the aggregate root controls access to items.
type Order struct {
	id     OrderID
	items  []OrderItem
	status OrderStatus
}

func (o *Order) Items() []OrderItem { return slices.Clone(o.items) }

func (o *Order) AddItem(productID ProductID, quantity int, price Money) error {
	if o.status != OrderDraft {
		return &DomainError{Msg: "cannot modify non-draft order"}
	}
	o.items = append(o.items, NewOrderItem(productID, quantity, price))
	return nil
}

// Domain event
type OrderCreatedEvent struct {
	OrderID    OrderID
	CustomerID CustomerID
	Total      Money
	occurredOn time.Time
}

func (OrderCreatedEvent) EventType() string       { return "ORDER_CREATED" }
func (e OrderCreatedEvent) OccurredOn() time.Time  { return e.occurredOn }

// Domain service — cross-entity logic
type PricingService struct {
	policies []DiscountPolicy
}

func (s *PricingService) CalculateFinalPrice(order *Order, customer *Customer) Money {
	price := order.Total()
	for _, policy := range s.policies {
		if policy.IsApplicable(order, customer) {
			price = policy.Apply(price)
		}
	}
	return price
}
```

### Bounded Contexts

```
┌─────────────────────────────────────────────────────────────┐
│                      E-Commerce System                       │
├─────────────────┬─────────────────┬─────────────────────────┤
│   Ordering BC   │   Shipping BC   │    Inventory BC         │
│                 │                 │                         │
│  • Order        │  • Shipment     │  • Product              │
│  • OrderItem    │  • Carrier      │  • Stock                │
│  • Customer     │  • Address      │  • Warehouse            │
│    (snapshot)   │  • Package      │  • Location             │
└────────┬────────┴────────┬────────┴────────────┬────────────┘
         └────── Events ───┴────── Events ────────┘
```

### Anti-Corruption Layer

```go
// Translate between bounded contexts
type InventoryACL struct {
	inventory InventoryClient
}

func (l *InventoryACL) GetProductForOrdering(ctx context.Context, productID string) (OrderingProduct, error) {
	inv, err := l.inventory.GetProduct(ctx, productID)
	if err != nil {
		return OrderingProduct{}, err
	}
	// Translate to the Ordering context's concept
	price, _ := NewMoney(inv.Price, inv.Currency)
	return NewOrderingProduct(inv.ID, inv.Name, price, inv.AvailableQuantity > 0), nil
}
```

## CQRS + Event Sourcing

### CQRS Pattern

```go
// Command side — writes
type CommandHandler[T any] interface {
	Execute(ctx context.Context, command T) error
}

type CreateOrderHandler struct {
	orders OrderRepository
}

func (h *CreateOrderHandler) Execute(ctx context.Context, command CreateOrderCommand) error {
	order, err := NewOrder(command.CustomerID, command.Items)
	if err != nil {
		return err
	}
	return h.orders.Save(ctx, order)
}

// Query side — reads
type QueryHandler[T, R any] interface {
	Execute(ctx context.Context, query T) (R, error)
}

type GetOrderDetailsHandler struct {
	readDB *sql.DB
}

func (h *GetOrderDetailsHandler) Execute(ctx context.Context, query GetOrderDetailsQuery) (OrderDetails, error) {
	var details OrderDetails
	err := h.readDB.QueryRowContext(ctx, `SELECT * FROM order_details_view WHERE id = $1`, query.OrderID).Scan(&details)
	return details, err
}
```

### Event Sourcing

```go
// Store events as the source of truth
type DomainEvent interface {
	EventType() string
	OccurredOn() time.Time
	AggregateID() string
}

type Order struct {
	AggregateRoot
	id     string
	status OrderStatus
	items  []OrderItem
}

func NewOrder(customerID string, items []OrderItem, newID func() string) *Order {
	o := &Order{}
	o.when = o.applyEvent
	o.Apply(OrderCreatedEvent{OrderID: newID(), CustomerID: customerID, Items: items})
	return o
}

func (o *Order) Confirm() error {
	if o.status != OrderPending {
		return errors.New("cannot confirm non-pending order")
	}
	o.Apply(OrderConfirmedEvent{OrderID: o.id})
	return nil
}

// applyEvent rebuilds state (used for both new events and replay).
func (o *Order) applyEvent(event DomainEvent) {
	switch e := event.(type) {
	case OrderCreatedEvent:
		o.id = e.OrderID
		o.items = e.Items
		o.status = OrderPending
	case OrderConfirmedEvent:
		o.status = OrderConfirmed
	}
}

// Event store
type EventStore interface {
	Save(ctx context.Context, events []DomainEvent) error
	GetEvents(ctx context.Context, aggregateID string) ([]DomainEvent, error)
}

// Rebuild an aggregate from its events
func LoadOrder(ctx context.Context, id string, store EventStore) (*Order, error) {
	events, err := store.GetEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	o := &Order{}
	o.when = o.applyEvent
	for _, event := range events {
		o.applyEvent(event)
	}
	return o, nil
}
```

## Microservices

### Service Structure

```
services/
├── order-service/
│   ├── cmd/server/main.go
│   ├── internal/
│   │   ├── domain/
│   │   ├── application/
│   │   ├── infrastructure/
│   │   └── api/
│   ├── Dockerfile
│   └── go.mod
├── inventory-service/
├── payment-service/
└── notification-service/
```

### Inter-Service Communication

```go
// Synchronous — REST/gRPC client
type ProductServiceClient struct {
	http    HTTPClient
	breaker *CircuitBreaker
	baseURL string
}

func (c *ProductServiceClient) GetProduct(ctx context.Context, id string) (Product, error) {
	var product Product
	err := c.breaker.Execute(func() error {
		return c.http.GetJSON(ctx, c.baseURL+"/products/"+id, nil, &product)
	})
	return product, err
}

// Asynchronous — events
type OrderEventPublisher struct {
	broker MessageBroker
}

func (p *OrderEventPublisher) PublishOrderCreated(ctx context.Context, order Order) error {
	return p.broker.Publish(ctx, "order.created", map[string]any{
		"orderId":    order.ID,
		"customerId": order.CustomerID,
		"items":      order.Items,
		"total":      order.Total(),
	})
}

// Event consumer
type OrderEventsConsumer struct {
	notifications NotificationService
}

func (c *OrderEventsConsumer) OnOrderCreated(ctx context.Context, event OrderCreatedEvent) error {
	return c.notifications.SendOrderConfirmation(ctx, event)
}
```

### Saga Pattern (Distributed Transactions)

```go
type SagaStep struct {
	Name       string
	Execute    func(ctx context.Context, sc *SagaContext) error
	Compensate func(ctx context.Context, sc *SagaContext) error
}

type CreateOrderSaga struct {
	inventory InventoryClient
	payment   PaymentClient
	orders    OrderRepository
}

func (s *CreateOrderSaga) steps() []SagaStep {
	return []SagaStep{
		{
			Name:       "reserve_inventory",
			Execute:    func(ctx context.Context, sc *SagaContext) error { id, err := s.inventory.Reserve(ctx, sc.Items); sc.ReservationID = id; return err },
			Compensate: func(ctx context.Context, sc *SagaContext) error { return s.inventory.CancelReservation(ctx, sc.ReservationID) },
		},
		{
			Name:       "process_payment",
			Execute:    func(ctx context.Context, sc *SagaContext) error { id, err := s.payment.Charge(ctx, sc.CustomerID, sc.Total); sc.PaymentID = id; return err },
			Compensate: func(ctx context.Context, sc *SagaContext) error { return s.payment.Refund(ctx, sc.PaymentID) },
		},
		{
			Name:       "confirm_order",
			Execute:    func(ctx context.Context, sc *SagaContext) error { return s.orders.Confirm(ctx, sc.OrderID) },
			Compensate: func(ctx context.Context, sc *SagaContext) error { return s.orders.Cancel(ctx, sc.OrderID) },
		},
	}
}

func (s *CreateOrderSaga) Execute(ctx context.Context, command CreateOrderCommand) (SagaResult, error) {
	sc := &SagaContext{OrderID: command.OrderID, CustomerID: command.CustomerID, Items: command.Items, Total: command.Total}
	var completed []SagaStep
	for _, step := range s.steps() {
		if err := step.Execute(ctx, sc); err != nil {
			// Compensate in reverse order
			for i := len(completed) - 1; i >= 0; i-- {
				if cerr := completed[i].Compensate(ctx, sc); cerr != nil {
					log.Printf("compensation failed for %s: %v", completed[i].Name, cerr)
				}
			}
			return SagaResult{Success: false, Error: err.Error()}, nil
		}
		completed = append(completed, step)
	}
	return SagaResult{Success: true}, nil
}
```

### API Gateway

```go
type RouteConfig struct {
	Path       string
	Service    string
	Middleware []func(http.Handler) http.Handler
}

func routes(auth, rateLimit func(http.Handler) http.Handler) []RouteConfig {
	return []RouteConfig{
		{Path: "/api/users/", Service: "user-service", Middleware: []func(http.Handler) http.Handler{auth, rateLimit}},
		{Path: "/api/orders/", Service: "order-service", Middleware: []func(http.Handler) http.Handler{auth, rateLimit}},
		{Path: "/api/products/", Service: "product-service", Middleware: []func(http.Handler) http.Handler{rateLimit}}, // public
	}
}
```

## Pattern Selection Guide

| Scenario | Recommended Pattern |
|----------|-------------------|
| Simple CRUD app | Layered Architecture |
| Complex business rules | Clean/Hexagonal + DDD |
| Large team (10+ devs) | Microservices |
| High read/write asymmetry | CQRS |
| Audit requirements | Event Sourcing |
| Async workflows | Event-Driven Architecture |
| Medium complexity, single team | Modular Monolith |
