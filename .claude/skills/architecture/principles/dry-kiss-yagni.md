---
name: dry-kiss-yagni
description: "DRY, KISS, and YAGNI as a balancing act, and when each is actively wrong. Use when deciding whether to abstract a duplication, add a config knob, or build for a future requirement. In Go, weigh against `a little copying beats a little dependency` (clean-code-principles.md)."
phase: [design]
category: architecture/principles
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# DRY, KISS, YAGNI Principles

## Overview

Three complementary principles that guide software design toward
simplicity, maintainability, and pragmatism.

## DRY - Don't Repeat Yourself

> Every piece of knowledge must have a single, unambiguous,
> authoritative representation within a system.

### Bad Example
```go
// ❌ Duplicated validation logic
type UserController struct{}

func (c *UserController) CreateUser(data UserInput) error {
	// Validation duplicated here
	if data.Email == "" || !strings.Contains(data.Email, "@") {
		return errors.New("invalid email")
	}
	if len(data.Password) < 8 {
		return errors.New("password too short")
	}
	// ... create user
	return nil
}

func (c *UserController) UpdateUser(id string, data UserInput) error {
	// Same validation duplicated!
	if data.Email == "" || !strings.Contains(data.Email, "@") {
		return errors.New("invalid email")
	}
	if len(data.Password) < 8 {
		return errors.New("password too short")
	}
	// ... update user
	return nil
}
```

### Good Example
```go
// ✅ Single source of truth for validation
func ValidateEmail(email string) error {
	if email == "" || !strings.Contains(email, "@") {
		return &ValidationError{Msg: "invalid email format"}
	}
	return nil
}

func ValidatePassword(password string) error {
	if len(password) < 8 {
		return &ValidationError{Msg: "password must be at least 8 characters"}
	}
	return nil
}

func ValidateUser(data UserInput) error {
	if err := ValidateEmail(data.Email); err != nil {
		return err
	}
	return ValidatePassword(data.Password)
}

type UserController struct{}

func (c *UserController) CreateUser(data UserInput) error {
	if err := ValidateUser(data); err != nil {
		return err
	}
	// ... create user
	return nil
}

func (c *UserController) UpdateUser(id string, data UserInput) error {
	if err := ValidateUser(data); err != nil {
		return err
	}
	// ... update user
	return nil
}
```

### DRY Applied to Different Levels

```go
// Configuration - single source
// config/database.go
package config

type DatabaseConfig struct {
	Host     string
	Port     int
	Database string
}

func LoadDatabaseConfig() DatabaseConfig {
	port, _ := strconv.Atoi(getenv("DB_PORT", "5432"))
	return DatabaseConfig{
		Host:     os.Getenv("DB_HOST"),
		Port:     port,
		Database: os.Getenv("DB_NAME"),
	}
}

// Constants - centralized
// domain/status.go
type OrderStatus string

const (
	OrderPending   OrderStatus = "pending"
	OrderConfirmed OrderStatus = "confirmed"
	OrderShipped   OrderStatus = "shipped"
	OrderDelivered OrderStatus = "delivered"
	OrderCancelled OrderStatus = "cancelled"
)

// Business rules - single location
// domain/rules/pricing.go
const (
	TaxRate               = 0.10
	FreeShippingThreshold = 100.0
	VIPDiscount           = 0.15
)

func CalculateTax(amount float64) float64 {
	return amount * TaxRate
}

func QualifiesForFreeShipping(amount float64) bool {
	return amount >= FreeShippingThreshold
}
```

### When DRY Goes Wrong (WET - Write Everything Twice)

```go
// ❌ Over-DRY: forced abstraction for unrelated code
func Process(str, kind string) string {
	switch kind {
	case "email":
		return strings.TrimSpace(strings.ToLower(str))
	case "phone":
		return regexp.MustCompile(`\D`).ReplaceAllString(str, "")
	case "name":
		return titleCase(str)
	}
	return str
}

// ✅ Better: let them be separate — they'll evolve differently
func NormalizeEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

func NormalizePhone(phone string) string {
	return regexp.MustCompile(`\D`).ReplaceAllString(phone, "")
}

func NormalizeName(name string) string {
	return titleCase(name)
}
```

## KISS - Keep It Simple, Stupid

> The simplest solution is usually the best solution.

### Bad Example
```go
// ❌ Over-engineered solution
type UserStatusManager struct {
	stateMachine *StateMachine
	history      *StatusHistoryTracker
	notifier     *StatusChangeNotifier
	validator    *StatusTransitionValidator
	eventBus     EventBus
	cache        CacheManager
	audit        AuditLogger
	users        UserRepository
}

func NewUserStatusManager(bus EventBus, cache CacheManager, audit AuditLogger) *UserStatusManager {
	return &UserStatusManager{
		eventBus:     bus,
		cache:        cache,
		audit:        audit,
		stateMachine: NewStateMachine(userStatusTransitions),
		history:      NewStatusHistoryTracker(cache),
		notifier:     NewStatusChangeNotifier(bus),
		validator:    NewStatusTransitionValidator(),
	}
}

func (m *UserStatusManager) SetStatus(ctx context.Context, userID string, newStatus UserStatus) error {
	user, _ := m.users.FindByID(ctx, userID)
	current := user.Status

	if err := m.validator.ValidateTransition(current, newStatus); err != nil {
		return err
	}
	m.stateMachine.Transition(current, newStatus)
	m.history.Record(userID, current, newStatus)

	user.Status = newStatus
	m.users.Save(ctx, user)

	m.notifier.Notify(userID, newStatus)
	m.audit.Log("status_change", map[string]any{"userId": userID, "from": current, "to": newStatus})
	m.cache.Invalidate("user:" + userID)
	return nil
}
```

### Good Example
```go
// ✅ Simple solution that meets requirements
type UserService struct {
	users UserRepository
}

func (s *UserService) UpdateStatus(ctx context.Context, userID string, newStatus UserStatus) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	if !canTransition(user.Status, newStatus) {
		return &InvalidStatusTransitionError{From: user.Status, To: newStatus}
	}

	user.Status = newStatus
	_, err = s.users.Save(ctx, *user)
	return err
}

func canTransition(from, to UserStatus) bool {
	allowed := map[UserStatus][]UserStatus{
		"pending":   {"active", "cancelled"},
		"active":    {"suspended", "cancelled"},
		"suspended": {"active", "cancelled"},
		"cancelled": {},
	}
	return slices.Contains(allowed[from], to)
}
```

### KISS Guidelines

```go
// ✅ Prefer built-in over custom
// Bad: custom slice utilities that reimplement the standard library
// Good: use the stdlib
filtered := slices.DeleteFunc(slices.Clone(items), func(i Item) bool { return !i.Active })
names := make([]string, len(items))
for i, it := range items {
	names[i] = it.Name
}

// ✅ Prefer flat over nested
// Bad: deep nesting
if user != nil {
	if user.IsActive {
		if user.HasPermission("admin") {
			if user.EmailVerified {
				// do something
			}
		}
	}
}
// Good: early returns (guard clauses)
if user == nil {
	return
}
if !user.IsActive {
	return
}
if !user.HasPermission("admin") {
	return
}
if !user.EmailVerified {
	return
}
// do something

// ✅ Prefer explicit over clever
// Good: clear steps
result := make(map[string]Item, len(items))
for _, it := range items {
	result[it.ID] = it
}
```

## YAGNI - You Aren't Gonna Need It

> Don't implement functionality until it's actually needed.

### Bad Example
```go
// ❌ Over-engineering for hypothetical future needs
type UserService struct {
	users         UserRepository
	cache         CacheService        // "We might need caching"
	analytics     AnalyticsService    // "We might want analytics"
	featureFlags  FeatureFlagService  // "We might need feature flags"
	audit         AuditService        // "We might need auditing"
	notifications NotificationService // "We might notify users"
}

func (s *UserService) CreateUser(ctx context.Context, data CreateUserDTO) (*User, error) {
	// Check feature flags for "future" variations
	useNewFlow, _ := s.featureFlags.IsEnabled(ctx, "new_user_flow")
	_ = useNewFlow

	// Create user with "flexible" schema for future fields
	user, err := s.users.Create(ctx, User{
		Email:        data.Email,
		Metadata:     map[string]any{}, // "For future extensibility"
		Tags:         []string{},       // "We might need tags later"
		Preferences:  map[string]any{}, // "Users might have preferences"
		CustomFields: map[string]any{}, // "For custom integrations"
	})
	if err != nil {
		return nil, err
	}

	s.cache.InvalidatePattern(ctx, "users:*")           // "we might need"
	s.analytics.Track(ctx, "user_created", user.ID)     // "we might want"
	s.audit.Log(ctx, "CREATE_USER", user)               // "we might need for compliance"
	return user, nil
}
```

### Good Example
```go
// ✅ Implement what's needed now
type UserService struct {
	users UserRepository
}

func (s *UserService) CreateUser(ctx context.Context, data CreateUserDTO) (*User, error) {
	hashed, err := s.hashPassword(data.Password)
	if err != nil {
		return nil, err
	}
	return s.users.Create(ctx, User{
		Email:    data.Email,
		Name:     data.Name,
		Password: hashed,
	})
}

func (s *UserService) hashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

// Add features when actually needed:
// - Caching: when performance becomes an issue
// - Analytics: when product needs data
// - Audit logging: when compliance requires it
```

### YAGNI Checklist

| Question | If YES | If NO |
|----------|--------|-------|
| Is there a current requirement? | Build it | Don't build it |
| Will it be used this sprint? | Consider it | Defer it |
| Is the cost of adding later high? | Consider carefully | Defer it |
| Does the team have bandwidth? | Maybe | Definitely no |

### YAGNI vs Future-Proofing

```go
// ✅ Good future-proofing: interfaces allow change
type PaymentGateway interface {
	Charge(ctx context.Context, amount float64) (ChargeResult, error)
}

type StripeGateway struct{}

func (StripeGateway) Charge(ctx context.Context, amount float64) (ChargeResult, error) {
	// Stripe implementation
	return ChargeResult{}, nil
}

// ❌ Bad future-proofing: building unused implementations
func NewPaymentGateway(kind string) PaymentGateway {
	// Building 4 implementations when only Stripe is needed
	switch kind {
	case "stripe":
		return StripeGateway{}
	case "paypal", "square", "braintree":
		panic("not implemented")
	}
	return nil
}
```

## Balancing the Principles

### Decision Matrix

| Scenario | DRY | KISS | YAGNI |
|----------|-----|------|-------|
| Duplicated code | Apply | - | - |
| Complex abstraction | - | Question | - |
| Future feature | - | - | Don't build |
| Third duplicate | Apply carefully | Keep simple | Build minimal |

### Practical Example

```go
// Scenario: building an e-commerce checkout

// ❌ Violates all three principles
type UniversalCheckoutProcessor struct{}

func (p *UniversalCheckoutProcessor) Process(ctx context.Context, cart Cart, opts CheckoutOptions) (*Order, error) {
	// Supports 15 payment gateways (YAGNI - only use 2)
	// Complex routing logic (KISS violation)
	// Duplicates validation in multiple places (DRY violation)
	return nil, nil
}

// ✅ Follows all three principles
type CheckoutService struct {
	gateway   PaymentGateway   // Interface (future-proof but simple)
	orders    OrderRepository
	inventory InventoryService
}

func (s *CheckoutService) Checkout(ctx context.Context, cart Cart) (*Order, error) {
	// Single validation point (DRY)
	if err := validateCart(cart); err != nil {
		return nil, err
	}

	// Simple, linear flow (KISS)
	if err := s.inventory.Reserve(ctx, cart.Items); err != nil {
		return nil, err
	}
	payment, err := s.gateway.Charge(ctx, cart.Total)
	if err != nil {
		return nil, err
	}
	return s.orders.Create(ctx, cart, payment)
}

func validateCart(cart Cart) error {
	if len(cart.Items) == 0 {
		return &EmptyCartError{}
	}
	return nil
}
```

## Summary

| Principle | Focus | Question to Ask |
|-----------|-------|-----------------|
| DRY | Eliminate duplication | "Is this knowledge repeated?" |
| KISS | Reduce complexity | "Is this the simplest solution?" |
| YAGNI | Avoid speculation | "Do I need this right now?" |
