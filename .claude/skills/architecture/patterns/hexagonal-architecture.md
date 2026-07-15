---
name: hexagonal-architecture
description: "Ports and Adapters: the domain core defines ports as interfaces and adapters implement them, isolating business logic from I/O. Use when you want the domain testable without infrastructure. States interface ownership the Go-idiomatic way (the core defines the port)."
phase: [design]
category: architecture/patterns
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Hexagonal Architecture (Ports & Adapters)

## Overview

Hexagonal Architecture, also known as Ports and Adapters, isolates the
application core from external concerns through well-defined interfaces.
Go's implicit interfaces make ports and adapters especially clean: the
core defines ports as interfaces, and adapters satisfy them without
importing the adapter package.

## Core Concepts

```
                    Driving Adapters (Primary)
                           │
            ┌──────────────┼──────────────┐
            │              │              │
            ▼              ▼              ▼
       ┌─────────┐   ┌─────────┐   ┌─────────┐
       │  HTTP   │   │  CLI    │   │  Events │
       │ Adapter │   │ Adapter │   │ Adapter │
       └────┬────┘   └────┬────┘   └────┬────┘
            │             │             │
            └──────┬──────┴──────┬──────┘
                   │             │
              ┌────▼─────────────▼────┐
              │    Driving Ports      │
              │    (Input Ports)      │
              ├───────────────────────┤
              │                       │
              │    APPLICATION        │
              │       CORE            │
              │    (Domain Logic)     │
              │                       │
              ├───────────────────────┤
              │    Driven Ports       │
              │   (Output Ports)      │
              └────┬─────────────┬────┘
                   │             │
            ┌──────┴──────┬──────┴──────┐
            │             │             │
       ┌────▼────┐   ┌────▼────┐   ┌────▼────┐
       │Database │   │  Email  │   │ Payment │
       │ Adapter │   │ Adapter │   │ Adapter │
       └─────────┘   └─────────┘   └─────────┘
            │              │              │
            ▼              ▼              ▼
                  Driven Adapters (Secondary)
```

## Directory Structure

```
internal/
├── core/                          # Application core
│   ├── domain/
│   │   ├── order.go               # Entities
│   │   ├── money.go               # Value objects
│   │   └── pricing.go             # Domain services
│   │
│   ├── port/
│   │   ├── driving.go             # Input ports (use case interfaces)
│   │   └── driven.go              # Output ports (repo, gateway, notifier)
│   │
│   └── application/               # Use case implementations
│       ├── create_order.go
│       ├── get_order.go
│       └── cancel_order.go
│
└── adapter/                       # All adapters
    ├── driving/                   # Primary adapters (input)
    │   ├── http/
    │   │   └── order_handler.go
    │   ├── grpc/
    │   │   └── server.go
    │   ├── cli/
    │   │   └── commands.go
    │   └── events/
    │       └── order_handler.go
    │
    └── driven/                    # Secondary adapters (output)
        ├── postgres/
        │   └── order_repository.go
        ├── mongodb/
        │   └── order_repository.go
        ├── payment/
        │   ├── stripe.go
        │   └── paypal.go
        ├── notification/
        │   ├── email.go
        │   └── sms.go
        └── messaging/
            └── rabbitmq.go
```

## Implementation

### Driving Port (Input Port)

```go
// internal/core/port/driving.go
package port

type CreateOrderPort interface {
	Execute(ctx context.Context, command CreateOrderCommand) (OrderResult, error)
}

type CreateOrderCommand struct {
	CustomerID      string
	Items           []CommandItem
	ShippingAddress Address
}

type CommandItem struct {
	ProductID string
	Quantity  int
}

type OrderResult struct {
	OrderID string
	Total   int64
	Status  string
}
```

### Driven Port (Output Port)

```go
// internal/core/port/driven.go
package port

type OrderRepositoryPort interface {
	Save(ctx context.Context, order *domain.Order) error
	FindByID(ctx context.Context, id string) (*domain.Order, error)
	FindByCustomerID(ctx context.Context, customerID string) ([]*domain.Order, error)
	NextID() string
}

type PaymentGatewayPort interface {
	Charge(ctx context.Context, params ChargeParams) (ChargeResult, error)
	Refund(ctx context.Context, chargeID string, amount int64) (RefundResult, error)
}

type ChargeParams struct {
	Amount      int64
	Currency    string
	CustomerID  string
	Description string
}

type ChargeResult struct {
	ChargeID string
	Status   string // "succeeded" | "pending" | "failed"
	Amount   int64
}
```

### Application Service (Use Case Implementation)

```go
// internal/core/application/create_order.go
package application

// CreateOrderService satisfies port.CreateOrderPort.
type CreateOrderService struct {
	orders    port.OrderRepositoryPort
	products  port.ProductRepositoryPort
	payment   port.PaymentGatewayPort
	publisher port.EventPublisherPort
}

func (s *CreateOrderService) Execute(ctx context.Context, command port.CreateOrderCommand) (port.OrderResult, error) {
	// 1. Fetch products and validate
	orderItems := make([]domain.OrderItem, 0, len(command.Items))
	for _, item := range command.Items {
		product, err := s.products.FindByID(ctx, item.ProductID)
		if err != nil {
			return port.OrderResult{}, err
		}
		if product == nil {
			return port.OrderResult{}, &ProductNotFoundError{ProductID: item.ProductID}
		}
		orderItems = append(orderItems, domain.NewOrderItem(product, item.Quantity))
	}

	// 2. Create the domain entity
	order, err := domain.NewOrder(s.orders.NextID(), command.CustomerID, orderItems, command.ShippingAddress)
	if err != nil {
		return port.OrderResult{}, err
	}

	// 3. Process payment
	total := order.Total()
	result, err := s.payment.Charge(ctx, port.ChargeParams{
		Amount:      total.Amount(),
		Currency:    total.Currency(),
		CustomerID:  command.CustomerID,
		Description: "Order " + order.ID,
	})
	if err != nil {
		return port.OrderResult{}, err
	}
	if result.Status == "failed" {
		return port.OrderResult{}, &PaymentFailedError{Result: result}
	}
	order.MarkAsPaid(result.ChargeID)

	// 4. Persist
	if err := s.orders.Save(ctx, order); err != nil {
		return port.OrderResult{}, err
	}

	// 5. Publish events
	s.publisher.Publish(ctx, port.Event{
		Type: "ORDER_CREATED",
		Payload: map[string]any{
			"orderId":    order.ID,
			"customerId": order.CustomerID,
			"total":      total.Amount(),
		},
	})

	return port.OrderResult{OrderID: order.ID, Total: total.Amount(), Status: order.Status().String()}, nil
}
```

### Driving Adapter (HTTP Handler)

```go
// internal/adapter/driving/http/order_handler.go
package http

type OrderHandler struct {
	createOrder port.CreateOrderPort
	getOrder    port.GetOrderPort
}

func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}

	// Transform the HTTP request into a port command
	items := make([]port.CommandItem, len(req.Items))
	for i, item := range req.Items {
		items[i] = port.CommandItem{ProductID: item.ProductID, Quantity: item.Quantity}
	}
	command := port.CreateOrderCommand{
		CustomerID: req.CustomerID,
		Items:      items,
		ShippingAddress: domain.Address{
			Street:  req.Shipping.Street,
			City:    req.Shipping.City,
			ZipCode: req.Shipping.ZipCode,
			Country: req.Shipping.Country,
		},
	}

	result, err := h.createOrder.Execute(r.Context(), command)
	if err != nil {
		writeError(w, err)
		return
	}

	// Transform the port result into an HTTP response
	writeJSON(w, http.StatusCreated, OrderResponse{
		OrderID: result.OrderID,
		Total:   result.Total,
		Status:  result.Status,
	})
}

func (h *OrderHandler) FindOne(w http.ResponseWriter, r *http.Request) {
	result, err := h.getOrder.Execute(r.Context(), port.GetOrderQuery{OrderID: r.PathValue("id")})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, OrderResponse{OrderID: result.OrderID, Total: result.Total, Status: result.Status})
}
```

### Driven Adapter (Repository)

```go
// internal/adapter/driven/postgres/order_repository.go
package postgres

// PostgresOrderRepository satisfies port.OrderRepositoryPort.
type PostgresOrderRepository struct {
	pool  *pgxpool.Pool
	newID func() string
}

func (r *PostgresOrderRepository) Save(ctx context.Context, order *domain.Order) error {
	data := toPersistence(order)

	_, err := r.pool.Exec(ctx,
		`INSERT INTO orders (id, customer_id, status, total_amount, total_currency, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (id) DO UPDATE SET status = $3, total_amount = $4, updated_at = NOW()`,
		data.ID, data.CustomerID, data.Status, data.TotalAmount, data.TotalCurrency, data.CreatedAt)
	if err != nil {
		return err
	}

	for _, item := range data.Items {
		_, err := r.pool.Exec(ctx,
			`INSERT INTO order_items (id, order_id, product_id, quantity, price)
			 VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`,
			item.ID, data.ID, item.ProductID, item.Quantity, item.Price)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *PostgresOrderRepository) FindByID(ctx context.Context, id string) (*domain.Order, error) {
	row := r.pool.QueryRow(ctx, `SELECT * FROM orders WHERE id = $1`, id)
	orderRec, err := scanOrder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(ctx, `SELECT * FROM order_items WHERE order_id = $1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := scanItems(rows)
	if err != nil {
		return nil, err
	}
	return toDomain(orderRec, items), nil
}

func (r *PostgresOrderRepository) FindByCustomerID(ctx context.Context, customerID string) ([]*domain.Order, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT o.*, json_agg(oi.*) AS items
		 FROM orders o LEFT JOIN order_items oi ON o.id = oi.order_id
		 WHERE o.customer_id = $1 GROUP BY o.id ORDER BY o.created_at DESC`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrdersWithItems(rows)
}

func (r *PostgresOrderRepository) NextID() string { return r.newID() }
```

### Driven Adapter (Payment Gateway)

```go
// internal/adapter/driven/payment/stripe.go
package payment

// StripePaymentAdapter satisfies port.PaymentGatewayPort.
type StripePaymentAdapter struct {
	client *stripe.Client
}

func NewStripeAdapter(apiKey string) *StripePaymentAdapter {
	return &StripePaymentAdapter{client: stripe.NewClient(apiKey)}
}

func (a *StripePaymentAdapter) Charge(ctx context.Context, params port.ChargeParams) (port.ChargeResult, error) {
	intent, err := a.client.PaymentIntents.New(ctx, &stripe.PaymentIntentParams{
		Amount:      params.Amount, // already in minor units (cents)
		Currency:    strings.ToLower(params.Currency),
		Customer:    params.CustomerID,
		Description: params.Description,
		Confirm:     true,
	})
	if err != nil {
		return port.ChargeResult{ChargeID: "", Status: "failed", Amount: params.Amount}, nil
	}
	status := "pending"
	if intent.Status == "succeeded" {
		status = "succeeded"
	}
	return port.ChargeResult{ChargeID: intent.ID, Status: status, Amount: params.Amount}, nil
}

func (a *StripePaymentAdapter) Refund(ctx context.Context, chargeID string, amount int64) (port.RefundResult, error) {
	refund, err := a.client.Refunds.New(ctx, &stripe.RefundParams{PaymentIntent: chargeID, Amount: amount})
	if err != nil {
		return port.RefundResult{}, err
	}
	status := "failed"
	if refund.Status == "succeeded" {
		status = "succeeded"
	}
	return port.RefundResult{RefundID: refund.ID, Status: status, Amount: refund.Amount}, nil
}
```

## Wiring It Together

```go
// cmd/api/main.go — compose the core with concrete adapters.
func main() {
	cfg := config.Load()
	pool := mustOpenPool(cfg.DatabaseURL)

	// Driven adapters (satisfy the driven ports)
	orderRepo := &postgres.PostgresOrderRepository{Pool: pool, NewID: uuid.NewString}
	productRepo := postgres.NewProductRepository(pool)
	paymentGateway := payment.NewStripeAdapter(cfg.StripeKey)
	publisher := messaging.NewRabbitPublisher(cfg.AMQPURL)

	// Driving ports (use cases) depend only on the driven port interfaces
	createOrder := &application.CreateOrderService{
		Orders:    orderRepo,
		Products:  productRepo,
		Payment:   paymentGateway,
		Publisher: publisher,
	}

	// Driving adapter
	handler := &httpadapter.OrderHandler{CreateOrder: createOrder}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", handler.Create)
	mux.HandleFunc("GET /orders/{id}", handler.FindOne)
	http.ListenAndServe(":8080", mux)
}
```

## Key Differences from Clean Architecture

| Aspect | Clean Architecture | Hexagonal |
|--------|-------------------|-----------|
| Focus | Layers | Ports & Adapters |
| Terminology | Use Cases | Driving/Driven Ports |
| Structure | Concentric circles | Hexagon with adapters |
| Emphasis | Dependency direction | System boundaries |

## Benefits

| Benefit | Description |
|---------|-------------|
| Testability | Core can be tested without adapters |
| Flexibility | Swap adapters without changing the core |
| Clarity | Clear system boundaries |
| Independence | Framework/infrastructure agnostic |
