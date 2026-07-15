---
name: dependency-inversion
description: "Point source-code dependencies at abstractions so high-level policy never imports low-level detail; the high-level package defines the interface it needs. Use when wiring a domain to a database, HTTP client, or other volatile detail. This states interface ownership the Go-idiomatic way."
phase: [design]
category: architecture/principles
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Dependency Inversion Principle (DIP)

## Overview

The Dependency Inversion Principle states:
1. High-level modules should not depend on low-level modules. Both should depend on abstractions.
2. Abstractions should not depend on details. Details should depend on abstractions.

In Go this is especially natural: interfaces are satisfied implicitly, so
the high-level package can **define** the interface it needs and the
low-level package satisfies it without importing it.

## The Problem

```
Traditional Dependency Flow (Problematic):
┌──────────────────┐
│    Handler       │ ─────────────────────────┐
└────────┬─────────┘                          │
         │ depends on                         │
         ▼                                    │
┌──────────────────┐                          │ All dependencies
│    Service       │ ─────────────────────────┤ flow downward
└────────┬─────────┘                          │
         │ depends on                         │
         ▼                                    │
┌──────────────────┐                          │
│   Repository     │ ─────────────────────────┤
└────────┬─────────┘                          │
         │ depends on                         │
         ▼                                    │
┌──────────────────┐                          │
│   MySQL Driver   │ ─────────────────────────┘
└──────────────────┘
```

## The Solution

```
Inverted Dependency Flow (DIP Applied):
┌──────────────────┐
│    Handler       │
└────────┬─────────┘
         │ depends on interface
         ▼
┌──────────────────┐
│  «interface»     │ ◄──────────┐
│  UserService     │            │
└────────┬─────────┘            │
         △                      │
         │ implements           │
┌────────┴─────────┐            │
│  userService     │────────────┤ High-level defines
└────────┬─────────┘            │ the interfaces
         │ depends on interface │
         ▼                      │
┌──────────────────┐            │
│  «interface»     │ ◄──────────┘
│  UserRepository  │
└────────┬─────────┘
         △
         │ implements
┌────────┴─────────┐
│ MySQLUserRepo    │  ← Low-level implements
└──────────────────┘
```

## Implementation Patterns

### Pattern 1: Constructor Injection

```go
// ❌ Without DIP — tightly coupled to concrete types
type UserService struct {
	users  *MySQLUserRepository  // Direct dependency
	emails *SendGridEmailService // Direct dependency
}

func NewUserService() *UserService {
	return &UserService{
		users:  NewMySQLUserRepository(),  // Constructs its own deps
		emails: NewSendGridEmailService(),
	}
}

// ✅ With DIP — loosely coupled
// Define abstractions where they are consumed (application/domain layer)
type UserRepository interface {
	Save(ctx context.Context, data CreateUserDTO) (User, error)
	FindByID(ctx context.Context, id string) (*User, error)
	FindByEmail(ctx context.Context, email string) (*User, error)
}

type EmailService interface {
	SendWelcome(ctx context.Context, email string) error
}

// Service depends on abstractions, injected via the constructor
type UserService struct {
	users  UserRepository
	emails EmailService
}

func NewUserService(users UserRepository, emails EmailService) *UserService {
	return &UserService{users: users, emails: emails}
}

func (s *UserService) CreateUser(ctx context.Context, data CreateUserDTO) (User, error) {
	user, err := s.users.Save(ctx, data)
	if err != nil {
		return User{}, err
	}
	if err := s.emails.SendWelcome(ctx, user.Email); err != nil {
		return User{}, err
	}
	return user, nil
}

// Infrastructure satisfies the interfaces implicitly (no import of the interface)
type MySQLUserRepository struct{ db *sql.DB }

func (r *MySQLUserRepository) Save(ctx context.Context, d CreateUserDTO) (User, error) { /* ... */ return User{}, nil }
func (r *MySQLUserRepository) FindByID(ctx context.Context, id string) (*User, error)  { /* ... */ return nil, nil }
func (r *MySQLUserRepository) FindByEmail(ctx context.Context, e string) (*User, error) { /* ... */ return nil, nil }

type SendGridEmailService struct{ apiKey string }

func (s *SendGridEmailService) SendWelcome(ctx context.Context, email string) error { /* ... */ return nil }

// Composition at startup
func main() {
	repo := &MySQLUserRepository{db: openDB()}
	emails := &SendGridEmailService{apiKey: os.Getenv("SENDGRID_KEY")}
	svc := NewUserService(repo, emails)
	_ = svc
}
```

### Pattern 2: DI Container / Wiring

```go
// Go favors explicit wiring. For larger graphs, google/wire generates it,
// or uber-go/fx provides a runtime container. Manual wiring is often enough.

// A tiny hand-rolled container: build the graph once at startup.
type App struct {
	Users  UserRepository
	Emails EmailService
	Svc    *UserService
}

func BuildApp(cfg Config) (*App, error) {
	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		return nil, err
	}
	users := &MySQLUserRepository{db: db}
	emails := &SendGridEmailService{apiKey: cfg.SendGridKey}
	return &App{
		Users:  users,
		Emails: emails,
		Svc:    NewUserService(users, emails),
	}, nil
}

// With google/wire, you declare providers and a generated injector wires them:
//
//   func InitUserService(cfg Config) (*UserService, error) {
//       wire.Build(NewUserService, provideUserRepo, provideEmailService)
//       return nil, nil
//   }
```

### Pattern 3: Factory Pattern with DIP

```go
// When you need a runtime decision
type PaymentGateway interface {
	Charge(ctx context.Context, amount float64) (ChargeResult, error)
	Refund(ctx context.Context, chargeID string) (RefundResult, error)
}

type PaymentGatewayFactory interface {
	Create(kind PaymentType) (PaymentGateway, error)
}

type DefaultPaymentGatewayFactory struct {
	stripe *StripeGateway
	paypal *PayPalGateway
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

// Service uses the factory abstraction
type PaymentService struct {
	factory PaymentGatewayFactory
}

func (s *PaymentService) ProcessPayment(ctx context.Context, order Order, kind PaymentType) (Payment, error) {
	gateway, err := s.factory.Create(kind)
	if err != nil {
		return Payment{}, err
	}
	result, err := gateway.Charge(ctx, order.Total)
	if err != nil {
		return Payment{}, err
	}
	return NewPayment(order.ID, result), nil
}
```

## Layer Organization with DIP

```
internal/
├── domain/                       # Core business logic (no external deps)
│   ├── user.go                   # User entity
│   └── errors.go
│
├── application/                  # Use cases + the ports they need
│   ├── user_service.go           # defines UserRepository, EmailService
│   └── dto.go
│
├── infrastructure/               # Adapters that satisfy the ports
│   ├── mysql/
│   │   └── user_repository.go    # satisfies UserRepository
│   ├── postgres/
│   │   └── user_repository.go
│   └── email/
│       ├── sendgrid.go           # satisfies EmailService
│       └── ses.go
│
└── presentation/                 # HTTP/gRPC/CLI (depends on application)
    └── http/
        └── handlers.go
```

## Dependency Direction Rules

```go
// ✅ CORRECT: the consumer defines the interface, infrastructure satisfies it.

// application/user_service.go (HIGH-LEVEL) — owns the interface it needs
package application

type UserRepository interface {
	Save(ctx context.Context, user User) error
	FindByID(ctx context.Context, id string) (*User, error)
}

// infrastructure/mysql/user_repository.go (LOW-LEVEL)
package mysql

// Implicitly satisfies application.UserRepository — no need to import it.
type UserRepository struct{ db *sql.DB }

func (r *UserRepository) Save(ctx context.Context, u application.User) error { /* ... */ return nil }
func (r *UserRepository) FindByID(ctx context.Context, id string) (*application.User, error) { /* ... */ return nil, nil }


// ❌ WRONG: high-level imports an infrastructure-specific interface.

// infrastructure/mysql/repository.go (LOW-LEVEL defining the abstraction)
package mysql

type Repository[T any] interface { // infrastructure-flavored
	Query(sql string) ([]T, error)
	Execute(sql string) error
}

// application/user_service.go (HIGH-LEVEL depending on low-level)
import "myapp/infrastructure/mysql" // Wrong direction!

type UserService struct {
	repo mysql.Repository[User] // Coupled to MySQL!
}
```

## Testing Benefits

```go
// Easy to test with fake implementations of the interfaces.
type fakeUserRepo struct {
	saved   *User
	saveErr error
}

func (f *fakeUserRepo) Save(ctx context.Context, d CreateUserDTO) (User, error) {
	if f.saveErr != nil {
		return User{}, f.saveErr
	}
	u := User{ID: "1", Email: d.Email, Name: d.Name}
	f.saved = &u
	return u, nil
}
func (f *fakeUserRepo) FindByID(context.Context, string) (*User, error)    { return nil, nil }
func (f *fakeUserRepo) FindByEmail(context.Context, string) (*User, error) { return nil, nil }

type fakeEmails struct{ welcomed []string }

func (f *fakeEmails) SendWelcome(ctx context.Context, email string) error {
	f.welcomed = append(f.welcomed, email)
	return nil
}

func TestCreateUser_SendsWelcomeEmail(t *testing.T) {
	repo := &fakeUserRepo{}
	emails := &fakeEmails{}
	svc := NewUserService(repo, emails)

	user, err := svc.CreateUser(context.Background(), CreateUserDTO{Email: "test@example.com", Name: "Test"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := emails.welcomed; len(got) != 1 || got[0] != "test@example.com" {
		t.Fatalf("welcome email not sent: %v", got)
	}
	if user.ID != "1" {
		t.Fatalf("unexpected user: %+v", user)
	}
}

func TestCreateUser_NoEmailWhenSaveFails(t *testing.T) {
	repo := &fakeUserRepo{saveErr: errors.New("DB error")}
	emails := &fakeEmails{}
	svc := NewUserService(repo, emails)

	if _, err := svc.CreateUser(context.Background(), CreateUserDTO{Email: "test@example.com"}); err == nil {
		t.Fatal("expected error")
	}
	if len(emails.welcomed) != 0 {
		t.Fatal("welcome email should not have been sent")
	}
}
```

## Common Violations

### 1. Concrete Type Dependencies

```go
// ❌ Depending on a concrete client
type OrderService struct {
	stripe *stripe.Client // Concrete!
}

// ✅ Depending on an abstraction
type OrderService struct {
	gateway PaymentGateway
}
```

### 2. Framework Dependencies in Domain

```go
// ❌ Domain entity coupled to the ORM's tags/base type
type User struct {
	gorm.Model        // framework type embedded in the domain!
	Email      string `gorm:"uniqueIndex"`
}

// ✅ Pure domain entity — no persistence concerns
type User struct {
	ID    string
	Email string
	Name  string
}

// GORM persistence model kept separate in infrastructure
type UserEntity struct {
	ID    string `gorm:"primaryKey"`
	Email string `gorm:"uniqueIndex"`
	Name  string
}
```

### 3. Package-Level Function Dependencies

```go
// ❌ Direct package-level calls can't be substituted in tests
type UserService struct{}

func (s *UserService) HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost) // hard-wired
	return string(b), err
}

// ✅ Injectable behind an interface
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, hash string) error
}

type BcryptPasswordHasher struct{}

func (BcryptPasswordHasher) Hash(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func (BcryptPasswordHasher) Verify(password, hash string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}
```

## Summary

| Aspect | Without DIP | With DIP |
|--------|-------------|----------|
| Coupling | High-level → Low-level | Both → Abstractions |
| Testing | Hard (real dependencies) | Easy (fake interfaces) |
| Flexibility | Hard to change implementations | Swap implementations easily |
| Compile-time | Changes cascade | Isolated changes |
| Dependencies | Point downward | Point toward domain |
