---
name: clean-architecture
description: "Concentric layers with dependencies pointing inward toward business logic; entities, use cases, adapters, and the dependency rule. Use when structuring a whole service or application. Compare hexagonal-architecture.md and layered-architecture.md before committing to one framing."
phase: [design]
category: architecture/patterns
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Clean Architecture

## Overview

Clean Architecture separates concerns into concentric layers,
with dependencies pointing inward toward business logic.

## Layer Structure

```
┌─────────────────────────────────────────────────────┐
│                    Frameworks                        │
│  ┌───────────────────────────────────────────────┐  │
│  │              Interface Adapters                │  │
│  │  ┌─────────────────────────────────────────┐  │  │
│  │  │           Application Layer              │  │  │
│  │  │  ┌───────────────────────────────────┐  │  │  │
│  │  │  │         Domain Layer              │  │  │  │
│  │  │  │    (Entities & Business Rules)    │  │  │  │
│  │  │  └───────────────────────────────────┘  │  │  │
│  │  └─────────────────────────────────────────┘  │  │
│  └───────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────┘
           Dependencies point INWARD →
```

## Directory Structure

```
internal/
├── domain/                    # Innermost — business logic (no external deps)
│   ├── order.go               # Entities
│   ├── user.go
│   ├── product.go
│   ├── money.go               # Value objects
│   ├── address.go
│   ├── repository.go          # Repository interfaces (ports) only!
│   ├── pricing.go             # Domain services
│   └── errors.go
│
├── application/               # Use cases
│   ├── order/
│   │   ├── create_order.go
│   │   ├── get_order.go
│   │   └── process_payment.go
│   ├── user/
│   │   ├── create_user.go
│   │   └── update_user.go
│   ├── dto.go
│   ├── mapper.go
│   └── ports.go               # Ports for external services (email, payment)
│
├── infrastructure/            # External implementations (adapters)
│   ├── postgres/
│   │   ├── order_repository.go
│   │   └── user_repository.go
│   ├── email/
│   │   └── sendgrid.go
│   ├── payment/
│   │   └── stripe.go
│   ├── cache/
│   │   └── redis.go
│   └── config/
│       └── database.go
│
└── presentation/              # Outermost — delivery
    ├── http/
    │   ├── order_handler.go
    │   ├── user_handler.go
    │   ├── middleware.go
    │   └── routes.go
    ├── grpc/
    │   └── server.go
    └── cli/
        └── commands.go
```

## Implementation Example

### Domain Layer (Entities)

```go
// internal/domain/order.go
package domain

type Order struct {
	ID         string
	CustomerID string
	items      []OrderItem
	status     OrderStatus
	CreatedAt  time.Time
}

// NewOrder is the factory that enforces invariants.
func NewOrder(customerID string, items []OrderItem, newID func() string, now func() time.Time) (*Order, error) {
	if len(items) == 0 {
		return nil, &DomainError{Msg: "order must have at least one item"}
	}
	return &Order{
		ID:         newID(),
		CustomerID: customerID,
		items:      items,
		status:     OrderPending,
		CreatedAt:  now(),
	}, nil
}

// Business logic lives on the entity.
func (o *Order) Total() Money {
	sum := ZeroMoney("USD")
	for _, item := range o.items {
		sum = sum.Add(item.Subtotal())
	}
	return sum
}

func (o *Order) Status() OrderStatus     { return o.status }
func (o *Order) Items() []OrderItem      { return slices.Clone(o.items) }

func (o *Order) AddItem(item OrderItem) error {
	if o.status != OrderPending {
		return &DomainError{Msg: "cannot modify non-pending order"}
	}
	o.items = append(o.items, item)
	return nil
}

func (o *Order) Confirm() error {
	if o.status != OrderPending {
		return &DomainError{Msg: "only pending orders can be confirmed"}
	}
	o.status = OrderConfirmed
	return nil
}

func (o *Order) Ship() error {
	if o.status != OrderConfirmed {
		return &DomainError{Msg: "only confirmed orders can be shipped"}
	}
	o.status = OrderShipped
	return nil
}

func (o *Order) Cancel() error {
	if o.status == OrderShipped {
		return &DomainError{Msg: "cannot cancel shipped order"}
	}
	o.status = OrderCancelled
	return nil
}
```

### Domain Layer (Value Objects)

```go
// internal/domain/money.go
package domain

// Money is an immutable value object (all methods return new values).
type Money struct {
	amount   int64 // minor units
	currency string
}

func NewMoney(amount int64, currency string) (Money, error) {
	if amount < 0 {
		return Money{}, &DomainError{Msg: "amount cannot be negative"}
	}
	return Money{amount: amount, currency: currency}, nil
}

func ZeroMoney(currency string) Money { return Money{amount: 0, currency: currency} }

func (m Money) Amount() int64    { return m.amount }
func (m Money) Currency() string { return m.currency }

func (m Money) Add(other Money) Money {
	m.ensureSameCurrency(other)
	return Money{amount: m.amount + other.amount, currency: m.currency}
}

func (m Money) Multiply(factor int64) Money {
	return Money{amount: m.amount * factor, currency: m.currency}
}

func (m Money) ensureSameCurrency(other Money) {
	if m.currency != other.currency {
		panic(&DomainError{Msg: "currency mismatch"})
	}
}
```

### Domain Layer (Repository Interface)

```go
// internal/domain/repository.go
package domain

// Interface only — no implementation details!
type OrderRepository interface {
	Save(ctx context.Context, order *Order) error
	FindByID(ctx context.Context, id string) (*Order, error)
	FindByCustomerID(ctx context.Context, customerID string) ([]*Order, error)
	Delete(ctx context.Context, id string) error
}
```

### Application Layer (Use Case)

```go
// internal/application/order/create_order.go
package order

type CreateOrderUseCase struct {
	orders    domain.OrderRepository
	products  domain.ProductRepository
	publisher application.EventPublisher
	newID     func() string
	now       func() time.Time
}

func (uc *CreateOrderUseCase) Execute(ctx context.Context, dto application.CreateOrderDTO) (application.OrderResponseDTO, error) {
	// 1. Validate products exist and have stock
	orderItems := make([]domain.OrderItem, 0, len(dto.Items))
	for _, item := range dto.Items {
		product, err := uc.products.FindByID(ctx, item.ProductID)
		if err != nil {
			return application.OrderResponseDTO{}, err
		}
		if product == nil {
			return application.OrderResponseDTO{}, fmt.Errorf("product %s not found", item.ProductID)
		}
		if !product.HasStock(item.Quantity) {
			return application.OrderResponseDTO{}, fmt.Errorf("insufficient stock for %s", product.Name)
		}
		orderItems = append(orderItems, domain.NewOrderItem(product, item.Quantity))
	}

	// 2. Create the order (domain logic)
	order, err := domain.NewOrder(dto.CustomerID, orderItems, uc.newID, uc.now)
	if err != nil {
		return application.OrderResponseDTO{}, err
	}

	// 3. Persist
	if err := uc.orders.Save(ctx, order); err != nil {
		return application.OrderResponseDTO{}, err
	}

	// 4. Publish an event
	uc.publisher.Publish(ctx, application.Event{
		Type:    "ORDER_CREATED",
		Payload: map[string]any{"orderId": order.ID, "customerId": order.CustomerID},
	})

	// 5. Return a DTO (not the entity!)
	return application.OrderToDTO(order), nil
}
```

### Infrastructure Layer (Repository Implementation)

```go
// internal/infrastructure/postgres/order_repository.go
package postgres

// PostgresOrderRepository satisfies domain.OrderRepository.
type PostgresOrderRepository struct {
	db *sql.DB
}

func NewOrderRepository(db *sql.DB) *PostgresOrderRepository {
	return &PostgresOrderRepository{db: db}
}

func (r *PostgresOrderRepository) Save(ctx context.Context, order *domain.Order) error {
	data := toPersistence(order)
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO orders (id, customer_id, status, created_at) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (id) DO UPDATE SET status = $3`,
		data.ID, data.CustomerID, data.Status, data.CreatedAt)
	return err
}

func (r *PostgresOrderRepository) FindByID(ctx context.Context, id string) (*domain.Order, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, customer_id, status, created_at FROM orders WHERE id = $1`, id)
	rec, err := scanOrder(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toDomain(rec), nil
}

func (r *PostgresOrderRepository) FindByCustomerID(ctx context.Context, customerID string) ([]*domain.Order, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, customer_id, status, created_at FROM orders WHERE customer_id = $1 ORDER BY created_at DESC`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []*domain.Order
	for rows.Next() {
		rec, err := scanOrderRows(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, toDomain(rec))
	}
	return orders, rows.Err()
}

func (r *PostgresOrderRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, id)
	return err
}
```

### Presentation Layer (Handler)

```go
// internal/presentation/http/order_handler.go
package http

type OrderHandler struct {
	create *order.CreateOrderUseCase
	get    *order.GetOrderUseCase
}

func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var dto application.CreateOrderDTO
	if err := json.NewDecoder(r.Body).Decode(&dto); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	resp, err := h.create.Execute(r.Context(), dto)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *OrderHandler) FindOne(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := h.get.Execute(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// routes.go
func (h *OrderHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders", h.Create)
	mux.HandleFunc("GET /orders/{id}", h.FindOne)
}
```

## Dependency Injection Setup

```go
// cmd/api/main.go — wire the layers explicitly at the composition root.
func main() {
	db := mustOpenDB(config.Load().DatabaseURL)

	// Bind interfaces to implementations
	orderRepo := postgres.NewOrderRepository(db)   // domain.OrderRepository
	productRepo := postgres.NewProductRepository(db) // domain.ProductRepository
	publisher := events.NewPublisher()

	createOrder := &order.CreateOrderUseCase{
		Orders:    orderRepo,
		Products:  productRepo,
		Publisher: publisher,
		NewID:     uuid.NewString,
		Now:       time.Now,
	}

	handler := &http.OrderHandler{Create: createOrder}
	mux := stdhttp.NewServeMux()
	handler.Register(mux)
	stdhttp.ListenAndServe(":8080", mux)
}
```

## The Dependency Rule

```
OUTER layers can depend on INNER layers
INNER layers NEVER depend on OUTER layers

✅ Handler → Use Case → Entity
✅ Repository Impl → Repository Interface
❌ Entity → Repository Implementation
❌ Use Case → Handler
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Testability | Business logic easily unit tested |
| Flexibility | Swap implementations without affecting the core |
| Maintainability | Clear separation of concerns |
| Independence | Framework/database-agnostic core |

## Rules Summary

1. **Dependencies point inward** — outer layers depend on inner, never the reverse
2. **Domain has no dependencies** — pure business logic only
3. **Use interfaces at boundaries** — define contracts (ports) in inner layers
4. **DTOs cross boundaries** — never expose domain entities
5. **Framework code in outer layers** — keep frameworks out of the domain
