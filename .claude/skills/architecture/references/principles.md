# Architecture Principles Reference

## SOLID Principles

### Single Responsibility Principle (SRP)

> A type should have only one reason to change.

```go
// ❌ Multiple responsibilities
type User struct{}

func (u *User) Save() error           { return nil } // database
func (u *User) SendEmail() error      { return nil } // email
func (u *User) GenerateReport() string { return "" } // report

// ✅ Single responsibility each
type User struct {
	ID    string
	Name  string
	Email string
}

type UserRepository struct{ db *sql.DB }

func (r *UserRepository) Save(ctx context.Context, user User) error { return nil } // database only

type UserEmailService struct{ mailer Mailer }

func (s *UserEmailService) SendWelcomeEmail(ctx context.Context, user User) error { return nil } // email only
```

### Open/Closed Principle (OCP)

> Open for extension, closed for modification.

```go
// ❌ Must modify to add payment types
type PaymentProcessor struct{}

func (p *PaymentProcessor) Process(kind string, amount float64) error {
	switch kind {
	case "credit_card": // ...
	case "paypal": // ...
	// must add a new case for each type
	}
	return nil
}

// ✅ Open for extension via new implementations
type PaymentMethod interface {
	Process(ctx context.Context, amount float64) (PaymentResult, error)
}

type CreditCardPayment struct{}

func (CreditCardPayment) Process(ctx context.Context, amount float64) (PaymentResult, error) { return PaymentResult{}, nil }

type PayPalPayment struct{}

func (PayPalPayment) Process(ctx context.Context, amount float64) (PaymentResult, error) { return PaymentResult{}, nil }

// Add a new payment type without modifying existing code
type StripePayment struct{}

func (StripePayment) Process(ctx context.Context, amount float64) (PaymentResult, error) { return PaymentResult{}, nil }
```

### Liskov Substitution Principle (LSP)

> Implementations must be substitutable for the interface they satisfy.

```go
// ❌ Square embedding Rectangle breaks caller expectations
type Rectangle struct{ width, height float64 }

func (r *Rectangle) SetWidth(w float64)  { r.width = w }
func (r *Rectangle) SetHeight(h float64) { r.height = h }

type Square struct{ Rectangle }

func (s *Square) SetWidth(w float64) {
	s.width = w
	s.height = w // violates expected behavior!
}

// ✅ Use an interface for shared behavior
type Shape interface {
	Area() float64
}

type Rect struct{ width, height float64 }

func (r Rect) Area() float64 { return r.width * r.height }

type Sq struct{ side float64 }

func (s Sq) Area() float64 { return s.side * s.side }
```

### Interface Segregation Principle (ISP)

> Clients should not depend on methods they don't use.

```go
// ❌ Fat interface forces unnecessary implementations
type Worker interface {
	Work()
	Eat()
	Sleep()
}

type Robot struct{}

func (Robot) Work()  { /* OK */ }
func (Robot) Eat()   { panic("robots don't eat") }   // forced!
func (Robot) Sleep() { panic("robots don't sleep") } // forced!

// ✅ Segregated interfaces
type Workable interface{ Work() }
type Eatable interface{ Eat() }
type Sleepable interface{ Sleep() }

type Human struct{}

func (Human) Work()  { /* ... */ }
func (Human) Eat()   { /* ... */ }
func (Human) Sleep() { /* ... */ }

type Bot struct{}

func (Bot) Work() { /* ... */ } // no need for Eat() or Sleep()
```

### Dependency Inversion Principle (DIP)

> Depend on abstractions, not concretions.

```go
// ❌ High-level depends on low-level
type UserService struct {
	database *MySQLDatabase // tight coupling!
}

func (s *UserService) CreateUser(data UserData) error { return s.database.Save(data) }

// ✅ Both depend on an abstraction
type Database interface {
	Save(ctx context.Context, data any) error
	Find(ctx context.Context, query any) (any, error)
}

type MySQLDatabase struct{}
type PostgreSQLDatabase struct{}

type UserSvc struct {
	database Database // injected!
}

func NewUserSvc(db Database) *UserSvc { return &UserSvc{database: db} }

func (s *UserSvc) CreateUser(ctx context.Context, data UserData) error {
	return s.database.Save(ctx, data)
}

// Easy to switch implementations
var userService = NewUserSvc(&PostgreSQLDatabase{})
```

## Core Design Principles

### DRY (Don't Repeat Yourself)

```go
// ❌ Duplicated validation
var emailRegex = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func createUser(email string) error {
	if !emailRegex.MatchString(email) {
		return errors.New("invalid email")
	}
	return nil
}

func updateEmail(email string) error {
	if !emailRegex.MatchString(email) {
		return errors.New("invalid email")
	}
	return nil
}

// ✅ Single source of truth
type Email struct {
	value string
}

func NewEmail(value string) (Email, error) {
	if !emailRegex.MatchString(value) {
		return Email{}, errors.New("invalid email")
	}
	return Email{value: strings.ToLower(value)}, nil
}

func (e Email) String() string { return e.value }
```

### KISS (Keep It Simple, Stupid)

```go
// ❌ Over-engineered
type UserManagerFactoryBuilderImpl struct {
	builderConfig   BuilderConfiguration
	factoryStrategy FactoryStrategy
	// ... 200 lines of abstraction
}

func (b *UserManagerFactoryBuilderImpl) CreateUserManager() UserManager {
	return NewUserManagerImpl(b.builderConfig)
}

// ✅ Simple and direct
type UserService struct {
	repo UserRepository
}

func (s *UserService) GetUser(ctx context.Context, id string) (*User, error) {
	return s.repo.FindByID(ctx, id)
}

func (s *UserService) CreateUser(ctx context.Context, data CreateUserData) (*User, error) {
	user := NewUser(data)
	if err := s.repo.Save(ctx, user); err != nil {
		return nil, err
	}
	return &user, nil
}
```

### YAGNI (You Aren't Gonna Need It)

```go
// ❌ Speculative fields
type User struct {
	ID                string
	Name              string
	Email             string
	FutureFeatureFlag bool           // "we might need this"
	LegacySystemID    string         // "just in case"
	AnalyticsMetadata map[string]any // "could be useful"
}

// ✅ Only what's needed now
type User struct {
	ID    string
	Name  string
	Email string
}
```

### Separation of Concerns

```go
// ❌ Mixed concerns
func (h *OrderHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var body struct{ Items []Item }
	json.NewDecoder(r.Body).Decode(&body)

	// Validation
	if len(body.Items) == 0 {
		http.Error(w, "items required", 400)
		return
	}
	// Business logic
	var total int64
	for _, i := range body.Items {
		total += i.Price * int64(i.Qty)
	}
	// Persistence
	h.db.Exec(`INSERT INTO orders ...`)
	// Notification
	h.emails.Send(ctx, "customer@example.com", "Order confirmed")
}

// ✅ Separated concerns
// Handler — HTTP handling only
type OrderHandler struct {
	createOrder *CreateOrderUseCase
}

func (h *OrderHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	dto, err := CreateOrderDTOFromRequest(r)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	result, err := h.createOrder.Execute(r.Context(), dto)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, result)
}

// Use case — business logic
type CreateOrderUseCase struct {
	orders        OrderRepository
	notifications NotificationService
}

func (uc *CreateOrderUseCase) Execute(ctx context.Context, dto CreateOrderDTO) (OrderResponse, error) {
	order := NewOrder(dto.Items)
	if err := uc.orders.Save(ctx, order); err != nil {
		return OrderResponse{}, err
	}
	uc.notifications.NotifyOrderCreated(ctx, order)
	return OrderToResponse(order), nil
}

// Repository — persistence only; NotificationService — email only.
```

## Dependency Inversion in Practice

### Constructor Injection

```go
// Preferred — explicit dependencies
type OrderService struct {
	orders   OrderRepository
	payments PaymentGateway
	emails   EmailService
}

func NewOrderService(orders OrderRepository, payments PaymentGateway, emails EmailService) *OrderService {
	return &OrderService{orders: orders, payments: payments, emails: emails}
}
```

### Interface-Based Dependencies

```go
// The consuming (domain/application) package defines the interface.
type OrderRepository interface {
	Save(ctx context.Context, order Order) error
	FindByID(ctx context.Context, id OrderID) (*Order, error)
}

// Infrastructure satisfies it implicitly.
type PostgresOrderRepository struct {
	db *sql.DB
}

func (r *PostgresOrderRepository) Save(ctx context.Context, order Order) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO orders ...`, toPersistence(order)...)
	return err
}

func (r *PostgresOrderRepository) FindByID(ctx context.Context, id OrderID) (*Order, error) {
	row := r.db.QueryRowContext(ctx, `SELECT * FROM orders WHERE id = $1`, id)
	return scanOrder(row)
}
```

### Wiring the Graph

```go
// Go favors explicit wiring at the composition root (main).
func buildOrderService(db *sql.DB, cfg Config) *OrderService {
	orders := &PostgresOrderRepository{db: db}
	payments := NewStripePaymentGateway(cfg.StripeKey)
	emails := NewSendGridEmailService(cfg.SendGridKey)
	return NewOrderService(orders, payments, emails)
}
// For larger graphs, google/wire generates this wiring at compile time.
```

## Common Violations

| Principle | Violation Sign | Fix |
|-----------|----------------|-----|
| SRP | Type has "and" in its name | Split into focused types |
| OCP | Switch/if on a type string | Use polymorphism (interfaces) |
| LSP | Override panics with "not implemented" | Use composition over embedding |
| ISP | Implements unused methods | Split the interface |
| DIP | `new`/concrete construction inside a type | Inject the dependency |
| DRY | Copy-paste code | Extract to a function/type |
| KISS | "Future-proofing" | Build only what's needed |
