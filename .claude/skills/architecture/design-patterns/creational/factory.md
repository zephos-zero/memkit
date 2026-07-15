---
name: factory-pattern
description: "Encapsulating object creation: factory method, abstract factory, registries, DDD factories. In Go these are usually plain constructor functions or function values, not class hierarchies. Use when construction is non-trivial or selected at runtime. For step-by-step assembly of one object, see builder.md."
phase: [design]
category: architecture/design-patterns/creational
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Factory Pattern

## Overview

Factory patterns encapsulate object creation logic, providing flexibility
in instantiation without exposing creation logic to the client. In Go,
factories are usually plain constructor functions or values of a
function type, rather than class hierarchies.

## Factory Method Pattern

### Problem
```go
// ❌ Client directly creates objects
type OrderService struct {
	smtpHost, smtpUser, smtpPass string
	smtpPort                     int
	twilioSID, twilioToken       string
	twilioNumber                 string
	firebaseKey                  string
}

func (s *OrderService) CreateNotification(kind string) (Notification, error) {
	switch kind {
	case "email":
		return NewEmailNotification(s.smtpHost, s.smtpPort, s.smtpUser, s.smtpPass), nil
	case "sms":
		return NewSMSNotification(s.twilioSID, s.twilioToken, s.twilioNumber), nil
	case "push":
		return NewPushNotification(s.firebaseKey), nil
	default:
		return nil, fmt.Errorf("unknown notification type: %s", kind)
	}
}
```

### Solution
```go
// ✅ Factory Method pattern via an interface
type Notification interface {
	Send(ctx context.Context, message, recipient string) error
}

// A factory knows how to build a Notification.
type NotificationFactory interface {
	CreateNotification() Notification
}

// Notify is the "template method": it depends only on the factory abstraction.
func Notify(ctx context.Context, f NotificationFactory, message, recipient string) error {
	return f.CreateNotification().Send(ctx, message, recipient)
}

type EmailNotificationFactory struct {
	Config EmailConfig
}

func (f EmailNotificationFactory) CreateNotification() Notification {
	return NewEmailNotification(f.Config)
}

type SMSNotificationFactory struct {
	Config SMSConfig
}

func (f SMSNotificationFactory) CreateNotification() Notification {
	return NewSMSNotification(f.Config)
}

// Usage
factory := EmailNotificationFactory{Config: emailConfig}
err := Notify(ctx, factory, "Order confirmed", "user@example.com")
```

## Simple Factory

```go
// Simple Factory — not a GoF pattern but commonly used
type NotificationType string

const (
	NotificationEmail NotificationType = "email"
	NotificationSMS   NotificationType = "sms"
	NotificationPush  NotificationType = "push"
)

type NotificationFactory struct {
	Email EmailConfig
	SMS   SMSConfig
	Push  PushConfig
}

func (f *NotificationFactory) Create(kind NotificationType) (Notification, error) {
	switch kind {
	case NotificationEmail:
		return NewEmailNotification(f.Email), nil
	case NotificationSMS:
		return NewSMSNotification(f.SMS), nil
	case NotificationPush:
		return NewPushNotification(f.Push), nil
	default:
		return nil, fmt.Errorf("unknown notification type: %s", kind)
	}
}

// Usage
factory := &NotificationFactory{Email: emailConfig, SMS: smsConfig, Push: pushConfig}
n, err := factory.Create(NotificationEmail)
if err == nil {
	_ = n.Send(ctx, "Hello", "user@example.com")
}
```

## Abstract Factory Pattern

### When You Need Families of Related Objects

```go
// Abstract Factory for UI components
type Button interface {
	Render() string
	OnClick(handler func())
}

type Input interface {
	Render() string
	Value() string
}

type Modal interface {
	Render() string
	Open()
	Close()
}

// Abstract factory interface
type UIComponentFactory interface {
	CreateButton(label string) Button
	CreateInput(placeholder string) Input
	CreateModal(title string) Modal
}

// Material Design implementation
type MaterialButton struct{ label string }

func (b MaterialButton) Render() string       { return `<button class="mdc-button">` + b.label + `</button>` }
func (b MaterialButton) OnClick(handler func()) { /* ... */ }

type MaterialInput struct{ placeholder string }

func (i MaterialInput) Render() string { return `<input class="mdc-text-field" placeholder="` + i.placeholder + `">` }
func (i MaterialInput) Value() string  { return "" }

type MaterialUIFactory struct{}

func (MaterialUIFactory) CreateButton(label string) Button      { return MaterialButton{label} }
func (MaterialUIFactory) CreateInput(placeholder string) Input  { return MaterialInput{placeholder} }
func (MaterialUIFactory) CreateModal(title string) Modal        { return MaterialModal{title} }

// Bootstrap implementation
type BootstrapButton struct{ label string }

func (b BootstrapButton) Render() string        { return `<button class="btn btn-primary">` + b.label + `</button>` }
func (b BootstrapButton) OnClick(handler func()) { /* ... */ }

type BootstrapUIFactory struct{}

func (BootstrapUIFactory) CreateButton(label string) Button     { return BootstrapButton{label} }
func (BootstrapUIFactory) CreateInput(placeholder string) Input { return BootstrapInput{placeholder} }
func (BootstrapUIFactory) CreateModal(title string) Modal       { return BootstrapModal{title} }

// Usage — the application doesn't know which UI framework is used
type LoginForm struct {
	ui UIComponentFactory
}

func (f LoginForm) Render() string {
	email := f.ui.CreateInput("Email")
	password := f.ui.CreateInput("Password")
	submit := f.ui.CreateButton("Login")
	return "<form>" + email.Render() + password.Render() + submit.Render() + "</form>"
}

// Switch UI framework by changing the factory
materialForm := LoginForm{ui: MaterialUIFactory{}}
bootstrapForm := LoginForm{ui: BootstrapUIFactory{}}
```

## Factory with Registry

```go
// Dynamic registration of factory functions
type PaymentGatewayRegistry struct {
	mu        sync.RWMutex
	factories map[string]func() PaymentGateway
}

func NewPaymentGatewayRegistry() *PaymentGatewayRegistry {
	return &PaymentGatewayRegistry{factories: make(map[string]func() PaymentGateway)}
}

func (r *PaymentGatewayRegistry) Register(kind string, factory func() PaymentGateway) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.factories[kind] = factory
}

func (r *PaymentGatewayRegistry) Create(kind string) (PaymentGateway, error) {
	r.mu.RLock()
	factory, ok := r.factories[kind]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown payment gateway: %s", kind)
	}
	return factory(), nil
}

func (r *PaymentGatewayRegistry) AvailableTypes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	types := make([]string, 0, len(r.factories))
	for k := range r.factories {
		types = append(types, k)
	}
	return types
}

// Registration at application startup
registry := NewPaymentGatewayRegistry()
registry.Register("stripe", func() PaymentGateway { return NewStripeGateway(stripeConfig) })
registry.Register("paypal", func() PaymentGateway { return NewPayPalGateway(paypalConfig) })
registry.Register("braintree", func() PaymentGateway { return NewBraintreeGateway(braintreeConfig) })

// Plugin-style registration
if os.Getenv("ENABLE_CRYPTO_PAYMENTS") != "" {
	registry.Register("bitcoin", func() PaymentGateway { return NewBitcoinGateway(bitcoinConfig) })
}

// Usage
gateway, err := registry.Create("stripe")
if err == nil {
	_, _ = gateway.Charge(ctx, amount)
}
```

## Factory in Domain-Driven Design

```go
// OrderFactory encapsulates complex creation logic
type OrderFactory struct {
	ids       IDGenerator
	pricing   PricingService
	inventory InventoryService
}

func (f *OrderFactory) Create(ctx context.Context, params CreateOrderParams) (*Order, error) {
	// Validate items are available
	for _, item := range params.Items {
		available, err := f.inventory.CheckAvailability(ctx, item.ProductID, item.Quantity)
		if err != nil {
			return nil, err
		}
		if !available {
			return nil, &ProductNotAvailableError{ProductID: item.ProductID}
		}
	}

	// Calculate prices
	orderItems := make([]OrderItem, 0, len(params.Items))
	for _, item := range params.Items {
		price, err := f.pricing.GetPrice(ctx, item.ProductID, params.CustomerID)
		if err != nil {
			return nil, err
		}
		orderItems = append(orderItems, NewOrderItem(item.ProductID, item.Quantity, price))
	}

	// Create order with a generated ID
	return NewOrder(f.ids.Generate(), params.CustomerID, orderItems, params.ShippingAddress), nil
}

// Reconstitute from persistence (no validation needed)
func (f *OrderFactory) Reconstitute(data OrderData) *Order {
	items := make([]OrderItem, len(data.Items))
	for i, item := range data.Items {
		items[i] = ReconstituteOrderItem(item.ProductID, item.Quantity, NewMoney(item.Price, item.Currency))
	}
	return ReconstituteOrder(data.ID, data.CustomerID, items, data.Status, data.CreatedAt)
}
```

## Constructor Functions

```go
// Go uses package-level constructor functions instead of static factory methods.
type Money struct {
	amount   int64 // minor units (cents)
	currency string
}

func ZeroMoney(currency string) Money {
	if currency == "" {
		currency = "USD"
	}
	return Money{amount: 0, currency: currency}
}

func MoneyFromCents(cents int64, currency string) Money {
	if currency == "" {
		currency = "USD"
	}
	return Money{amount: cents, currency: currency}
}

func USD(amount float64) Money {
	return Money{amount: int64(math.Round(amount * 100)), currency: "USD"}
}

func EUR(amount float64) Money {
	return Money{amount: int64(math.Round(amount * 100)), currency: "EUR"}
}

func ParseMoney(value string) (Money, error) {
	m := regexp.MustCompile(`^([A-Z]{3})\s*(\d+(?:\.\d{2})?)$`).FindStringSubmatch(value)
	if m == nil {
		return Money{}, fmt.Errorf("invalid money format: %s", value)
	}
	amount, _ := strconv.ParseFloat(m[2], 64)
	return Money{amount: int64(math.Round(amount * 100)), currency: m[1]}, nil
}

// Usage — clear intent
price := USD(99.99)
zero := ZeroMoney("EUR")
fromDB := MoneyFromCents(9999, "USD")
parsed, _ := ParseMoney("USD 49.99")
```

## When to Use

| Pattern | Use Case |
|---------|----------|
| Simple Factory | Single type hierarchy, central creation |
| Factory Method | Caller supplies a factory that decides which type to create |
| Abstract Factory | Families of related objects |
| Registry | Plugin architecture, runtime registration |

## Benefits

- Decouples creation from usage
- Centralizes complex creation logic
- Enables testing with fake factories
- Supports the Open/Closed principle
