# Design Patterns Reference

## Creational Patterns

### Factory Method

```go
// Define a creation interface; let implementations decide which type to build.
type PaymentProcessor interface {
	Process(ctx context.Context, amount float64) (PaymentResult, error)
}

type PaymentProcessorFactory interface {
	Create() PaymentProcessor
}

type StripeProcessorFactory struct{ config StripeConfig }

func (f StripeProcessorFactory) Create() PaymentProcessor { return NewStripeProcessor(f.config) }

type PayPalProcessorFactory struct{ config PayPalConfig }

func (f PayPalProcessorFactory) Create() PaymentProcessor { return NewPayPalProcessor(f.config) }

// Usage
func GetProcessorFactory(kind string) (PaymentProcessorFactory, error) {
	switch kind {
	case "stripe":
		return StripeProcessorFactory{}, nil
	case "paypal":
		return PayPalProcessorFactory{}, nil
	default:
		return nil, fmt.Errorf("unknown payment type: %s", kind)
	}
}
```

### Abstract Factory

```go
// Create families of related objects without naming concrete types.
type UIFactory interface {
	CreateButton() Button
	CreateInput() Input
	CreateModal() Modal
}

type MaterialUIFactory struct{}

func (MaterialUIFactory) CreateButton() Button { return MaterialButton{} }
func (MaterialUIFactory) CreateInput() Input   { return MaterialInput{} }
func (MaterialUIFactory) CreateModal() Modal   { return MaterialModal{} }

type AntDesignFactory struct{}

func (AntDesignFactory) CreateButton() Button { return AntButton{} }
func (AntDesignFactory) CreateInput() Input   { return AntInput{} }
func (AntDesignFactory) CreateModal() Modal   { return AntModal{} }

// Usage
func createUI(factory UIFactory) (Button, Input) {
	return factory.CreateButton(), factory.CreateInput()
}
```

### Builder

```go
// Separate complex object construction from its representation.
type orderClause struct{ column, direction string }

type QueryBuilder struct {
	selectCols []string
	from       string
	wheres     []string
	orderBys   []orderClause
}

func (q *QueryBuilder) Select(cols ...string) *QueryBuilder { q.selectCols = append(q.selectCols, cols...); return q }
func (q *QueryBuilder) From(table string) *QueryBuilder     { q.from = table; return q }
func (q *QueryBuilder) Where(condition string) *QueryBuilder { q.wheres = append(q.wheres, condition); return q }

func (q *QueryBuilder) OrderBy(column, direction string) *QueryBuilder {
	if direction == "" {
		direction = "ASC"
	}
	q.orderBys = append(q.orderBys, orderClause{column, direction})
	return q
}

func (q *QueryBuilder) Build() string {
	sql := "SELECT " + strings.Join(q.selectCols, ", ") + " FROM " + q.from
	if len(q.wheres) > 0 {
		sql += " WHERE " + strings.Join(q.wheres, " AND ")
	}
	if len(q.orderBys) > 0 {
		parts := make([]string, len(q.orderBys))
		for i, o := range q.orderBys {
			parts[i] = o.column + " " + o.direction
		}
		sql += " ORDER BY " + strings.Join(parts, ", ")
	}
	return strings.TrimSpace(sql)
}

// Usage
sql := (&QueryBuilder{}).
	Select("id", "name", "email").
	From("users").
	Where("active = true").
	Where("created_at > NOW() - INTERVAL 30 DAY").
	OrderBy("created_at", "DESC").
	Build()
```

### Singleton

```go
// Ensure a single instance with global access — sync.Once makes it thread-safe.
type ConfigurationManager struct {
	config map[string]any
}

var (
	configInstance *ConfigurationManager
	configOnce     sync.Once
)

func Config() *ConfigurationManager {
	configOnce.Do(func() {
		configInstance = &ConfigurationManager{config: loadFromEnvironment()}
	})
	return configInstance
}

func (c *ConfigurationManager) Get(key string) (any, bool) {
	v, ok := c.config[key]
	return v, ok
}

// Prefer dependency injection over a singleton in most cases.
// A singleton is appropriate for: configuration, logging, connection pools.
```

## Structural Patterns

### Adapter

```go
// Convert one type's interface into the interface clients expect.
type ModernPaymentGateway interface {
	Charge(ctx context.Context, amount Money, card CardDetails) (PaymentResult, error)
}

// Legacy payment system with a different interface
type LegacyPaymentSystem struct{}

func (LegacyPaymentSystem) ProcessPayment(cents int64, cardNumber, expiry, cvv string) bool {
	// Legacy implementation
	return true
}

type LegacyPaymentAdapter struct {
	legacy LegacyPaymentSystem
	newID  func() string
}

func (a LegacyPaymentAdapter) Charge(ctx context.Context, amount Money, card CardDetails) (PaymentResult, error) {
	success := a.legacy.ProcessPayment(amount.Cents(), card.Number, card.Expiry, card.CVV)
	return PaymentResult{Success: success, TransactionID: a.newID()}, nil
}

// Usage
var gateway ModernPaymentGateway = LegacyPaymentAdapter{legacy: LegacyPaymentSystem{}, newID: uuid.NewString}
gateway.Charge(ctx, NewMoney(100, "USD"), cardDetails)
```

### Decorator

```go
// Attach additional responsibilities dynamically by wrapping.
type DataSource interface {
	Read() (string, error)
	Write(data string) error
}

type FileDataSource struct{ Filename string }

func (f FileDataSource) Read() (string, error) {
	b, err := os.ReadFile(f.Filename)
	return string(b), err
}

func (f FileDataSource) Write(data string) error { return os.WriteFile(f.Filename, []byte(data), 0o644) }

type EncryptionDecorator struct{ Wrappee DataSource }

func (d EncryptionDecorator) Read() (string, error) {
	data, err := d.Wrappee.Read()
	if err != nil {
		return "", err
	}
	return decrypt(data), nil
}

func (d EncryptionDecorator) Write(data string) error { return d.Wrappee.Write(encrypt(data)) }

type CompressionDecorator struct{ Wrappee DataSource }

func (d CompressionDecorator) Read() (string, error) {
	data, err := d.Wrappee.Read()
	if err != nil {
		return "", err
	}
	return decompress(data), nil
}

func (d CompressionDecorator) Write(data string) error { return d.Wrappee.Write(compress(data)) }

// Usage — decorators stack
var source DataSource = FileDataSource{Filename: "data.txt"}
source = EncryptionDecorator{Wrappee: source}
source = CompressionDecorator{Wrappee: source}
source.Write("sensitive data") // compressed, then encrypted
```

### Facade

```go
// Provide a unified interface over a subsystem.
type OrderFacade struct {
	inventory    InventoryService
	payment      PaymentService
	shipping     ShippingService
	notification NotificationService
}

func (f *OrderFacade) PlaceOrder(ctx context.Context, order OrderRequest) (OrderResult, error) {
	available, err := f.inventory.CheckAvailability(ctx, order.Items)
	if err != nil {
		return OrderResult{}, err
	}
	if !available {
		return OrderResult{Success: false, Error: "Items not available"}, nil
	}

	reservation, err := f.inventory.Reserve(ctx, order.Items)
	if err != nil {
		return OrderResult{}, err
	}

	payment, err := f.payment.Charge(ctx, order.Total, order.PaymentMethod)
	if err != nil || !payment.Success {
		f.inventory.CancelReservation(ctx, reservation.ID)
		return OrderResult{Success: false, Error: "Payment failed"}, err
	}

	if err := f.inventory.ConfirmReservation(ctx, reservation.ID); err != nil {
		return OrderResult{}, err
	}
	shipment, err := f.shipping.CreateShipment(ctx, order)
	if err != nil {
		f.inventory.CancelReservation(ctx, reservation.ID)
		return OrderResult{}, err
	}
	f.notification.SendOrderConfirmation(ctx, order, shipment)

	return OrderResult{Success: true, OrderID: order.ID, ShipmentID: shipment.ID}, nil
}

// Usage — a simple interface hides complex coordination
facade := &OrderFacade{inventory, payment, shipping, notification}
facade.PlaceOrder(ctx, orderRequest)
```

### Repository

```go
// Mediates between the domain and data-mapping layers.
type Repository[T any, ID comparable] interface {
	FindByID(ctx context.Context, id ID) (*T, error)
	FindAll(ctx context.Context) ([]T, error)
	Save(ctx context.Context, entity T) error
	Delete(ctx context.Context, id ID) error
}

type UserRepository interface {
	Repository[User, UserID]
	FindByEmail(ctx context.Context, email Email) (*User, error)
	FindActiveUsers(ctx context.Context) ([]User, error)
}

type PostgresUserRepository struct {
	db *sql.DB
}

func (r *PostgresUserRepository) FindByID(ctx context.Context, id UserID) (*User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT * FROM users WHERE id = $1`, id)
	return scanUser(row)
}

func (r *PostgresUserRepository) FindByEmail(ctx context.Context, email Email) (*User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT * FROM users WHERE email = $1`, email.Value())
	return scanUser(row)
}

func (r *PostgresUserRepository) Save(ctx context.Context, user User) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, name, email) VALUES ($1, $2, $3)
		 ON CONFLICT (id) DO UPDATE SET name = $2, email = $3`,
		user.ID, user.Name, user.Email)
	return err
}

func (r *PostgresUserRepository) Delete(ctx context.Context, id UserID) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, id)
	return err
}

func (r *PostgresUserRepository) FindActiveUsers(ctx context.Context) ([]User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT * FROM users WHERE active = true`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsers(rows)
}
```

## Behavioral Patterns

### Strategy

```go
// Define a family of interchangeable algorithms.
type PricingStrategy interface {
	Calculate(order Order) Money
}

type StandardPricing struct{}

func (StandardPricing) Calculate(order Order) Money {
	sum := ZeroMoney("USD")
	for _, item := range order.Items {
		sum = sum.Add(item.Price.Multiply(int64(item.Quantity)))
	}
	return sum
}

type MemberPricing struct{ DiscountPercent int64 }

func (m MemberPricing) Calculate(order Order) Money {
	return percentOff(StandardPricing{}.Calculate(order), m.DiscountPercent)
}

type BulkPricing struct{}

func (BulkPricing) Calculate(order Order) Money {
	sum := ZeroMoney("USD")
	for _, item := range order.Items {
		unit := item.Price
		if item.Quantity >= 10 {
			unit = percentOff(unit, 10) // 10% bulk discount
		}
		sum = sum.Add(unit.Multiply(int64(item.Quantity)))
	}
	return sum
}

// Usage
type OrderService struct {
	pricing PricingStrategy
}

func (s *OrderService) CalculateTotal(order Order) Money { return s.pricing.Calculate(order) }

memberService := &OrderService{pricing: MemberPricing{DiscountPercent: 15}}
bulkService := &OrderService{pricing: BulkPricing{}}
```

### Observer

```go
// Define a one-to-many dependency between objects.
type Observer[T any] interface {
	Update(event T)
}

type EventEmitter[T any] struct {
	mu        sync.RWMutex
	observers map[Observer[T]]struct{}
}

func NewEventEmitter[T any]() *EventEmitter[T] {
	return &EventEmitter[T]{observers: make(map[Observer[T]]struct{})}
}

func (e *EventEmitter[T]) Subscribe(observer Observer[T])   { e.mu.Lock(); e.observers[observer] = struct{}{}; e.mu.Unlock() }
func (e *EventEmitter[T]) Unsubscribe(observer Observer[T]) { e.mu.Lock(); delete(e.observers, observer); e.mu.Unlock() }

func (e *EventEmitter[T]) Notify(event T) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for observer := range e.observers {
		observer.Update(event)
	}
}

// Domain event publisher
type OrderEventPublisher struct {
	*EventEmitter[OrderEvent]
}

func (p *OrderEventPublisher) OrderCreated(order Order) {
	p.Notify(OrderEvent{Type: "ORDER_CREATED", Payload: order})
}

func (p *OrderEventPublisher) OrderShipped(order Order, tracking string) {
	p.Notify(OrderEvent{Type: "ORDER_SHIPPED", Payload: shippedPayload{order, tracking}})
}

// Observers
type InventoryObserver struct{}

func (o InventoryObserver) Update(event OrderEvent) {
	if event.Type == "ORDER_CREATED" {
		o.updateInventory(event.Payload)
	}
}

type NotificationObserver struct{}

func (o NotificationObserver) Update(event OrderEvent) {
	if event.Type == "ORDER_SHIPPED" {
		o.sendShippingNotification(event.Payload)
	}
}
```

### Command

```go
// Encapsulate a request as an object, enabling undo/redo and queuing.
type Command interface {
	Execute() error
	Undo() error
}

type AddItemCommand struct {
	cart             *ShoppingCart
	productID        string
	quantity         int
	previousQuantity int
}

func (c *AddItemCommand) Execute() error {
	if existing := c.cart.FindItem(c.productID); existing != nil {
		c.previousQuantity = existing.Quantity
	}
	c.cart.AddItem(c.productID, c.quantity)
	return nil
}

func (c *AddItemCommand) Undo() error {
	if c.previousQuantity == 0 {
		c.cart.RemoveItem(c.productID)
	} else {
		c.cart.SetItemQuantity(c.productID, c.previousQuantity)
	}
	return nil
}

type CommandHistory struct {
	history  []Command
	position int
}

func NewCommandHistory() *CommandHistory { return &CommandHistory{position: -1} }

func (h *CommandHistory) Execute(command Command) error {
	// Drop any commands after the current position (invalidates the redo stack)
	h.history = h.history[:h.position+1]
	if err := command.Execute(); err != nil {
		return err
	}
	h.history = append(h.history, command)
	h.position++
	return nil
}

func (h *CommandHistory) Undo() error {
	if h.position < 0 {
		return nil
	}
	err := h.history[h.position].Undo()
	h.position--
	return err
}

func (h *CommandHistory) Redo() error {
	if h.position >= len(h.history)-1 {
		return nil
	}
	h.position++
	return h.history[h.position].Execute()
}
```

### State

```go
// Let an object alter its behavior when its internal state changes.
type OrderState interface {
	Proceed(order *Order) error
	Cancel(order *Order) error
	Ship(order *Order) error
}

type PendingState struct{}

func (PendingState) Proceed(order *Order) error { order.setState(ConfirmedState{}); return nil }
func (PendingState) Cancel(order *Order) error  { order.setState(CancelledState{}); return nil }
func (PendingState) Ship(order *Order) error    { return errors.New("cannot ship pending order") }

type ConfirmedState struct{}

func (ConfirmedState) Proceed(order *Order) error { order.setState(ProcessingState{}); return nil }
func (ConfirmedState) Cancel(order *Order) error  { order.setState(CancelledState{}); return nil }
func (ConfirmedState) Ship(order *Order) error    { return errors.New("order must be processed before shipping") }

type ProcessingState struct{}

func (ProcessingState) Proceed(order *Order) error { return errors.New("use Ship() to proceed from processing") }
func (ProcessingState) Cancel(order *Order) error  { return errors.New("cannot cancel order in processing") }
func (ProcessingState) Ship(order *Order) error    { order.setState(ShippedState{}); return nil }

type Order struct {
	state OrderState
}

func (o *Order) setState(state OrderState) { o.state = state }
func (o *Order) Proceed() error            { return o.state.Proceed(o) }
func (o *Order) Cancel() error             { return o.state.Cancel(o) }
func (o *Order) Ship() error               { return o.state.Ship(o) }
```

## Pattern Selection Guide

| Need | Pattern | Example |
|------|---------|---------|
| Create objects without specifying type | Factory Method | Payment processor creation |
| Create families of related objects | Abstract Factory | UI component libraries |
| Complex object construction | Builder | SQL query builder |
| Single instance with global access | Singleton | Configuration manager |
| Convert incompatible interfaces | Adapter | Legacy system integration |
| Add behavior dynamically | Decorator | Logging, caching, encryption |
| Simplify a complex subsystem | Facade | Order processing workflow |
| Persistence abstraction | Repository | Data access layer |
| Interchangeable algorithms | Strategy | Pricing, sorting, validation |
| Notify on state changes | Observer | Event-driven systems |
| Encapsulate operations | Command | Undo/redo, task queues |
| Behavior varies by state | State | Workflow, order status |
