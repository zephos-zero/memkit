---
name: singleton-pattern
description: "The Singleton pattern, why it is usually an anti-pattern (global state, untestable), and the Go alternatives: dependency injection and package-level values. Reach for it mainly to talk yourself out of a global; the answer is usually `don't`."
phase: [design]
category: architecture/design-patterns/creational
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Singleton Pattern

## Overview

The Singleton pattern ensures a type has only one instance and provides
a global point of access to it. **Use sparingly** — often considered an
anti-pattern in modern development. In Go, `sync.Once` and package-level
values give you a singleton when you genuinely need one.

## Classic Singleton

```go
// Basic Singleton with sync.Once (thread-safe, lazy) — not recommended as a default
package logging

import (
	"log"
	"sync"
	"time"
)

type Logger struct{}

var (
	instance *Logger
	once     sync.Once
)

func GetLogger() *Logger {
	once.Do(func() {
		instance = &Logger{}
	})
	return instance
}

func (l *Logger) Log(message string) {
	log.Printf("[%s] %s", time.Now().UTC().Format(time.RFC3339), message)
}

// Usage
// logging.GetLogger().Log("Application started")
```

## Problems with Singleton

```go
// ❌ Global state — hard to test
type UserService struct{}

func (s *UserService) GetUser(id string) User {
	// Direct dependency on a package-level singleton — can't substitute in tests
	logging.GetLogger().Log("Fetching user " + id)
	return User{}
}

// ❌ Hidden dependencies
type OrderService struct{}

func (s *OrderService) ProcessOrder(order Order) {
	// What does this type depend on? You can't tell from its fields or signature.
	logging.GetLogger().Log("Processing order")
	db.GetConnection().Save(order)
	email.GetService().Send("Order processed")
}

// ❌ Data races if the singleton holds mutable state accessed concurrently
// ❌ Difficult to reset state for testing
// ❌ Violates the Single Responsibility Principle
```

## Better Alternative: Dependency Injection

```go
// ✅ Logger as an injected dependency
type Logger interface {
	Log(message string)
	Error(message string, err error)
}

type ConsoleLogger struct{}

func (ConsoleLogger) Log(message string) {
	log.Printf("[%s] %s", time.Now().UTC().Format(time.RFC3339), message)
}

func (ConsoleLogger) Error(message string, err error) {
	log.Printf("[%s] ERROR: %s %v", time.Now().UTC().Format(time.RFC3339), message, err)
}

// Service receives the logger through its constructor
type UserService struct {
	logger Logger
}

func NewUserService(logger Logger) *UserService {
	return &UserService{logger: logger}
}

func (s *UserService) GetUser(id string) User {
	s.logger.Log("Fetching user " + id)
	return User{}
}

// Easy to test with a fake that records calls
type fakeLogger struct{ logs []string }

func (f *fakeLogger) Log(message string)             { f.logs = append(f.logs, message) }
func (f *fakeLogger) Error(message string, err error) {}

func TestGetUser_Logs(t *testing.T) {
	logger := &fakeLogger{}
	svc := NewUserService(logger)
	svc.GetUser("42")
	if len(logger.logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logger.logs))
	}
}

// A single instance is created once at startup and injected everywhere:
//   logger := ConsoleLogger{}
//   userSvc := NewUserService(logger)
```

## When Singleton Is Acceptable

### 1. Configuration Management

```go
// Application configuration — read-only after initialization
package config

import (
	"os"
	"sync"
)

type Config struct {
	DatabaseURL string
	APIKey      string
	Environment string
}

var (
	cfg  *Config
	once sync.Once
)

func Get() *Config {
	once.Do(func() {
		env := os.Getenv("APP_ENV")
		if env == "" {
			env = "development"
		}
		cfg = &Config{
			DatabaseURL: os.Getenv("DATABASE_URL"),
			APIKey:      os.Getenv("API_KEY"),
			Environment: env,
		}
	})
	return cfg // returned by value elsewhere or treated as read-only
}
```

### 2. Connection Pools

```go
// *sql.DB is itself a connection pool and is safe for concurrent use;
// create it once and share it.
package db

import (
	"database/sql"
	"os"
	"sync"
	"time"
)

var (
	pool     *sql.DB
	poolOnce sync.Once
)

func Pool() *sql.DB {
	poolOnce.Do(func() {
		p, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
		if err != nil {
			panic(err)
		}
		p.SetMaxOpenConns(20)
		p.SetConnMaxIdleTime(30 * time.Second)
		pool = p
	})
	return pool
}

func Shutdown() error {
	if pool != nil {
		return pool.Close()
	}
	return nil
}
```

### 3. Hardware Resource Access

```go
// Printer spooler — only one goroutine should drive the printer
type PrinterSpooler struct {
	jobs chan PrintJob
}

var (
	spooler     *PrinterSpooler
	spoolerOnce sync.Once
)

func Spooler() *PrinterSpooler {
	spoolerOnce.Do(func() {
		spooler = &PrinterSpooler{jobs: make(chan PrintJob, 100)}
		go spooler.processQueue() // single worker serializes access
	})
	return spooler
}

func (s *PrinterSpooler) AddJob(job PrintJob) {
	s.jobs <- job
}

func (s *PrinterSpooler) processQueue() {
	for job := range s.jobs {
		s.print(job)
	}
}

func (s *PrinterSpooler) print(job PrintJob) {
	// Send to printer
}
```

## Package-Level Instance (Module Pattern)

```go
// A package-level value is Go's natural singleton.
// logging/logger.go
package logging

type LogLevel int

const (
	LevelDebug LogLevel = iota
	LevelInfo
	LevelWarn
	LevelError
)

type logger struct {
	level LogLevel
}

func (l *logger) SetLevel(level LogLevel) { l.level = level }

func (l *logger) Log(message string) {
	if l.level <= LevelInfo {
		log.Printf("[INFO] %s", message)
	}
}

func (l *logger) Error(message string, err error) {
	if l.level <= LevelError {
		log.Printf("[ERROR] %s %v", message, err)
	}
}

// The package exposes one shared instance.
var Default = &logger{level: LevelInfo}

// Usage — same instance everywhere:
//   logging.Default.Log("Application started")
```

## Resettable Singleton for Testing

```go
type CacheManager struct {
	mu    sync.Mutex
	cache map[string]any
}

var (
	cacheInstance *CacheManager
	cacheMu       sync.Mutex
)

func Cache() *CacheManager {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if cacheInstance == nil {
		cacheInstance = &CacheManager{cache: make(map[string]any)}
	}
	return cacheInstance
}

// ResetCache clears the instance so each test starts fresh.
func ResetCache() {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	cacheInstance = nil
}

func (c *CacheManager) Get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.cache[key]
	return v, ok
}

func (c *CacheManager) Set(key string, value any, ttl time.Duration) {
	c.mu.Lock()
	c.cache[key] = value
	c.mu.Unlock()
	if ttl > 0 {
		time.AfterFunc(ttl, func() {
			c.mu.Lock()
			delete(c.cache, key)
			c.mu.Unlock()
		})
	}
}

// In tests:
//   func TestSomething(t *testing.T) {
//       ResetCache()
//       ...
//   }
```

## Single Instance via Explicit Wiring

```go
// Prefer building one instance at startup and passing it down, rather than
// reaching for a global. This keeps EmailService injectable and testable.
type EmailService struct {
	smtp     SMTPClient
	template TemplateEngine
}

func NewEmailService(smtp SMTPClient, template TemplateEngine) *EmailService {
	return &EmailService{smtp: smtp, template: template}
}

func (s *EmailService) Send(ctx context.Context, to, template string, data any) error {
	html, err := s.template.Render(template, data)
	if err != nil {
		return err
	}
	return s.smtp.Send(ctx, to, html)
}

// Wired once in main() and shared:
//   emails := NewEmailService(smtpClient, templateEngine)
```

## Summary

| Approach | When to Use |
|----------|------------|
| Avoid Singleton | Default choice — inject dependencies instead |
| sync.Once Singleton | Truly global state (config, hardware access) |
| Package-Level Value | Simple shared services |
| Explicit Wiring | Need a single instance with testability |

### Singleton Checklist

Before using a singleton, ask:
- [ ] Is there truly only one instance needed system-wide?
- [ ] Would injection achieve the same result with better testability?
- [ ] Is the singleton stateless or immutable (or properly synchronized)?
- [ ] Can I easily reset it for testing?
- [ ] Am I hiding dependencies?
