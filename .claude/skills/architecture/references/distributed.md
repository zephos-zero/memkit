# Distributed Systems Reference

## Resilience Patterns

### Circuit Breaker

Prevents cascading failures by detecting failures and temporarily blocking requests.

```go
type CircuitState int

const (
	StateClosed   CircuitState = iota // normal operation
	StateOpen                         // failing, reject requests
	StateHalfOpen                     // testing recovery
)

type CircuitBreakerConfig struct {
	FailureThreshold int           // failures before opening
	SuccessThreshold int           // successes to close from half-open
	Timeout          time.Duration // time in open state before half-open
	VolumeThreshold  int           // min requests before evaluating
}

type CircuitBreaker struct {
	mu              sync.Mutex
	config          CircuitBreakerConfig
	state           CircuitState
	failures        int
	successes       int
	lastFailureTime time.Time
	now             func() time.Time
}

func NewCircuitBreaker(config CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{config: config, now: time.Now}
}

func (cb *CircuitBreaker) Execute(fn func() error) error {
	if !cb.canExecute() {
		return ErrCircuitOpen
	}
	if err := fn(); err != nil {
		cb.onFailure()
		return err
	}
	cb.onSuccess()
	return nil
}

func (cb *CircuitBreaker) canExecute() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	switch cb.state {
	case StateClosed:
		return true
	case StateOpen:
		if cb.now().Sub(cb.lastFailureTime) >= cb.config.Timeout {
			cb.state = StateHalfOpen
			return true
		}
		return false
	default: // StateHalfOpen
		return true
	}
}

// Usage
breaker := NewCircuitBreaker(CircuitBreakerConfig{
	FailureThreshold: 5, SuccessThreshold: 3, Timeout: 30 * time.Second, VolumeThreshold: 10,
})

var data []byte
err := breaker.Execute(func() error {
	var e error
	data, e = httpClient.Get(ctx, "/api/data")
	return e
})
```

### Retry with Exponential Backoff

```go
type RetryConfig struct {
	MaxRetries        int
	InitialDelay      time.Duration
	MaxDelay          time.Duration
	BackoffMultiplier float64
	Retryable         func(error) bool
}

type RetryPolicy struct {
	config RetryConfig
	rand   *rand.Rand
}

func (p *RetryPolicy) Execute(ctx context.Context, fn func(context.Context) error) error {
	var lastErr error
	for attempt := 0; attempt <= p.config.MaxRetries; attempt++ {
		if err := fn(ctx); err != nil {
			lastErr = err
			if p.config.Retryable != nil && !p.config.Retryable(err) {
				return err
			}
			select {
			case <-time.After(p.calculateDelay(attempt)):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}
		return nil
	}
	return lastErr
}

func (p *RetryPolicy) calculateDelay(attempt int) time.Duration {
	delay := float64(p.config.InitialDelay) * math.Pow(p.config.BackoffMultiplier, float64(attempt))
	jitter := p.rand.Float64() * delay * 0.1 // 10% jitter
	return time.Duration(math.Min(delay+jitter, float64(p.config.MaxDelay)))
}

// Usage
retry := &RetryPolicy{
	config: RetryConfig{MaxRetries: 3, InitialDelay: time.Second, MaxDelay: 30 * time.Second, BackoffMultiplier: 2},
	rand:   rand.New(rand.NewSource(seed)),
}

err := retry.Execute(ctx, func(ctx context.Context) error { return apiClient.FetchData(ctx) })
```

### Bulkhead (Isolation)

```go
// A buffered channel is an idiomatic counting semaphore.
type Bulkhead struct {
	sem chan struct{}
}

func NewBulkhead(maxConcurrent int) *Bulkhead {
	return &Bulkhead{sem: make(chan struct{}, maxConcurrent)}
}

func (b *Bulkhead) Execute(ctx context.Context, fn func() error) error {
	select {
	case b.sem <- struct{}{}:
		defer func() { <-b.sem }()
		return fn()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Isolate different operations
type ResilientService struct {
	database    *Bulkhead
	externalAPI *Bulkhead
	cache       *Bulkhead
}

func NewResilientService() *ResilientService {
	return &ResilientService{
		database:    NewBulkhead(10),
		externalAPI: NewBulkhead(5),
		cache:       NewBulkhead(20),
	}
}

func (s *ResilientService) QueryDatabase(ctx context.Context, query func() error) error {
	return s.database.Execute(ctx, query)
}

func (s *ResilientService) CallExternalAPI(ctx context.Context, request func() error) error {
	return s.externalAPI.Execute(ctx, request)
}
```

### Timeout

```go
// context.WithTimeout is the built-in timeout primitive.
func WithTimeout[T any](ctx context.Context, timeout time.Duration, fn func(ctx context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type result struct {
		value T
		err   error
	}
	ch := make(chan result, 1)
	go func() { v, err := fn(ctx); ch <- result{v, err} }()

	select {
	case r := <-ch:
		return r.value, r.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}
```

### Fallback

```go
func ExecuteWithFallback[T any](ctx context.Context, primary, fallback func(context.Context) (T, error)) (T, error) {
	result, err := primary(ctx)
	if err == nil {
		return result, nil
	}
	return fallback(ctx)
}

// Graceful degradation — cascade through progressively simpler sources.
func (s *RecommendationService) GetRecommendations(ctx context.Context, userID string) ([]Recommendation, error) {
	if recs, err := s.ml.GetPersonalized(ctx, userID); err == nil {
		return recs, nil
	}
	if recs, err := s.products.GetPopular(ctx); err == nil {
		return recs, nil
	}
	return s.staticDefaults(), nil
}
```

### Combined Policy

```go
type ResiliencePolicy struct {
	wrappers []func(func(context.Context) error) func(context.Context) error
}

func (p *ResiliencePolicy) WithTimeout(d time.Duration) *ResiliencePolicy {
	p.wrappers = append(p.wrappers, func(next func(context.Context) error) func(context.Context) error {
		return func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, d)
			defer cancel()
			return next(ctx)
		}
	})
	return p
}

func (p *ResiliencePolicy) WithRetry(config RetryConfig) *ResiliencePolicy {
	retry := &RetryPolicy{config: config, rand: rand.New(rand.NewSource(seed))}
	p.wrappers = append(p.wrappers, func(next func(context.Context) error) func(context.Context) error {
		return func(ctx context.Context) error { return retry.Execute(ctx, next) }
	})
	return p
}

func (p *ResiliencePolicy) WithCircuitBreaker(config CircuitBreakerConfig) *ResiliencePolicy {
	cb := NewCircuitBreaker(config)
	p.wrappers = append(p.wrappers, func(next func(context.Context) error) func(context.Context) error {
		return func(ctx context.Context) error { return cb.Execute(func() error { return next(ctx) }) }
	})
	return p
}

func (p *ResiliencePolicy) WithBulkhead(maxConcurrent int) *ResiliencePolicy {
	b := NewBulkhead(maxConcurrent)
	p.wrappers = append(p.wrappers, func(next func(context.Context) error) func(context.Context) error {
		return func(ctx context.Context) error { return b.Execute(ctx, func() error { return next(ctx) }) }
	})
	return p
}

func (p *ResiliencePolicy) WithFallback(fallback func(context.Context) error) *ResiliencePolicy {
	p.wrappers = append(p.wrappers, func(next func(context.Context) error) func(context.Context) error {
		return func(ctx context.Context) error {
			if err := next(ctx); err != nil {
				return fallback(ctx)
			}
			return nil
		}
	})
	return p
}

func (p *ResiliencePolicy) Execute(ctx context.Context, fn func(context.Context) error) error {
	wrapped := fn
	for i := len(p.wrappers) - 1; i >= 0; i-- {
		wrapped = p.wrappers[i](wrapped)
	}
	return wrapped(ctx)
}

// Usage
var user User
policy := (&ResiliencePolicy{}).
	WithTimeout(5 * time.Second).
	WithRetry(RetryConfig{MaxRetries: 3, InitialDelay: time.Second, MaxDelay: 10 * time.Second, BackoffMultiplier: 2}).
	WithCircuitBreaker(CircuitBreakerConfig{FailureThreshold: 5, SuccessThreshold: 3, Timeout: 30 * time.Second, VolumeThreshold: 10}).
	WithBulkhead(10).
	WithFallback(func(ctx context.Context) error { user = User{Name: "Guest"}; return nil })

err := policy.Execute(ctx, func(ctx context.Context) error {
	var e error
	user, e = userService.GetUser(ctx, userID)
	return e
})
```

## Communication Patterns

### Synchronous (REST/gRPC)

```go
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
```

### Asynchronous (Events/Messages)

```go
type OrderEventPublisher struct {
	broker MessageBroker
	now    func() time.Time
}

func (p *OrderEventPublisher) PublishOrderCreated(ctx context.Context, order Order) error {
	return p.broker.Publish(ctx, "order.created", map[string]any{
		"orderId":    order.ID,
		"customerId": order.CustomerID,
		"items":      order.Items,
		"total":      order.Total(),
		"timestamp":  p.now().Format(time.RFC3339),
	})
}

type OrderEventsConsumer struct {
	notifications NotificationService
}

func (c *OrderEventsConsumer) OnOrderCreated(ctx context.Context, event OrderCreatedEvent) error {
	return c.notifications.SendOrderConfirmation(ctx, event)
}
```

## Consistency Patterns

### Saga Pattern

```go
type SagaStep[C any] struct {
	Name       string
	Execute    func(ctx context.Context, sc *C) error
	Compensate func(ctx context.Context, sc *C) error
}

type CreateOrderSaga struct {
	inventory InventoryClient
	payment   PaymentClient
	orders    OrderRepository
}

func (s *CreateOrderSaga) steps() []SagaStep[OrderContext] {
	return []SagaStep[OrderContext]{
		{
			Name:       "reserve_inventory",
			Execute:    func(ctx context.Context, c *OrderContext) error { id, err := s.inventory.Reserve(ctx, c.Items); c.ReservationID = id; return err },
			Compensate: func(ctx context.Context, c *OrderContext) error { return s.inventory.CancelReservation(ctx, c.ReservationID) },
		},
		{
			Name:       "process_payment",
			Execute:    func(ctx context.Context, c *OrderContext) error { id, err := s.payment.Charge(ctx, c.CustomerID, c.Total); c.PaymentID = id; return err },
			Compensate: func(ctx context.Context, c *OrderContext) error { return s.payment.Refund(ctx, c.PaymentID) },
		},
		{
			Name:       "confirm_order",
			Execute:    func(ctx context.Context, c *OrderContext) error { return s.orders.Confirm(ctx, c.OrderID) },
			Compensate: func(ctx context.Context, c *OrderContext) error { return s.orders.Cancel(ctx, c.OrderID) },
		},
	}
}

func (s *CreateOrderSaga) Execute(ctx context.Context, command CreateOrderCommand) (SagaResult, error) {
	c := &OrderContext{OrderID: command.OrderID, CustomerID: command.CustomerID, Items: command.Items, Total: command.Total}
	var completed []SagaStep[OrderContext]
	for _, step := range s.steps() {
		if err := step.Execute(ctx, c); err != nil {
			// Compensate in reverse order
			for i := len(completed) - 1; i >= 0; i-- {
				if cerr := completed[i].Compensate(ctx, c); cerr != nil {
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

### Outbox Pattern

```go
// Write the event in the SAME transaction as the state change.
type OrderService struct {
	db *sql.DB
}

func (s *OrderService) CreateOrder(ctx context.Context, dto CreateOrderDTO) (*Order, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // no-op after Commit

	order, err := createOrderTx(ctx, tx, dto)
	if err != nil {
		return nil, err
	}

	payload, _ := json.Marshal(order)
	_, err = tx.ExecContext(ctx,
		`INSERT INTO outbox (aggregate_type, aggregate_id, event_type, payload) VALUES ($1, $2, $3, $4)`,
		"Order", order.ID, "OrderCreated", payload)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return order, nil
}

// A separate process relays outbox messages to the broker.
type OutboxProcessor struct {
	db     *sql.DB
	broker MessageBroker
}

func (p *OutboxProcessor) ProcessOutbox(ctx context.Context) error {
	messages, err := findUnpublished(ctx, p.db)
	if err != nil {
		return err
	}
	for _, msg := range messages {
		if err := p.broker.Publish(ctx, msg.EventType, msg.Payload); err != nil {
			continue // retried next run
		}
		markPublished(ctx, p.db, msg.ID)
	}
	return nil
}
```

## Health Checks

```go
type HealthState string

const (
	Healthy   HealthState = "healthy"
	Unhealthy HealthState = "unhealthy"
	Degraded  HealthState = "degraded"
)

type HealthStatus struct {
	Status   HealthState
	Details  map[string]any
	Duration time.Duration
}

type HealthCheck interface {
	Name() string
	Check(ctx context.Context) HealthStatus
}

type HealthCheckRegistry struct {
	checks []HealthCheck
}

func (r *HealthCheckRegistry) Register(check HealthCheck) { r.checks = append(r.checks, check) }

func (r *HealthCheckRegistry) CheckAll(ctx context.Context) SystemHealth {
	type named struct {
		name   string
		status HealthStatus
	}
	results := make([]named, len(r.checks))
	var wg sync.WaitGroup
	for i, check := range r.checks {
		wg.Add(1)
		go func(i int, check HealthCheck) {
			defer wg.Done()
			start := time.Now()
			status := check.Check(ctx)
			status.Duration = time.Since(start)
			results[i] = named{check.Name(), status}
		}(i, check)
	}
	wg.Wait()

	overall := Healthy
	checks := make(map[string]HealthStatus, len(results))
	for _, r := range results {
		checks[r.name] = r.status
		switch {
		case r.status.Status == Unhealthy:
			overall = Unhealthy
		case r.status.Status == Degraded && overall == Healthy:
			overall = Degraded
		}
	}
	return SystemHealth{Status: overall, Checks: checks}
}

// Kubernetes liveness vs readiness
type KubernetesHealthChecks struct {
	registry *HealthCheckRegistry
}

// Liveness — can we respond at all?
func (k *KubernetesHealthChecks) Liveness(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, HealthStatus{Status: Healthy})
}

// Readiness — can we handle traffic?
func (k *KubernetesHealthChecks) Readiness(w http.ResponseWriter, r *http.Request) {
	health := k.registry.CheckAll(r.Context())
	code := 200
	if health.Status == Unhealthy {
		code = 503
	}
	writeJSON(w, code, health)
}
```

## Pattern Selection

| Pattern | Protection Against | Trade-off |
|---------|-------------------|-----------|
| Circuit Breaker | Cascading failures | May reject valid requests |
| Retry + Backoff | Transient failures | Increased latency |
| Bulkhead | Resource exhaustion | Limited throughput |
| Timeout | Hanging requests | May cut valid operations |
| Fallback | Complete failure | Degraded functionality |

## When to Use

| Scenario | Recommended Pattern |
|----------|-------------------|
| External service calls | Circuit Breaker + Retry |
| Database connections | Connection pooling + Timeout |
| Critical vs non-critical ops | Bulkhead isolation |
| Uncertain latency operations | Timeout |
| Acceptable degradation | Fallback |
| Distributed transactions | Saga |
| Message reliability | Outbox |
