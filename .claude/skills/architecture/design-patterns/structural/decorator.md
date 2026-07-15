---
name: decorator-pattern
description: "Wrapping a type to add behavior without changing it; middleware and higher-order function decorators in Go. Use for layered cross-cutting concerns (logging, caching, retries) around an existing interface. Contrast adapter.md (convert shape) and facade.md (simplify)."
phase: [design]
category: architecture/design-patterns/structural
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Decorator Pattern

## Overview

The Decorator pattern attaches additional responsibilities to an object
dynamically. Decorators provide a flexible alternative to subclassing
for extending functionality. In Go, a decorator is a type that wraps
another value of the same interface (or a function that wraps another
function).

## Problem

```go
// ❌ Type explosion for combinations
type Coffee struct{}

func (Coffee) Cost() float64 { return 5 }

type CoffeeWithMilk struct{}

func (CoffeeWithMilk) Cost() float64 { return 6 }

type CoffeeWithMilkAndSugar struct{}

func (CoffeeWithMilkAndSugar) Cost() float64 { return 6.5 }

// What about Milk + Sugar + Whip + Chocolate + ...?
// Leads to a combinatorial explosion of types!
```

## Solution: Decorator

```go
// ✅ Base interface
type Beverage interface {
	Description() string
	Cost() float64
}

// Concrete components
type Espresso struct{}

func (Espresso) Description() string { return "Espresso" }
func (Espresso) Cost() float64       { return 2.00 }

type HouseBlend struct{}

func (HouseBlend) Description() string { return "House Blend Coffee" }
func (HouseBlend) Cost() float64       { return 1.50 }

// Decorators wrap a Beverage and are themselves Beverages.
type Milk struct{ Beverage Beverage }

func (m Milk) Description() string { return m.Beverage.Description() + ", Milk" }
func (m Milk) Cost() float64       { return m.Beverage.Cost() + 0.50 }

type Mocha struct{ Beverage Beverage }

func (m Mocha) Description() string { return m.Beverage.Description() + ", Mocha" }
func (m Mocha) Cost() float64       { return m.Beverage.Cost() + 0.75 }

type Whip struct{ Beverage Beverage }

func (w Whip) Description() string { return w.Beverage.Description() + ", Whip" }
func (w Whip) Cost() float64       { return w.Beverage.Cost() + 0.30 }

// Usage — compose any combination
var beverage Beverage = Espresso{}
beverage = Milk{beverage}
beverage = Mocha{beverage}
beverage = Whip{beverage}

fmt.Println(beverage.Description()) // "Espresso, Milk, Mocha, Whip"
fmt.Println(beverage.Cost())        // 3.55
```

## Real-World Examples

### HTTP Client with Decorators

```go
// Base interface
type HTTPClient interface {
	Do(ctx context.Context, req Request) (Response, error)
}

// Simple implementation
type BaseHTTPClient struct {
	client *http.Client
}

func (c *BaseHTTPClient) Do(ctx context.Context, req Request) (Response, error) {
	httpReq, err := req.toHTTP(ctx)
	if err != nil {
		return Response{}, err
	}
	resp, err := c.client.Do(httpReq)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return Response{Data: body, Status: resp.StatusCode}, nil
}

// Logging decorator
type LoggingHTTPClient struct {
	client HTTPClient
	logger Logger
}

func (c *LoggingHTTPClient) Do(ctx context.Context, req Request) (Response, error) {
	c.logger.Info(fmt.Sprintf("HTTP %s %s", req.Method, req.URL), nil)
	start := time.Now()

	resp, err := c.client.Do(ctx, req)
	if err != nil {
		c.logger.Error(fmt.Sprintf("HTTP %s %s failed", req.Method, req.URL), err, nil)
		return Response{}, err
	}
	c.logger.Info(fmt.Sprintf("HTTP %s %s - %d (%s)", req.Method, req.URL, resp.Status, time.Since(start)), nil)
	return resp, nil
}

// Retry decorator
type RetryHTTPClient struct {
	client     HTTPClient
	maxRetries int
	delay      time.Duration
}

func (c *RetryHTTPClient) Do(ctx context.Context, req Request) (Response, error) {
	var lastErr error
	for attempt := 1; attempt <= c.maxRetries; attempt++ {
		resp, err := c.client.Do(ctx, req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if attempt < c.maxRetries {
			select {
			case <-time.After(c.delay * time.Duration(attempt)):
			case <-ctx.Done():
				return Response{}, ctx.Err()
			}
		}
	}
	return Response{}, lastErr
}

// Auth decorator
type AuthHTTPClient struct {
	client        HTTPClient
	tokenProvider func(context.Context) (string, error)
}

func (c *AuthHTTPClient) Do(ctx context.Context, req Request) (Response, error) {
	token, err := c.tokenProvider(ctx)
	if err != nil {
		return Response{}, err
	}
	if req.Headers == nil {
		req.Headers = make(map[string]string)
	}
	req.Headers["Authorization"] = "Bearer " + token
	return c.client.Do(ctx, req)
}

// Caching decorator
type CachingHTTPClient struct {
	client HTTPClient
	ttl    time.Duration
	mu     sync.Mutex
	cache  map[string]cacheEntry
}

type cacheEntry struct {
	resp    Response
	expires time.Time
}

func (c *CachingHTTPClient) Do(ctx context.Context, req Request) (Response, error) {
	// Only cache GET requests
	if req.Method != http.MethodGet {
		return c.client.Do(ctx, req)
	}
	key := req.Method + ":" + req.URL

	c.mu.Lock()
	if entry, ok := c.cache[key]; ok && entry.expires.After(time.Now()) {
		c.mu.Unlock()
		return entry.resp, nil
	}
	c.mu.Unlock()

	resp, err := c.client.Do(ctx, req)
	if err != nil {
		return Response{}, err
	}
	c.mu.Lock()
	c.cache[key] = cacheEntry{resp: resp, expires: time.Now().Add(c.ttl)}
	c.mu.Unlock()
	return resp, nil
}

// Usage — compose decorators
var client HTTPClient = &BaseHTTPClient{client: http.DefaultClient}
client = &CachingHTTPClient{client: client, ttl: 30 * time.Second, cache: map[string]cacheEntry{}}
client = &RetryHTTPClient{client: client, maxRetries: 3, delay: time.Second}
client = &AuthHTTPClient{client: client, tokenProvider: getAccessToken}
client = &LoggingHTTPClient{client: client, logger: logger}

// All requests now have: logging, auth, retry, and caching
resp, err := client.Do(ctx, Request{Method: http.MethodGet, URL: "/api/users"})
```

### Stream Processing Decorators

```go
// Base interface
type DataStream interface {
	Read() ([]byte, error)
	Write(data []byte) error
}

// File stream
type FileStream struct {
	Path string
}

func (s FileStream) Read() ([]byte, error)     { return os.ReadFile(s.Path) }
func (s FileStream) Write(data []byte) error   { return os.WriteFile(s.Path, data, 0o644) }

// Compression decorator
type GzipStream struct {
	Stream DataStream
}

func (s GzipStream) Read() ([]byte, error) {
	compressed, err := s.Stream.Read()
	if err != nil {
		return nil, err
	}
	r, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func (s GzipStream) Write(data []byte) error {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return s.Stream.Write(buf.Bytes())
}

// Encryption decorator
type EncryptedStream struct {
	Stream DataStream
	Key    []byte // 32 bytes for AES-256
}

func (s EncryptedStream) Read() ([]byte, error) {
	ciphertext, err := s.Stream.Read()
	if err != nil {
		return nil, err
	}
	return decryptAESGCM(s.Key, ciphertext)
}

func (s EncryptedStream) Write(data []byte) error {
	ciphertext, err := encryptAESGCM(s.Key, data)
	if err != nil {
		return err
	}
	return s.Stream.Write(ciphertext)
}

// Usage
var stream DataStream = FileStream{Path: "/data/sensitive.txt"}
stream = GzipStream{Stream: stream}                 // compress before encrypting
stream = EncryptedStream{Stream: stream, Key: key}  // then encrypt

_ = stream.Write([]byte("Sensitive data")) // compressed, then encrypted
data, _ := stream.Read()                    // decrypted, then decompressed
```

### Validation Decorators

```go
// Base validator interface
type Validator[T any] interface {
	Validate(value T) ValidationResult
}

// Simple validator
type RequiredValidator[T comparable] struct{}

func (RequiredValidator[T]) Validate(value T) ValidationResult {
	var zero T
	if value == zero {
		return ValidationResult{Valid: false, Errors: []string{"Value is required"}}
	}
	return ValidationResult{Valid: true}
}

// Decorators wrap an inner validator, short-circuiting on the first failure.
type MinLengthValidator struct {
	Inner     Validator[string]
	MinLength int
}

func (v MinLengthValidator) Validate(value string) ValidationResult {
	if r := v.Inner.Validate(value); !r.Valid {
		return r
	}
	if len(value) < v.MinLength {
		return ValidationResult{Valid: false, Errors: []string{fmt.Sprintf("Minimum length is %d", v.MinLength)}}
	}
	return ValidationResult{Valid: true}
}

type MaxLengthValidator struct {
	Inner     Validator[string]
	MaxLength int
}

func (v MaxLengthValidator) Validate(value string) ValidationResult {
	if r := v.Inner.Validate(value); !r.Valid {
		return r
	}
	if len(value) > v.MaxLength {
		return ValidationResult{Valid: false, Errors: []string{fmt.Sprintf("Maximum length is %d", v.MaxLength)}}
	}
	return ValidationResult{Valid: true}
}

type PatternValidator struct {
	Inner   Validator[string]
	Pattern *regexp.Regexp
	Message string
}

func (v PatternValidator) Validate(value string) ValidationResult {
	if r := v.Inner.Validate(value); !r.Valid {
		return r
	}
	if !v.Pattern.MatchString(value) {
		return ValidationResult{Valid: false, Errors: []string{v.Message}}
	}
	return ValidationResult{Valid: true}
}

// Usage
var passwordValidator Validator[string] = RequiredValidator[string]{}
passwordValidator = MinLengthValidator{Inner: passwordValidator, MinLength: 8}
passwordValidator = MaxLengthValidator{Inner: passwordValidator, MaxLength: 100}
passwordValidator = PatternValidator{Inner: passwordValidator, Pattern: regexp.MustCompile(`[A-Z]`), Message: "Must contain uppercase letter"}
passwordValidator = PatternValidator{Inner: passwordValidator, Pattern: regexp.MustCompile(`[0-9]`), Message: "Must contain number"}

result := passwordValidator.Validate("weak") // Invalid
```

## Function Decorators (Higher-Order Functions)

```go
// Go has no annotation-style decorators, but higher-order functions wrap
// behavior around a call — the same idea applied to functions.
type Fetch func(ctx context.Context, id string) (User, error)

// Logging decorator
func WithLogging(logger Logger, next Fetch) Fetch {
	return func(ctx context.Context, id string) (User, error) {
		logger.Info("calling fetch with id="+id, nil)
		user, err := next(ctx, id)
		logger.Info("fetch returned", map[string]any{"user": user, "err": err})
		return user, err
	}
}

// Caching decorator
func WithCaching(ttl time.Duration, next Fetch) Fetch {
	var mu sync.Mutex
	cache := map[string]struct {
		user    User
		expires time.Time
	}{}
	return func(ctx context.Context, id string) (User, error) {
		mu.Lock()
		if e, ok := cache[id]; ok && e.expires.After(time.Now()) {
			mu.Unlock()
			return e.user, nil
		}
		mu.Unlock()

		user, err := next(ctx, id)
		if err != nil {
			return User{}, err
		}
		mu.Lock()
		cache[id] = struct {
			user    User
			expires time.Time
		}{user, time.Now().Add(ttl)}
		mu.Unlock()
		return user, nil
	}
}

// Usage — wrap the base function with cross-cutting behavior
var getUser Fetch = repo.FindUser
getUser = WithCaching(30*time.Second, getUser)
getUser = WithLogging(logger, getUser)
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Flexibility | Add/remove behaviors at runtime |
| Composition | Combine behaviors in any order |
| Open/Closed | Extend without modifying existing code |
| Single Responsibility | Each decorator has one behavior |

## When to Use

- Adding responsibilities dynamically
- When inheritance would cause a type explosion
- Stream/filter processing pipelines
- Cross-cutting concerns (logging, caching, auth)
