---
name: solid-principles
description: "SOLID (SRP, OCP, LSP, ISP, DIP) applied to Go through small interfaces and composition, not class hierarchies. Reach for it when one type does too much, a switch over types keeps growing, or a wide interface forces empty method stubs. For the DIP half in depth, see dependency-inversion.md."
phase: [design]
category: architecture/principles
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# SOLID Principles

## Overview

SOLID is an acronym for five design principles that make software
more understandable, flexible, and maintainable. In Go the same
principles apply, expressed through structs, small interfaces, and
composition rather than class hierarchies.

## S - Single Responsibility Principle

> A type should have only one reason to change.

### Bad Example
```go
// ❌ Type has multiple responsibilities
type User struct {
	Name  string
	Email string
}

// User data management
func (u *User) Save() error {
	// Save to database
	return nil
}

// Email functionality
func (u *User) SendWelcomeEmail() error {
	// Send email
	return nil
}

// Report generation
func (u *User) GenerateReport() string {
	// Generate user report
	return ""
}
```

### Good Example
```go
// ✅ Each type has a single responsibility
type User struct {
	ID    string
	Name  string
	Email string
}

type UserRepository struct {
	db *sql.DB
}

func (r *UserRepository) Save(ctx context.Context, user User) error {
	// Database operations only
	return nil
}

func (r *UserRepository) FindByID(ctx context.Context, id string) (*User, error) {
	// Query operations
	return nil, nil
}

type UserEmailService struct {
	mailer Mailer
}

func (s *UserEmailService) SendWelcomeEmail(ctx context.Context, user User) error {
	// Email operations only
	return nil
}

type UserReportGenerator struct{}

func (g *UserReportGenerator) Generate(user User) string {
	// Report generation only
	return ""
}
```

## O - Open/Closed Principle

> Software entities should be open for extension but closed for modification.

### Bad Example
```go
// ❌ Must modify the function to add new payment types
type PaymentProcessor struct{}

func (p *PaymentProcessor) Process(kind string, amount float64) error {
	switch kind {
	case "credit_card":
		// Process credit card
	case "paypal":
		// Process PayPal
	case "stripe":
		// Process Stripe - had to modify this function!
	}
	return nil
}
```

### Good Example
```go
// ✅ Open for extension via new implementations
type PaymentMethod interface {
	Process(ctx context.Context, amount float64) (PaymentResult, error)
}

type CreditCardPayment struct{}

func (c CreditCardPayment) Process(ctx context.Context, amount float64) (PaymentResult, error) {
	// Credit card logic
	return PaymentResult{}, nil
}

type PayPalPayment struct{}

func (p PayPalPayment) Process(ctx context.Context, amount float64) (PaymentResult, error) {
	// PayPal logic
	return PaymentResult{}, nil
}

// Adding a new payment type doesn't modify existing code
type StripePayment struct{}

func (s StripePayment) Process(ctx context.Context, amount float64) (PaymentResult, error) {
	// Stripe logic
	return PaymentResult{}, nil
}

type PaymentProcessor struct {
	method PaymentMethod
}

func (p *PaymentProcessor) Process(ctx context.Context, amount float64) (PaymentResult, error) {
	return p.method.Process(ctx, amount)
}
```

## L - Liskov Substitution Principle

> Values of an interface should be replaceable by any implementation
> without breaking the program.

### Bad Example
```go
// ❌ Square "is-a" Rectangle breaks caller expectations
type Rectangle struct {
	width, height float64
}

func (r *Rectangle) SetWidth(w float64)  { r.width = w }
func (r *Rectangle) SetHeight(h float64) { r.height = h }
func (r *Rectangle) Area() float64       { return r.width * r.height }

// Embedding Rectangle and overriding setters to keep sides equal
// silently changes the other dimension, violating expectations.
type Square struct {
	Rectangle
}

func (s *Square) SetWidth(w float64) {
	s.width = w
	s.height = w // Violates expected behavior!
}

func (s *Square) SetHeight(h float64) {
	s.width = h
	s.height = h // Violates expected behavior!
}

// This breaks with a Square substituted for a Rectangle
func resizeRectangle(r *Rectangle) {
	r.SetWidth(10)
	r.SetHeight(5)
	fmt.Println(r.Area()) // Expected: 50
}
```

### Good Example
```go
// ✅ Model behavior with an interface, not inheritance
type Shape interface {
	Area() float64
}

type Rectangle struct {
	width, height float64
}

func (r Rectangle) Area() float64 { return r.width * r.height }

type Square struct {
	side float64
}

func (s Square) Area() float64 { return s.side * s.side }
```

## I - Interface Segregation Principle

> Clients should not be forced to depend on methods they don't use.
> Go's small, composable interfaces make this natural.

### Bad Example
```go
// ❌ Fat interface forces unnecessary implementations
type Worker interface {
	Work()
	Eat()
	Sleep()
	AttendMeeting()
	WriteCode()
}

type Robot struct{}

func (Robot) Work()          { /* OK */ }
func (Robot) Eat()           { panic("robots don't eat") }   // Forced!
func (Robot) Sleep()         { panic("robots don't sleep") } // Forced!
func (Robot) AttendMeeting() { /* OK */ }
func (Robot) WriteCode()     { /* OK */ }
```

### Good Example
```go
// ✅ Segregated interfaces
type Workable interface {
	Work()
}

type Eatable interface {
	Eat()
}

type Sleepable interface {
	Sleep()
}

type Programmable interface {
	WriteCode()
}

// Human satisfies all four
type Human struct{}

func (Human) Work()      { /* ... */ }
func (Human) Eat()       { /* ... */ }
func (Human) Sleep()     { /* ... */ }
func (Human) WriteCode() { /* ... */ }

// Robot only satisfies what it needs
type Robot struct{}

func (Robot) Work()      { /* ... */ }
func (Robot) WriteCode() { /* ... */ }
// No need for Eat() or Sleep()
```

## D - Dependency Inversion Principle

> High-level packages should not depend on low-level packages.
> Both should depend on abstractions.

### Bad Example
```go
// ❌ High-level depends on low-level concrete type
type MySQLDatabase struct{}

func (db *MySQLDatabase) Save(data any) error {
	// MySQL specific
	return nil
}

type UserService struct {
	database *MySQLDatabase // Tight coupling!
}

func (s *UserService) CreateUser(data UserData) error {
	return s.database.Save(data)
}
```

### Good Example
```go
// ✅ Both depend on an abstraction
type Database interface {
	Save(ctx context.Context, data any) error
	Find(ctx context.Context, query any) (any, error)
}

type MySQLDatabase struct{}

func (db *MySQLDatabase) Save(ctx context.Context, data any) error       { return nil }
func (db *MySQLDatabase) Find(ctx context.Context, q any) (any, error)   { return nil, nil }

type PostgreSQLDatabase struct{}

func (db *PostgreSQLDatabase) Save(ctx context.Context, data any) error     { return nil }
func (db *PostgreSQLDatabase) Find(ctx context.Context, q any) (any, error) { return nil, nil }

type UserService struct {
	database Database // Injected!
}

func NewUserService(db Database) *UserService {
	return &UserService{database: db}
}

func (s *UserService) CreateUser(ctx context.Context, data UserData) error {
	return s.database.Save(ctx, data)
}

// Easy to switch implementations
var userService = NewUserService(&PostgreSQLDatabase{})
```

## Summary Table

| Principle | Focus | Benefit |
|-----------|-------|---------|
| SRP | One responsibility per type | Easier maintenance |
| OCP | Extend without modifying | Reduced regression risk |
| LSP | Substitutable implementations | Reliable polymorphism |
| ISP | Focused interfaces | Cleaner dependencies |
| DIP | Depend on abstractions | Flexible, testable code |

## Application Guidelines

### When to Apply
- New type/package design
- Refactoring legacy code
- Code review checklist
- Architecture decisions

### Common Violations
- God types (SRP)
- Switch statements on type strings (OCP)
- panic("not implemented") in interface methods (LSP, ISP)
- Direct instantiation of dependencies (DIP)

### Testing Benefits
- SRP: Focused unit tests
- OCP: Test extensions independently
- LSP: Polymorphic test cases work
- ISP: Mock only what's needed
- DIP: Easy dependency mocking with interface fakes
