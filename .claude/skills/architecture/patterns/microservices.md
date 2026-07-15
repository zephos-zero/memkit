---
name: microservices
description: "Structuring a system as independently deployable services: boundaries, communication, sagas, gateways, discovery, tracing. Use when weighing or building a distributed system. Read the `when to use` section first; most systems should stay a modular monolith."
phase: [design]
category: architecture/patterns
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Microservices Architecture

## Overview

Microservices architecture structures an application as a collection of
loosely coupled, independently deployable services organized around
business capabilities. Go is a popular choice for microservices thanks to
static binaries, fast startup, and first-class gRPC/HTTP support.

## Architecture Overview

```
┌──────────────────────────────────────────────────────────────────┐
│                        API Gateway                                │
│              (Routing, Auth, Rate Limiting)                       │
└─────────────┬──────────────┬──────────────┬─────────────────────┘
              │              │              │
    ┌─────────▼──────┐ ┌─────▼──────┐ ┌────▼───────┐
    │ User Service   │ │Order Service│ │Product Svc │
    │                │ │             │ │            │
    │  ┌──────────┐  │ │ ┌────────┐ │ │ ┌────────┐ │
    │  │ User DB  │  │ │ │Order DB│ │ │ │Prod DB │ │
    │  └──────────┘  │ │ └────────┘ │ │ └────────┘ │
    └───────┬────────┘ └─────┬──────┘ └──────┬─────┘
            │                │               │
            └────────────────┼───────────────┘
                             │
              ┌──────────────▼──────────────┐
              │       Message Broker         │
              │   (Events, Async Comm)       │
              └──────────────────────────────┘
```

## Service Design

### Service Structure

```
services/
├── user-service/
│   ├── cmd/
│   │   └── server/main.go
│   ├── internal/
│   │   ├── domain/           # entities, events
│   │   ├── application/      # commands, queries
│   │   ├── infrastructure/   # persistence, messaging
│   │   └── api/
│   │       ├── http/
│   │       └── grpc/
│   ├── Dockerfile
│   └── go.mod
│
├── order-service/
├── product-service/
├── payment-service/
└── notification-service/
```

### Service Implementation

```go
// order-service/internal/application/create_order.go
type CreateOrderHandler struct {
	orders    OrderRepository
	products  ProductServiceClient
	publisher EventPublisher
}

func (h *CreateOrderHandler) Execute(ctx context.Context, command CreateOrderCommand) (OrderResult, error) {
	// 1. Validate products exist via a sync call
	ids := make([]string, len(command.Items))
	for i, it := range command.Items {
		ids[i] = it.ProductID
	}
	products, err := h.products.GetProducts(ctx, ids)
	if err != nil {
		return OrderResult{}, err
	}
	byID := indexByID(products)

	// 2. Create the order
	items := make([]OrderItem, len(command.Items))
	for i, it := range command.Items {
		items[i] = NewOrderItem(byID[it.ProductID], it.Quantity)
	}
	order, err := NewOrder(command.CustomerID, items)
	if err != nil {
		return OrderResult{}, err
	}

	// 3. Save locally
	if err := h.orders.Save(ctx, order); err != nil {
		return OrderResult{}, err
	}

	// 4. Publish an event for other services
	err = h.publisher.Publish(ctx, OrderCreatedEvent{
		OrderID:    order.ID(),
		CustomerID: order.CustomerID(),
		Items:      order.Items(),
		Total:      order.Total(),
	})
	if err != nil {
		return OrderResult{}, err
	}
	return OrderResult{OrderID: order.ID()}, nil
}
```

## Communication Patterns

### Synchronous (REST/gRPC)

```go
// infrastructure/client/product_client.go
type ProductServiceClient struct {
	http    HTTPClient
	breaker *CircuitBreaker
	baseURL string
}

func (c *ProductServiceClient) GetProduct(ctx context.Context, productID string) (Product, error) {
	var product Product
	err := c.breaker.Execute(ctx, func() error {
		return c.http.GetJSON(ctx, c.baseURL+"/products/"+productID, nil, &product)
	})
	return product, err
}

func (c *ProductServiceClient) CheckStock(ctx context.Context, productID string, quantity int) (bool, error) {
	var resp struct {
		Available bool `json:"available"`
	}
	err := c.breaker.Execute(ctx, func() error {
		return c.http.GetJSON(ctx, c.baseURL+"/products/"+productID+"/stock",
			map[string]string{"quantity": strconv.Itoa(quantity)}, &resp)
	})
	return resp.Available, err
}
```

```protobuf
// Using gRPC — product.proto (unchanged across languages)
syntax = "proto3";
package product;

service ProductService {
  rpc GetProduct (GetProductRequest) returns (Product);
  rpc CheckStock (CheckStockRequest) returns (StockResponse);
}

message GetProductRequest {
  string product_id = 1;
}

message Product {
  string id = 1;
  string name = 2;
  double price = 3;
  int32 stock = 4;
}
```

```go
// A gRPC client uses the generated stub (protoc-gen-go-grpc).
type GRPCProductClient struct {
	client productpb.ProductServiceClient
}

func (c *GRPCProductClient) GetProduct(ctx context.Context, productID string) (Product, error) {
	resp, err := c.client.GetProduct(ctx, &productpb.GetProductRequest{ProductId: productID})
	if err != nil {
		return Product{}, err
	}
	return Product{ID: resp.Id, Name: resp.Name, Price: int64(resp.Price * 100), Stock: int(resp.Stock)}, nil
}
```

### Asynchronous (Events/Messages)

```go
// infrastructure/messaging/publisher.go
type RabbitMQEventPublisher struct {
	ch    *amqp.Channel
	newID func() string
}

func (p *RabbitMQEventPublisher) Publish(ctx context.Context, event DomainEvent) error {
	body, err := json.Marshal(map[string]any{
		"eventId":    p.newID(),
		"eventType":  event.EventType(),
		"occurredAt": time.Now().Format(time.RFC3339),
		"payload":    event,
	})
	if err != nil {
		return err
	}
	return p.ch.PublishWithContext(ctx,
		"domain_events",  // exchange
		event.EventType(), // routing key
		false, false,
		amqp.Publishing{ContentType: "application/json", Body: body, DeliveryMode: amqp.Persistent},
	)
}

// Event consumer in another service
// notification-service/internal/infrastructure/messaging/order_consumer.go
type OrderEventsConsumer struct {
	notifications NotificationService
}

// Consume dispatches messages by routing key to the right handler.
func (c *OrderEventsConsumer) Consume(ctx context.Context, deliveries <-chan amqp.Delivery) {
	for msg := range deliveries {
		switch msg.RoutingKey {
		case "order.created":
			var event OrderCreatedEvent
			json.Unmarshal(msg.Body, &event)
			c.notifications.SendOrderConfirmation(ctx, event.CustomerID, event.OrderID)
		case "order.shipped":
			var event OrderShippedEvent
			json.Unmarshal(msg.Body, &event)
			c.notifications.SendShippingNotification(ctx, event.CustomerID, event.TrackingNumber)
		}
		msg.Ack(false)
	}
}
```

## Saga Pattern (Distributed Transactions)

```go
// Choreography-based Saga:
// order-service publishes events, other services react.
//
// OrderCreated → PaymentService charges → PaymentCompleted
// PaymentCompleted → InventoryService reserves → InventoryReserved
// InventoryReserved → OrderService confirms → OrderConfirmed
//
// Compensation on failure:
// PaymentFailed → OrderService cancels → OrderCancelled
// InventoryFailed → PaymentService refunds → PaymentRefunded

// Orchestration-based Saga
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
			Name: "reserve_inventory",
			Execute: func(ctx context.Context, sc *SagaContext) error {
				res, err := s.inventory.Reserve(ctx, sc.Items)
				if err != nil {
					return err
				}
				sc.ReservationID = res.ReservationID
				return nil
			},
			Compensate: func(ctx context.Context, sc *SagaContext) error {
				return s.inventory.CancelReservation(ctx, sc.ReservationID)
			},
		},
		{
			Name: "process_payment",
			Execute: func(ctx context.Context, sc *SagaContext) error {
				res, err := s.payment.Charge(ctx, ChargeInput{CustomerID: sc.CustomerID, Amount: sc.Total})
				if err != nil {
					return err
				}
				sc.PaymentID = res.PaymentID
				return nil
			},
			Compensate: func(ctx context.Context, sc *SagaContext) error {
				return s.payment.Refund(ctx, sc.PaymentID)
			},
		},
		{
			Name: "confirm_order",
			Execute: func(ctx context.Context, sc *SagaContext) error {
				return s.orders.Confirm(ctx, sc.OrderID)
			},
			Compensate: func(ctx context.Context, sc *SagaContext) error {
				return s.orders.Cancel(ctx, sc.OrderID)
			},
		},
	}
}

func (s *CreateOrderSaga) Execute(ctx context.Context, command CreateOrderCommand) (SagaResult, error) {
	sc := &SagaContext{
		OrderID:    command.OrderID,
		CustomerID: command.CustomerID,
		Items:      command.Items,
		Total:      command.Total,
	}

	steps := s.steps()
	var completed []SagaStep

	for _, step := range steps {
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
	return SagaResult{Success: true, OrderID: sc.OrderID}, nil
}
```

## API Gateway

```go
// gateway/routes.go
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

// gateway/middleware/auth.go
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" {
			http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		claims, err := verifyToken(token)
		if err != nil {
			http.Error(w, `{"error":"Invalid token"}`, http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), userKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// gateway/middleware/ratelimit.go — token-bucket per user/IP
func RateLimitMiddleware(limiter *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := clientKey(r) // user ID or IP
			if !limiter.Allow(key, 100, time.Minute) {
				http.Error(w, `{"error":"rate limit exceeded"}`, http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
```

## Service Discovery

```go
// Using Consul for service discovery
type ConsulServiceDiscovery struct {
	consul *consulapi.Client
}

func (d *ConsulServiceDiscovery) Register(service ServiceInfo) error {
	return d.consul.Agent().ServiceRegister(&consulapi.AgentServiceRegistration{
		Name:    service.Name,
		ID:      service.InstanceID,
		Address: service.Host,
		Port:    service.Port,
		Check: &consulapi.AgentServiceCheck{
			HTTP:     fmt.Sprintf("http://%s:%d/health", service.Host, service.Port),
			Interval: "10s",
			Timeout:  "5s",
		},
	})
}

func (d *ConsulServiceDiscovery) Discover(serviceName string) ([]ServiceInstance, error) {
	entries, _, err := d.consul.Health().Service(serviceName, "", true, nil) // only healthy
	if err != nil {
		return nil, err
	}
	instances := make([]ServiceInstance, len(entries))
	for i, e := range entries {
		instances[i] = ServiceInstance{ID: e.Service.ID, Host: e.Service.Address, Port: e.Service.Port}
	}
	return instances, nil
}

func (d *ConsulServiceDiscovery) Deregister(instanceID string) error {
	return d.consul.Agent().ServiceDeregister(instanceID)
}
```

## Circuit Breaker Pattern

```go
// infrastructure/resilience/circuit_breaker.go
type circuitState int

const (
	StateClosed circuitState = iota
	StateOpen
	StateHalfOpen
)

type CircuitBreakerOptions struct {
	FailureThreshold int
	ResetTimeout     time.Duration
}

type CircuitBreaker struct {
	mu          sync.Mutex
	opts        CircuitBreakerOptions
	state       circuitState
	failures    int
	lastFailure time.Time
	now         func() time.Time
}

func (cb *CircuitBreaker) Execute(ctx context.Context, operation func() error) error {
	cb.mu.Lock()
	if cb.state == StateOpen {
		if cb.shouldAttemptReset() {
			cb.state = StateHalfOpen
		} else {
			cb.mu.Unlock()
			return ErrCircuitOpen
		}
	}
	cb.mu.Unlock()

	if err := operation(); err != nil {
		cb.onFailure()
		return err
	}
	cb.onSuccess()
	return nil
}

func (cb *CircuitBreaker) onSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.failures = 0
	cb.state = StateClosed
}

func (cb *CircuitBreaker) onFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.failures++
	cb.lastFailure = cb.now()
	if cb.failures >= cb.opts.FailureThreshold {
		cb.state = StateOpen
	}
}

func (cb *CircuitBreaker) shouldAttemptReset() bool {
	return cb.now().Sub(cb.lastFailure) >= cb.opts.ResetTimeout
}

// Usage
breaker := &CircuitBreaker{
	opts: CircuitBreakerOptions{FailureThreshold: 5, ResetTimeout: 30 * time.Second},
	now:  time.Now,
}

var product Product
err := breaker.Execute(ctx, func() error {
	var e error
	product, e = productClient.GetProduct(ctx, productID)
	return e
})
```

## Distributed Tracing

```go
// infrastructure/tracing/tracer.go — higher-order wrapper with OpenTelemetry
func Traced[T any](ctx context.Context, spanName string, fn func(ctx context.Context) (T, error)) (T, error) {
	tracer := otel.Tracer("order-service")
	ctx, span := tracer.Start(ctx, spanName)
	defer span.End()

	result, err := fn(ctx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return result, err
	}
	span.SetStatus(codes.Ok, "")
	return result, nil
}

// Usage
func (s *OrderService) CreateOrder(ctx context.Context, dto CreateOrderDTO) (Order, error) {
	return Traced(ctx, "CreateOrder", func(ctx context.Context) (Order, error) {
		// method implementation, using the traced ctx for downstream calls
		return s.doCreate(ctx, dto)
	})
}
```

## Data Patterns

### Database per Service

```
┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐
│  User Service   │  │  Order Service  │  │ Product Service │
└────────┬────────┘  └────────┬────────┘  └────────┬────────┘
         │                    │                    │
    ┌────▼────┐          ┌────▼────┐          ┌────▼────┐
    │ User DB │          │Order DB │          │Prod DB  │
    │(Postgres)│          │(MongoDB)│          │(Postgres)│
    └─────────┘          └─────────┘          └─────────┘
```

### API Composition

```go
// gateway/composition/order_details.go
type OrderDetailsComposer struct {
	orders   OrderServiceClient
	users    UserServiceClient
	products ProductServiceClient
}

func (c *OrderDetailsComposer) GetOrderDetails(ctx context.Context, orderID string) (OrderDetailsView, error) {
	order, err := c.orders.GetOrder(ctx, orderID)
	if err != nil {
		return OrderDetailsView{}, err
	}

	// Parallel fetches with errgroup
	var customer Customer
	var products []Product
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var e error
		customer, e = c.users.GetUser(gctx, order.CustomerID)
		return e
	})
	g.Go(func() error {
		var e error
		products, e = c.products.GetProducts(gctx, productIDs(order.Items))
		return e
	})
	if err := g.Wait(); err != nil {
		return OrderDetailsView{}, err
	}

	byID := indexByID(products)
	items := make([]OrderItemView, len(order.Items))
	for i, item := range order.Items {
		items[i] = OrderItemView{
			ProductID:   item.ProductID,
			ProductName: byID[item.ProductID].Name,
			Quantity:    item.Quantity,
			UnitPrice:   item.Price,
		}
	}

	return OrderDetailsView{
		OrderID:   order.ID,
		Status:    order.Status,
		Customer:  CustomerView{ID: customer.ID, Name: customer.Name, Email: customer.Email},
		Items:     items,
		Total:     order.Total,
		CreatedAt: order.CreatedAt,
	}, nil
}
```

## When to Use Microservices

### Good Fit
- Large, complex domains
- Multiple teams working independently
- Different scaling requirements per component
- Polyglot persistence needs
- Frequent deployments needed

### When NOT to Use
- Small teams / small applications
- Unclear domain boundaries
- Tight latency requirements
- Limited DevOps capabilities
- Early-stage startups (usually)
