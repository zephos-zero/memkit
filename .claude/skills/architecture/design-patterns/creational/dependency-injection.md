---
name: dependency-injection
description: "Providing dependencies from outside rather than constructing them inside: injection styles, wiring, lifetimes, testing. In Go this is plain constructor wiring, not a container framework. Use when structuring how components receive collaborators. See also principles/dependency-inversion.md."
phase: [design]
category: architecture/design-patterns/creational
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Dependency Injection (DI)

## Overview

Dependency Injection is a technique where dependencies are provided to a
type rather than created by the type itself. It's a specific form of
Inversion of Control (IoC). In Go, DI is usually plain constructor
injection — pass interfaces into `New…` functions — with optional tooling
(google/wire, uber-go/fx) for large dependency graphs.

## Without DI vs With DI

```go
// ❌ Without DI — tight coupling
type OrderService struct {
	repo    *MySQLOrderRepository
	emails  *SendGridEmailService
	gateway *StripePaymentGateway
}

func NewOrderService() *OrderService {
	return &OrderService{
		repo:    NewMySQLOrderRepository(),
		emails:  NewSendGridEmailService(),
		gateway: NewStripePaymentGateway(),
	}
}

// Problems:
// - Can't switch implementations
// - Can't substitute fakes for testing
// - The type knows too much about its dependencies

// ✅ With DI — loose coupling
type OrderService struct {
	repo    OrderRepository
	emails  EmailService
	gateway PaymentGateway
}

func NewOrderService(repo OrderRepository, emails EmailService, gateway PaymentGateway) *OrderService {
	return &OrderService{repo: repo, emails: emails, gateway: gateway}
}

func (s *OrderService) CreateOrder(ctx context.Context, data CreateOrderDTO) (*Order, error) {
	order, err := s.repo.Save(ctx, data)
	if err != nil {
		return nil, err
	}
	if err := s.emails.Send(ctx, data.Email, "Order created"); err != nil {
		return nil, err
	}
	if _, err := s.gateway.Charge(ctx, data.Total); err != nil {
		return nil, err
	}
	return order, nil
}
```

## Types of Injection

### Constructor Injection (Preferred)

```go
// Dependencies provided through the constructor function
type UserService struct {
	users  UserRepository
	hasher PasswordHasher
	logger Logger
}

func NewUserService(users UserRepository, hasher PasswordHasher, logger Logger) *UserService {
	return &UserService{users: users, hasher: hasher, logger: logger}
}

func (s *UserService) CreateUser(ctx context.Context, dto CreateUserDTO) (*User, error) {
	s.logger.Log("Creating user")
	hashed, err := s.hasher.Hash(dto.Password)
	if err != nil {
		return nil, err
	}
	dto.Password = hashed
	return s.users.Save(ctx, dto)
}

// Usage
userService := NewUserService(
	NewPostgresUserRepository(db),
	BcryptPasswordHasher{},
	ConsoleLogger{},
)
```

### Field/Setter Injection

```go
// Dependencies set through exported fields or setters
type NotificationService struct {
	Logger      Logger
	EmailClient EmailClient
}

func (s *NotificationService) Notify(ctx context.Context, user User, message string) error {
	if s.Logger != nil {
		s.Logger.Log("Notifying " + user.Email)
	}
	return s.EmailClient.Send(ctx, user.Email, message)
}

// Usage — dependencies can be changed after construction
service := &NotificationService{}
service.Logger = ConsoleLogger{}
service.EmailClient = NewSendGridClient()
```

### Method Injection

```go
// Dependencies passed to a specific method call
type ReportGenerator struct{}

func (g ReportGenerator) Generate(data ReportData, formatter ReportFormatter, exporter ReportExporter) ([]byte, error) {
	formatted := formatter.Format(data)
	return exporter.Export(formatted)
}

// Usage — different formatters per call
generator := ReportGenerator{}

pdfReport, _ := generator.Generate(data, HTMLFormatter{}, PDFExporter{})
excelReport, _ := generator.Generate(data, TableFormatter{}, ExcelExporter{})
```

## Wiring Approaches

### Manual Wiring (Default)

```go
// Build the whole graph explicitly in main(). Simple, obvious, no magic.
func main() {
	cfg := config.Load()

	db := mustOpenDB(cfg.DatabaseURL)
	logger := ConsoleLogger{}

	userRepo := NewPostgresUserRepository(db)
	hasher := BcryptPasswordHasher{}
	userService := NewUserService(userRepo, hasher, logger)

	handler := NewUserHandler(userService)
	http.ListenAndServe(":8080", handler.Routes())
}
```

### Compile-Time Wiring (google/wire)

```go
// wire generates the wiring code from a set of provider functions,
// catching missing dependencies at build time (no runtime reflection).

//go:build wireinject

func InitUserService(cfg config.Config) (*UserService, error) {
	wire.Build(
		openDB,                     // func(config.Config) (*sql.DB, error)
		NewPostgresUserRepository,  // func(*sql.DB) *PostgresUserRepository
		wire.Bind(new(UserRepository), new(*PostgresUserRepository)),
		wire.Value(BcryptPasswordHasher{}),
		wire.Bind(new(PasswordHasher), new(BcryptPasswordHasher)),
		provideLogger,
		NewUserService,
	)
	return nil, nil // body replaced by generated code
}
```

### Runtime Container (uber-go/fx)

```go
// fx builds the graph at runtime from provided constructors and manages
// lifecycles (start/stop hooks). Useful for large services.
func main() {
	fx.New(
		fx.Provide(
			config.Load,
			openDB,
			NewPostgresUserRepository,
			func(r *PostgresUserRepository) UserRepository { return r },
			func() PasswordHasher { return BcryptPasswordHasher{} },
			func() Logger { return ConsoleLogger{} },
			NewUserService,
			NewUserHandler,
		),
		fx.Invoke(startHTTPServer),
	).Run()
}
```

## Lifetimes / Scopes

```go
// Singleton — construct once at startup and share the pointer everywhere.
logger := ConsoleLogger{}          // one value, passed to every consumer
db := mustOpenDB(cfg.DatabaseURL)  // *sql.DB is a shared, concurrency-safe pool

// Per-request — construct inside the handler (or derive from the request context)
// so each request gets its own instance.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reqCtx := RequestContext{TraceID: r.Header.Get("X-Trace-Id")}
	validator := NewRequestValidator(reqCtx) // fresh per request
	_ = validator
}
```

## Factory Pattern with DI

```go
// When you need a runtime decision, inject a factory abstraction.
type PaymentGatewayFactory interface {
	Create(kind PaymentType) (PaymentGateway, error)
}

type DefaultPaymentGatewayFactory struct {
	stripe PaymentGateway
	paypal PaymentGateway
}

func (f *DefaultPaymentGatewayFactory) Create(kind PaymentType) (PaymentGateway, error) {
	switch kind {
	case "stripe":
		return f.stripe, nil
	case "paypal":
		return f.paypal, nil
	default:
		return nil, fmt.Errorf("unknown payment type: %s", kind)
	}
}

type OrderService struct {
	factory PaymentGatewayFactory
}

func (s *OrderService) ProcessPayment(ctx context.Context, order Order) error {
	gateway, err := s.factory.Create(order.PaymentType)
	if err != nil {
		return err
	}
	_, err = gateway.Charge(ctx, order.Total)
	return err
}
```

## Testing with DI

```go
type fakeRepo struct {
	saved  CreateUserDTO
	result *User
}

func (f *fakeRepo) Save(ctx context.Context, dto CreateUserDTO) (*User, error) {
	f.saved = dto
	return f.result, nil
}
func (f *fakeRepo) FindByID(context.Context, string) (*User, error)    { return nil, nil }
func (f *fakeRepo) FindByEmail(context.Context, string) (*User, error) { return nil, nil }

type fakeHasher struct{ out string }

func (f fakeHasher) Hash(string) (string, error)    { return f.out, nil }
func (f fakeHasher) Verify(string, string) error    { return nil }

type recordingLogger struct{ logs []string }

func (l *recordingLogger) Log(m string)          { l.logs = append(l.logs, m) }
func (l *recordingLogger) Error(string, error)   {}

func TestCreateUser_HashesPasswordBeforeSaving(t *testing.T) {
	repo := &fakeRepo{result: &User{ID: "1"}}
	hasher := fakeHasher{out: "hashed_secret"}
	logger := &recordingLogger{}
	svc := NewUserService(repo, hasher, logger)

	_, err := svc.CreateUser(context.Background(), CreateUserDTO{Email: "test@example.com", Password: "secret"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.saved.Password != "hashed_secret" {
		t.Fatalf("password not hashed before save: %q", repo.saved.Password)
	}
	if len(logger.logs) == 0 || logger.logs[0] != "Creating user" {
		t.Fatalf("expected creation to be logged, got %v", logger.logs)
	}
}
```

## Best Practices

### 1. Depend on Abstractions

```go
// ❌ Depending on a concrete type
type OrderService struct {
	repo *PostgresOrderRepository
}

// ✅ Depending on an interface
type OrderService struct {
	repo OrderRepository
}
```

### 2. Constructor Injection for Required Dependencies

```go
// ✅ Required dependencies passed to the constructor
func NewUserService(repo UserRepository, logger Logger) *UserService {
	return &UserService{repo: repo, logger: logger}
}
```

### 3. Optional Dependencies with Defaults

```go
// ✅ Optional dependencies via functional options with sensible defaults
type CacheService struct {
	store CacheStore
	ttl   time.Duration
}

func NewCacheService(store CacheStore, opts ...CacheOption) *CacheService {
	s := &CacheService{store: store, ttl: time.Hour} // default TTL
	for _, opt := range opts {
		opt(s)
	}
	return s
}
```

### 4. Avoid the Service Locator Anti-Pattern

```go
// ❌ Service Locator — hides dependencies behind a global registry
func (s *OrderService) Process(order Order) {
	repo := ServiceLocator.Get("OrderRepository").(OrderRepository)
	logger := ServiceLocator.Get("Logger").(Logger)
	_ = repo
	_ = logger
}

// ✅ Explicit dependencies as fields
type OrderService struct {
	repo   OrderRepository
	logger Logger
}

func (s *OrderService) Process(order Order) {
	// Dependencies are explicit and visible in the struct
}
```

## Summary

| Benefit | Description |
|---------|-------------|
| Testability | Easy to substitute fakes for dependencies |
| Flexibility | Swap implementations without code changes |
| Maintainability | Clear dependency graph |
| Reusability | Components work with any implementation |
| Separation | Types focus on their responsibility |
