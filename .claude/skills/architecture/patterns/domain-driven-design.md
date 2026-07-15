---
name: domain-driven-design
description: "DDD strategic design (bounded contexts, ubiquitous language, context maps) and tactical patterns (entities, value objects, aggregates, repositories). Use when the domain itself is the hard part. Overkill for CRUD; do not impose it on a simple service."
phase: [design]
category: architecture/patterns
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Domain-Driven Design (DDD)

## Overview

DDD is an approach to software development that centers the
development on programming a domain model with a rich
understanding of the business processes.

## Strategic Design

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
│                 │                 │                         │
└────────┬────────┴────────┬────────┴────────────┬────────────┘
         │                 │                      │
         └────── Events ───┴────── Events ────────┘
```

In Go, each bounded context is naturally a separate package (or module),
which enforces the boundary at compile time.

### Context Mapping Patterns

```go
// 1. Shared Kernel — types shared between contexts
// sharedkernel/types.go
package sharedkernel

type (
	CustomerID string
	ProductID  string
)

type Money struct {
	Amount   int64 // minor units
	Currency string
}

// 2. Anti-Corruption Layer — translate external concepts
// ordering/infrastructure/inventory_acl.go
type InventoryAntiCorruptionLayer struct {
	inventory InventoryClient
}

func (l *InventoryAntiCorruptionLayer) GetProductForOrdering(ctx context.Context, productID string) (*ordering.Product, error) {
	// Fetch from the Inventory context
	inv, err := l.inventory.GetProduct(ctx, productID)
	if err != nil {
		return nil, err
	}
	// Translate to the Ordering context's Product
	return ordering.NewProduct(
		inv.ID,
		inv.Name,
		ordering.NewMoney(inv.Price, inv.Currency),
		inv.AvailableQuantity > 0,
	), nil
}

// 3. Published Language — well-documented events (a versioned contract)
// events/order_placed.go
type OrderPlacedEvent struct {
	EventType   string             `json:"eventType"` // "ORDER_PLACED"
	Version     string             `json:"version"`   // "1.0"
	OrderID     string             `json:"orderId"`
	CustomerID  string             `json:"customerId"`
	Items       []OrderPlacedItem  `json:"items"`
	TotalAmount int64              `json:"totalAmount"`
	Currency    string             `json:"currency"`
	PlacedAt    time.Time          `json:"placedAt"`
}

type OrderPlacedItem struct {
	ProductID       string `json:"productId"`
	Quantity        int    `json:"quantity"`
	PriceAtPurchase int64  `json:"priceAtPurchase"`
}
```

## Tactical Design

### Entities

```go
// domain/order.go
package domain

type OrderID string

func GenerateOrderID() OrderID { return OrderID(uuid.NewString()) }

// Order is an entity: it has identity and a lifecycle.
type Order struct {
	id         OrderID
	customerID CustomerID
	items      []OrderItem
	status     OrderStatus
	createdAt  time.Time
	events     []DomainEvent
}

// NewOrder is the factory that enforces invariants and raises an event.
func NewOrder(customerID CustomerID, items []OrderItem, now func() time.Time) (*Order, error) {
	if len(items) == 0 {
		return nil, &OrderMustHaveItemsError{}
	}
	order := &Order{
		id:         GenerateOrderID(),
		customerID: customerID,
		items:      items,
		status:     OrderPending,
		createdAt:  now(),
	}
	order.addEvent(NewOrderCreatedEvent(order.id, customerID, order.Total()))
	return order, nil
}

// ReconstituteOrder rebuilds an entity from persistence (no events, no validation).
func ReconstituteOrder(id OrderID, customerID CustomerID, items []OrderItem, status OrderStatus, createdAt time.Time) *Order {
	return &Order{id: id, customerID: customerID, items: items, status: status, createdAt: createdAt}
}

func (o *Order) ID() OrderID { return o.id }

func (o *Order) Total() Money {
	sum := ZeroMoney("USD")
	for _, item := range o.items {
		sum = sum.Add(item.Subtotal())
	}
	return sum
}

func (o *Order) Confirm() error {
	if err := o.ensureStatus(OrderPending, "confirm"); err != nil {
		return err
	}
	o.status = OrderConfirmed
	o.addEvent(NewOrderConfirmedEvent(o.id))
	return nil
}

func (o *Order) Ship(trackingNumber string) error {
	if err := o.ensureStatus(OrderConfirmed, "ship"); err != nil {
		return err
	}
	o.status = OrderShipped
	o.addEvent(NewOrderShippedEvent(o.id, trackingNumber))
	return nil
}

func (o *Order) Cancel(reason string) error {
	if o.status == OrderShipped {
		return &CannotCancelShippedOrderError{}
	}
	o.status = OrderCancelled
	o.addEvent(NewOrderCancelledEvent(o.id, reason))
	return nil
}

func (o *Order) ensureStatus(expected OrderStatus, action string) error {
	if o.status != expected {
		return &InvalidOrderStateError{Action: action, Actual: o.status, Expected: expected}
	}
	return nil
}

func (o *Order) addEvent(event DomainEvent) { o.events = append(o.events, event) }

func (o *Order) PullEvents() []DomainEvent {
	events := o.events
	o.events = nil
	return events
}
```

### Value Objects

```go
// domain/money.go — immutable, compared by value
type Money struct {
	amount   int64
	currency string
}

func NewMoney(amount int64, currency string) (Money, error) {
	if currency == "" {
		currency = "USD"
	}
	if amount < 0 {
		return Money{}, &InvalidMoneyError{Msg: "amount cannot be negative"}
	}
	return Money{amount: amount, currency: currency}, nil
}

func ZeroMoney(currency string) Money {
	if currency == "" {
		currency = "USD"
	}
	return Money{amount: 0, currency: currency}
}

func (m Money) Amount() int64    { return m.amount }
func (m Money) Currency() string { return m.currency }

func (m Money) Add(other Money) Money {
	m.ensureSameCurrency(other)
	return Money{amount: m.amount + other.amount, currency: m.currency}
}

func (m Money) Subtract(other Money) Money {
	m.ensureSameCurrency(other)
	return Money{amount: m.amount - other.amount, currency: m.currency}
}

func (m Money) Multiply(factor int64) Money {
	return Money{amount: m.amount * factor, currency: m.currency}
}

// Value objects are compared structurally (== works for comparable structs).
func (m Money) Equals(other Money) bool { return m == other }

func (m Money) ensureSameCurrency(other Money) {
	if m.currency != other.currency {
		panic(&CurrencyMismatchError{A: m.currency, B: other.currency})
	}
}

func (m Money) String() string {
	return fmt.Sprintf("%s %.2f", m.currency, float64(m.amount)/100)
}

// domain/email.go
type Email struct {
	value string
}

var emailRegex = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func NewEmail(value string) (Email, error) {
	if !emailRegex.MatchString(value) {
		return Email{}, &InvalidEmailError{Value: value}
	}
	return Email{value: strings.ToLower(value)}, nil
}

func (e Email) Value() string  { return e.value }
func (e Email) Domain() string { return strings.SplitN(e.value, "@", 2)[1] }
func (e Email) Equals(other Email) bool { return e.value == other.value }
func (e Email) String() string { return e.value }

// domain/address.go
type Address struct {
	Street, City, State, ZipCode, Country string
}

func NewAddress(props Address) (Address, error) {
	switch {
	case strings.TrimSpace(props.Street) == "":
		return Address{}, &InvalidAddressError{Msg: "street is required"}
	case strings.TrimSpace(props.City) == "":
		return Address{}, &InvalidAddressError{Msg: "city is required"}
	case strings.TrimSpace(props.ZipCode) == "":
		return Address{}, &InvalidAddressError{Msg: "zip code is required"}
	case strings.TrimSpace(props.Country) == "":
		return Address{}, &InvalidAddressError{Msg: "country is required"}
	}
	return Address{
		Street:  strings.TrimSpace(props.Street),
		City:    strings.TrimSpace(props.City),
		State:   strings.TrimSpace(props.State),
		ZipCode: strings.TrimSpace(props.ZipCode),
		Country: strings.TrimSpace(props.Country),
	}, nil
}

func (a Address) Equals(other Address) bool { return a == other }

func (a Address) Format() string {
	return fmt.Sprintf("%s, %s, %s %s, %s", a.Street, a.City, a.State, a.ZipCode, a.Country)
}
```

### Aggregates

```go
// domain/order_aggregate.go
// Order is the Aggregate Root; OrderItem is an entity within the aggregate.
// Order controls all access to its OrderItems.

const MaxOrderTotal = 1_000_000 // in minor units

func (o *Order) Items() []OrderItem {
	return slices.Clone(o.items) // return a copy; no external mutation
}

func (o *Order) AddItem(productID ProductID, quantity int, price Money) error {
	// Validate at the aggregate-root level
	if o.status != OrderDraft {
		return &CannotModifyNonDraftOrderError{}
	}

	// Merge with an existing line if present
	for i := range o.items {
		if o.items[i].ProductID() == productID {
			o.items[i].IncreaseQuantity(quantity)
			return o.checkTotalInvariant()
		}
	}
	o.items = append(o.items, NewOrderItem(productID, quantity, price))
	return o.checkTotalInvariant()
}

func (o *Order) RemoveItem(productID ProductID) error {
	if o.status != OrderDraft {
		return &CannotModifyNonDraftOrderError{}
	}
	idx := slices.IndexFunc(o.items, func(i OrderItem) bool { return i.ProductID() == productID })
	if idx == -1 {
		return &ItemNotInOrderError{ProductID: productID}
	}
	o.items = slices.Delete(o.items, idx, idx+1)
	return nil
}

// Invariant: the order total must not exceed the limit.
func (o *Order) checkTotalInvariant() error {
	if o.Total().Amount() > MaxOrderTotal {
		return &OrderTotalExceedsLimitError{}
	}
	return nil
}
```

### Domain Services

```go
// domain/pricing.go
// A domain service holds stateless logic that doesn't belong to a single entity.
type PricingService struct {
	policies []DiscountPolicy
}

func (s *PricingService) CalculateFinalPrice(order *Order, customer *Customer) Money {
	price := order.Total()
	for _, policy := range s.policies {
		if policy.IsApplicable(order, customer) {
			price = policy.Apply(price, order, customer)
		}
	}
	return price
}

// domain/discount_policy.go
type DiscountPolicy interface {
	IsApplicable(order *Order, customer *Customer) bool
	Apply(price Money, order *Order, customer *Customer) Money
}

type VIPDiscountPolicy struct{}

func (VIPDiscountPolicy) IsApplicable(_ *Order, customer *Customer) bool { return customer.IsVIP }
func (VIPDiscountPolicy) Apply(price Money, _ *Order, _ *Customer) Money {
	return percentOff(price, 10) // 10% discount
}

type BulkOrderDiscountPolicy struct{}

func (BulkOrderDiscountPolicy) IsApplicable(order *Order, _ *Customer) bool { return order.ItemCount() > 10 }
func (BulkOrderDiscountPolicy) Apply(price Money, _ *Order, _ *Customer) Money {
	return percentOff(price, 5) // 5% discount
}

type FirstOrderDiscountPolicy struct {
	orders OrderRepository
}

func (FirstOrderDiscountPolicy) IsApplicable(_ *Order, customer *Customer) bool { return customer.OrderCount == 0 }
func (FirstOrderDiscountPolicy) Apply(price Money, _ *Order, _ *Customer) Money {
	return percentOff(price, 15) // 15% discount for the first order
}

func percentOff(price Money, percent int64) Money {
	return Money{amount: price.amount * (100 - percent) / 100, currency: price.currency}
}
```

### Domain Events

```go
// domain/events.go
type DomainEvent interface {
	EventType() string
	OccurredOn() time.Time
}

type OrderCreatedEvent struct {
	OrderID    OrderID
	CustomerID CustomerID
	Total      Money
	occurredOn time.Time
}

func NewOrderCreatedEvent(orderID OrderID, customerID CustomerID, total Money) OrderCreatedEvent {
	return OrderCreatedEvent{OrderID: orderID, CustomerID: customerID, Total: total, occurredOn: time.Now()}
}

func (OrderCreatedEvent) EventType() string      { return "ORDER_CREATED" }
func (e OrderCreatedEvent) OccurredOn() time.Time { return e.occurredOn }

// application/order_created_handler.go
type OrderCreatedHandler struct {
	emails    EmailService
	inventory InventoryService
	analytics AnalyticsService
}

func (h *OrderCreatedHandler) Handle(ctx context.Context, event OrderCreatedEvent) error {
	// Run independent side effects concurrently.
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return h.emails.SendOrderConfirmation(ctx, event.CustomerID, event.OrderID) })
	g.Go(func() error { return h.inventory.ReserveItems(ctx, event.OrderID) })
	g.Go(func() error { return h.analytics.TrackOrderCreated(ctx, event) })
	return g.Wait()
}
```

### Repository Pattern

```go
// domain/repository.go — interface lives in the domain layer
type OrderRepository interface {
	NextID() OrderID
	Save(ctx context.Context, order *Order) error
	FindByID(ctx context.Context, id OrderID) (*Order, error)
	FindByCustomerID(ctx context.Context, customerID CustomerID) ([]*Order, error)
}

// infrastructure/postgres_order_repository.go
type PostgresOrderRepository struct {
	db *sql.DB
}

func (r *PostgresOrderRepository) NextID() OrderID { return GenerateOrderID() }

func (r *PostgresOrderRepository) Save(ctx context.Context, order *Order) error {
	// Unit-of-work: persist the aggregate atomically in one transaction.
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit

	_, err = tx.ExecContext(ctx,
		`INSERT INTO orders (id, customer_id, status, created_at)
		 VALUES ($1, $2, $3, $4) ON CONFLICT (id) DO UPDATE SET status = $3`,
		order.ID(), order.customerID, order.status, order.createdAt)
	if err != nil {
		return err
	}

	for _, item := range order.Items() {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO order_items (id, order_id, product_id, quantity, price)
			 VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`,
			item.ID(), order.ID(), item.ProductID(), item.Quantity(), item.Price().Amount())
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *PostgresOrderRepository) FindByID(ctx context.Context, id OrderID) (*Order, error) {
	orderRow := r.db.QueryRowContext(ctx, `SELECT * FROM orders WHERE id = $1`, id)
	rec, err := scanOrder(orderRow)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT * FROM order_items WHERE order_id = $1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := scanItems(rows)
	if err != nil {
		return nil, err
	}
	return toDomain(rec, items), nil
}
```

### Specification Pattern

```go
// domain/specification.go
type Specification[T any] interface {
	IsSatisfiedBy(entity T) bool
	And(other Specification[T]) Specification[T]
	Or(other Specification[T]) Specification[T]
	Not() Specification[T]
}

// base embeds the predicate and provides the combinators.
type base[T any] struct {
	predicate func(T) bool
}

func spec[T any](predicate func(T) bool) base[T] { return base[T]{predicate: predicate} }

func (b base[T]) IsSatisfiedBy(entity T) bool { return b.predicate(entity) }

func (b base[T]) And(other Specification[T]) Specification[T] {
	return spec(func(e T) bool { return b.IsSatisfiedBy(e) && other.IsSatisfiedBy(e) })
}

func (b base[T]) Or(other Specification[T]) Specification[T] {
	return spec(func(e T) bool { return b.IsSatisfiedBy(e) || other.IsSatisfiedBy(e) })
}

func (b base[T]) Not() Specification[T] {
	return spec(func(e T) bool { return !b.IsSatisfiedBy(e) })
}

// Concrete specifications
func OrderPending() Specification[*Order] {
	return spec(func(o *Order) bool { return o.status == OrderPending })
}

func OrderTotalAbove(threshold Money) Specification[*Order] {
	return spec(func(o *Order) bool { return o.Total().Amount() >= threshold.Amount() })
}

// Usage
threshold, _ := NewMoney(10000, "USD")
s := OrderPending().And(OrderTotalAbove(threshold))

var eligible []*Order
for _, order := range orders {
	if s.IsSatisfiedBy(order) {
		eligible = append(eligible, order)
	}
}
```

## Summary

| Concept | Purpose | Example |
|---------|---------|---------|
| Entity | Identity + Lifecycle | Order, User |
| Value Object | Immutable, no identity | Money, Email |
| Aggregate | Consistency boundary | Order + OrderItems |
| Domain Service | Cross-entity logic | PricingService |
| Domain Event | Notify state changes | OrderCreated |
| Repository | Persistence abstraction | OrderRepository |
| Factory | Complex creation | NewOrder() |
| Specification | Business rules as objects | OrderPending() |
