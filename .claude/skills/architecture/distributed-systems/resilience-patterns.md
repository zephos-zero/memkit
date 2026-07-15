---
name: resilience-patterns
description: "Surviving partial failure: circuit breaker, retry with backoff, bulkhead, timeout, fallback, rate limiting, health checks. Use whenever one service makes network calls to another. For the Go context deadlines/cancellation behind timeouts, see code-quality concurrency/context.md."
phase: [design]
category: architecture/distributed-systems
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Resilience Patterns

## Overview

Resilience patterns help systems handle failures gracefully, recover quickly,
and continue operating under adverse conditions. These patterns are essential
for distributed systems where partial failures are inevitable. In Go, most
of these compose naturally with `context.Context` for cancellation and timeouts.

## Circuit Breaker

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
	requestCount    int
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
	cb.requestCount++
	switch cb.state {
	case StateClosed:
		return true
	case StateOpen:
		if cb.now().Sub(cb.lastFailureTime) >= cb.config.Timeout {
			cb.state = StateHalfOpen
			cb.successes = 0
			return true
		}
		return false
	default: // StateHalfOpen
		return true
	}
}

func (cb *CircuitBreaker) onSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.failures = 0
	if cb.state == StateHalfOpen {
		cb.successes++
		if cb.successes >= cb.config.SuccessThreshold {
			cb.state = StateClosed
		}
	}
}

func (cb *CircuitBreaker) onFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.failures++
	cb.lastFailureTime = cb.now()
	if cb.state == StateHalfOpen {
		cb.state = StateOpen
	} else if cb.requestCount >= cb.config.VolumeThreshold && cb.failures >= cb.config.FailureThreshold {
		cb.state = StateOpen
	}
}

func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// Usage
breaker := NewCircuitBreaker(CircuitBreakerConfig{
	FailureThreshold: 5, SuccessThreshold: 3, Timeout: 30 * time.Second, VolumeThreshold: 10,
})

func callExternalService(ctx context.Context) (Response, error) {
	var resp Response
	err := breaker.Execute(func() error {
		var e error
		resp, e = httpClient.Get(ctx, "https://api.example.com/data")
		return e
	})
	return resp, err
}
```

## Retry with Backoff

```go
type RetryConfig struct {
	MaxRetries        int
	InitialDelay      time.Duration
	MaxDelay          time.Duration
	BackoffMultiplier float64
	Retryable         func(error) bool // nil → default policy
}

type RetryPolicy struct {
	config RetryConfig
	rand   *rand.Rand
}

func (p *RetryPolicy) Execute(ctx context.Context, fn func(context.Context) error) error {
	var lastErr error
	for attempt := 0; attempt <= p.config.MaxRetries; attempt++ {
		err := fn(ctx)
		if err == nil {
			return nil
		}
		lastErr = err
		if !p.shouldRetry(err, attempt) {
			return err
		}
		select {
		case <-time.After(p.calculateDelay(attempt)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return lastErr
}

func (p *RetryPolicy) shouldRetry(err error, attempt int) bool {
	if attempt >= p.config.MaxRetries {
		return false
	}
	if p.config.Retryable != nil {
		return p.config.Retryable(err)
	}
	return isRetryableError(err)
}

func isRetryableError(err error) bool {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.Status {
		case 408, 429, 500, 502, 503, 504:
			return true
		}
	}
	return false
}

func (p *RetryPolicy) calculateDelay(attempt int) time.Duration {
	delay := float64(p.config.InitialDelay) * math.Pow(p.config.BackoffMultiplier, float64(attempt))
	jitter := p.rand.Float64() * delay * 0.1 // 10% jitter
	return time.Duration(math.Min(delay+jitter, float64(p.config.MaxDelay)))
}

// Exponential backoff with jitter
retryPolicy := &RetryPolicy{
	config: RetryConfig{
		MaxRetries: 3, InitialDelay: time.Second, MaxDelay: 30 * time.Second, BackoffMultiplier: 2,
		Retryable: func(err error) bool {
			var httpErr *HTTPError
			return errors.As(err, &httpErr) && httpErr.Status >= 500
		},
	},
	rand: rand.New(rand.NewSource(seed)),
}

// Usage
err := retryPolicy.Execute(ctx, func(ctx context.Context) error {
	return apiClient.FetchData(ctx)
})
```

## Bulkhead (Isolation)

```go
// A buffered channel is Go's idiomatic counting semaphore.
type Bulkhead struct {
	sem chan struct{}
}

func NewBulkhead(maxConcurrent int) *Bulkhead {
	return &Bulkhead{sem: make(chan struct{}, maxConcurrent)}
}

func (b *Bulkhead) Execute(ctx context.Context, fn func() error) error {
	select {
	case b.sem <- struct{}{}: // acquire a permit
		defer func() { <-b.sem }() // release
		return fn()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Non-blocking variant that rejects when full.
func (b *Bulkhead) TryExecute(fn func() error) error {
	select {
	case b.sem <- struct{}{}:
		defer func() { <-b.sem }()
		return fn()
	default:
		return ErrBulkheadFull
	}
}

func (b *Bulkhead) AvailablePermits() int { return cap(b.sem) - len(b.sem) }

// Service with isolated bulkheads for different operations
type ResilientService struct {
	bulkheads map[string]*Bulkhead
}

func NewResilientService() *ResilientService {
	return &ResilientService{bulkheads: map[string]*Bulkhead{
		"database":     NewBulkhead(10),
		"external-api": NewBulkhead(5),
		"cache":        NewBulkhead(20),
	}}
}

func (s *ResilientService) QueryDatabase(ctx context.Context, query func() error) error {
	return s.bulkheads["database"].Execute(ctx, query)
}

func (s *ResilientService) CallExternalAPI(ctx context.Context, request func() error) error {
	return s.bulkheads["external-api"].Execute(ctx, request)
}
```

## Timeout

```go
// context.WithTimeout is Go's built-in timeout primitive.
func WithTimeout[T any](ctx context.Context, timeout time.Duration, fn func(ctx context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type result struct {
		value T
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := fn(ctx)
		ch <- result{v, err}
	}()

	select {
	case r := <-ch:
		return r.value, r.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err() // context.DeadlineExceeded
	}
}

// Usage — the operation observes cancellation via ctx.
resp, err := WithTimeout(ctx, 5*time.Second, func(ctx context.Context) (*http.Response, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.example.com/data", nil)
	return http.DefaultClient.Do(req)
})
```

## Fallback

```go
type FallbackConfig[T any] struct {
	Primary        func(ctx context.Context) (T, error)
	Fallback       func(ctx context.Context) (T, error)
	ShouldFallback func(error) bool // nil → always fall back
}

func ExecuteWithFallback[T any](ctx context.Context, cfg FallbackConfig[T]) (T, error) {
	result, err := cfg.Primary(ctx)
	if err == nil {
		return result, nil
	}
	if cfg.ShouldFallback != nil && !cfg.ShouldFallback(err) {
		return result, err
	}
	return cfg.Fallback(ctx)
}

// Cache fallback: serve stale data when the primary fails.
func CacheFallback[T any](ctx context.Context, cache Cache, key string, primary func(ctx context.Context) (T, error)) (T, error) {
	result, err := primary(ctx)
	if err == nil {
		cache.Set(ctx, key, result)
		return result, nil
	}
	if cached, ok := cache.Get(ctx, key); ok {
		return cached.(T), nil
	}
	var zero T
	return zero, err
}

// Graceful degradation: cascade through progressively simpler sources.
func (s *RecommendationService) GetProductRecommendations(ctx context.Context, userID string) ([]Recommendation, error) {
	// Primary: personalized recommendations
	if recs, err := s.ml.GetPersonalized(ctx, userID); err == nil {
		return recs, nil
	}
	// Fallback 1: popular items
	if recs, err := s.products.GetPopularItems(ctx); err == nil {
		return recs, nil
	}
	// Fallback 2: static defaults
	return s.defaultRecommendations(), nil
}
```

## Rate Limiting

```go
// Token bucket algorithm
type TokenBucket struct {
	mu         sync.Mutex
	capacity   float64
	tokens     float64
	refillRate float64 // tokens per second
	lastRefill time.Time
	now        func() time.Time
}

func NewTokenBucket(capacity, refillRate float64) *TokenBucket {
	now := time.Now
	return &TokenBucket{capacity: capacity, tokens: capacity, refillRate: refillRate, lastRefill: now(), now: now}
}

func (b *TokenBucket) TryAcquire(tokens float64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	if b.tokens >= tokens {
		b.tokens -= tokens
		return true
	}
	return false
}

func (b *TokenBucket) refill() {
	now := b.now()
	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens = math.Min(b.capacity, b.tokens+elapsed*b.refillRate)
	b.lastRefill = now
}

// Sliding window rate limiter
type SlidingWindowRateLimiter struct {
	mu          sync.Mutex
	window      time.Duration
	maxRequests int
	requests    map[string][]time.Time
	now         func() time.Time
}

func (l *SlidingWindowRateLimiter) IsAllowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	windowStart := l.now().Add(-l.window)

	timestamps := l.requests[key][:0:0]
	for _, t := range l.requests[key] {
		if t.After(windowStart) {
			timestamps = append(timestamps, t)
		}
	}
	if len(timestamps) >= l.maxRequests {
		l.requests[key] = timestamps
		return false
	}
	l.requests[key] = append(timestamps, l.now())
	return true
}

func (l *SlidingWindowRateLimiter) RemainingRequests(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	windowStart := l.now().Add(-l.window)
	count := 0
	for _, t := range l.requests[key] {
		if t.After(windowStart) {
			count++
		}
	}
	return max(0, l.maxRequests-count)
}

// Rate limiter middleware
func RateLimitMiddleware(limiter *SlidingWindowRateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := clientIP(r)
			if !limiter.IsAllowed(key) {
				w.Header().Set("Retry-After", "60")
				http.Error(w, `{"error":"Too many requests"}`, http.StatusTooManyRequests)
				return
			}
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(limiter.RemainingRequests(key)))
			next.ServeHTTP(w, r)
		})
	}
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

func (r *HealthCheckRegistry) Register(check HealthCheck) {
	r.checks = append(r.checks, check)
}

func (r *HealthCheckRegistry) CheckAll(ctx context.Context) SystemHealth {
	results := make([]namedStatus, len(r.checks))
	var wg sync.WaitGroup
	for i, check := range r.checks {
		wg.Add(1)
		go func(i int, check HealthCheck) {
			defer wg.Done()
			start := time.Now()
			status := check.Check(ctx)
			status.Duration = time.Since(start)
			results[i] = namedStatus{name: check.Name(), status: status}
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

// Health check implementations
type DatabaseHealthCheck struct {
	db *sql.DB
}

func (DatabaseHealthCheck) Name() string { return "database" }

func (c DatabaseHealthCheck) Check(ctx context.Context) HealthStatus {
	if err := c.db.PingContext(ctx); err != nil {
		return HealthStatus{Status: Unhealthy, Details: map[string]any{"error": err.Error()}}
	}
	return HealthStatus{Status: Healthy}
}

type ExternalServiceHealthCheck struct {
	URL     string
	Timeout time.Duration
}

func (ExternalServiceHealthCheck) Name() string { return "external-api" }

func (c ExternalServiceHealthCheck) Check(ctx context.Context) HealthStatus {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/health", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return HealthStatus{Status: Unhealthy, Details: map[string]any{"error": err.Error()}}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return HealthStatus{Status: Healthy}
	}
	return HealthStatus{Status: Degraded, Details: map[string]any{"statusCode": resp.StatusCode}}
}

// Liveness vs Readiness (Kubernetes)
type KubernetesHealthChecks struct {
	registry *HealthCheckRegistry
}

// Liveness: is the application running? If it can respond, it's alive.
func (k *KubernetesHealthChecks) Liveness(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, HealthStatus{Status: Healthy})
}

// Readiness: can the application handle traffic? Check all dependencies.
func (k *KubernetesHealthChecks) Readiness(w http.ResponseWriter, r *http.Request) {
	health := k.registry.CheckAll(r.Context())
	code := 200
	if health.Status == Unhealthy {
		code = 503
	}
	writeJSON(w, code, health)
}
```

## Combined Resilience Policy

```go
// A policy composes wrappers around a unit of work.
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
	// Apply in reverse so the first-added wrapper is outermost.
	for i := len(p.wrappers) - 1; i >= 0; i-- {
		wrapped = p.wrappers[i](wrapped)
	}
	return wrapped(ctx)
}

// Usage
var user User
policy := (&ResiliencePolicy{}).
	WithTimeout(5*time.Second).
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

## Benefits

| Pattern | Protection Against | Trade-off |
|---------|-------------------|-----------|
| Circuit Breaker | Cascading failures | May reject valid requests |
| Retry | Transient failures | Increased latency |
| Bulkhead | Resource exhaustion | Limited throughput |
| Timeout | Hanging requests | May cut off valid operations |
| Fallback | Complete failure | Degraded functionality |
| Rate Limiting | Overload | Request rejection |

## When to Use

- **Circuit Breaker**: External service calls, database connections
- **Retry**: Network requests, distributed operations
- **Bulkhead**: Isolating critical from non-critical operations
- **Timeout**: Any I/O operation with uncertain latency
- **Fallback**: When degraded operation is acceptable
- **Rate Limiting**: Public APIs, shared resources
