---
name: observer-pattern
description: "One-to-many event notification: typed event systems, pub/sub over channels, domain events. Use when a state change must fan out to decoupled in-process subscribers. For cross-service eventing, see distributed-systems/event-driven.md."
phase: [design]
category: architecture/design-patterns/behavioral
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Observer Pattern

## Overview

The Observer pattern defines a one-to-many dependency between objects so
that when one object changes state, all its dependents are notified and
updated automatically. In Go this is expressed with interfaces, callback
functions, or channels.

## Basic Implementation

```go
// Observer interface
type Observer[T any] interface {
	Update(event T)
}

// Subject (Observable) interface
type Subject[T any] interface {
	Subscribe(observer Observer[T])
	Unsubscribe(observer Observer[T])
	Notify(event T)
}

// Concrete subject
type EventEmitter[T any] struct {
	mu        sync.RWMutex
	observers map[Observer[T]]struct{}
}

func NewEventEmitter[T any]() *EventEmitter[T] {
	return &EventEmitter[T]{observers: make(map[Observer[T]]struct{})}
}

func (e *EventEmitter[T]) Subscribe(observer Observer[T]) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.observers[observer] = struct{}{}
}

func (e *EventEmitter[T]) Unsubscribe(observer Observer[T]) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.observers, observer)
}

func (e *EventEmitter[T]) Notify(event T) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for observer := range e.observers {
		observer.Update(event)
	}
}

// Usage
type StockPrice struct {
	Symbol string
	Price  float64
	Change float64
}

type StockTicker struct {
	*EventEmitter[StockPrice]
}

func (t *StockTicker) UpdatePrice(symbol string, price, change float64) {
	t.Notify(StockPrice{Symbol: symbol, Price: price, Change: change})
}

type StockDisplay struct{}

func (StockDisplay) Update(event StockPrice) {
	sign := ""
	if event.Change > 0 {
		sign = "+"
	}
	fmt.Printf("%s: $%.2f (%s%.1f%%)\n", event.Symbol, event.Price, sign, event.Change)
}

type StockAlert struct {
	Threshold float64
}

func (a StockAlert) Update(event StockPrice) {
	if math.Abs(event.Change) > a.Threshold {
		fmt.Printf("ALERT: %s moved %.1f%%!\n", event.Symbol, event.Change)
	}
}

ticker := &StockTicker{EventEmitter: NewEventEmitter[StockPrice]()}
ticker.Subscribe(StockDisplay{})
ticker.Subscribe(StockAlert{Threshold: 5})

ticker.UpdatePrice("AAPL", 150.25, 2.5)
ticker.UpdatePrice("GOOGL", 2750.00, -6.2) // triggers alert
```

## Typed Event System

```go
// Go models a typed event bus with named events and typed handlers.
// Each event type is its own struct; handlers register per type.
type Event interface {
	EventName() string
}

type UserCreated struct {
	UserID string
	Email  string
}

func (UserCreated) EventName() string { return "user:created" }

type OrderPlaced struct {
	OrderID string
	UserID  string
	Total   float64
}

func (OrderPlaced) EventName() string { return "order:placed" }

// Typed handler registration helper keeps type safety at the call site.
type EventBus struct {
	mu       sync.RWMutex
	handlers map[string][]func(Event)
}

func NewEventBus() *EventBus {
	return &EventBus{handlers: make(map[string][]func(Event))}
}

// On registers a strongly-typed handler and returns an unsubscribe function.
func On[E Event](bus *EventBus, handler func(E)) func() {
	var zero E
	name := zero.EventName()
	wrapped := func(e Event) { handler(e.(E)) }

	bus.mu.Lock()
	bus.handlers[name] = append(bus.handlers[name], wrapped)
	idx := len(bus.handlers[name]) - 1
	bus.mu.Unlock()

	return func() {
		bus.mu.Lock()
		defer bus.mu.Unlock()
		bus.handlers[name][idx] = nil // tombstone
	}
}

func (bus *EventBus) Emit(e Event) {
	bus.mu.RLock()
	handlers := bus.handlers[e.EventName()]
	bus.mu.RUnlock()
	for _, h := range handlers {
		if h != nil {
			h(e)
		}
	}
}

// Usage — type-safe subscription and emission
bus := NewEventBus()

On(bus, func(data UserCreated) {
	fmt.Printf("User %s created with email %s\n", data.UserID, data.Email)
})
On(bus, func(data OrderPlaced) {
	fmt.Printf("Order %s placed for $%.2f\n", data.OrderID, data.Total)
})

bus.Emit(UserCreated{UserID: "123", Email: "test@example.com"})
bus.Emit(OrderPlaced{OrderID: "ORD-001", UserID: "123", Total: 99.99})
```

## Async Observer Pattern

```go
// Async observer
type AsyncObserver[T any] interface {
	Handle(ctx context.Context, event T) error
}

type AsyncEventEmitter[T any] struct {
	mu        sync.RWMutex
	observers []AsyncObserver[T]
}

func (e *AsyncEventEmitter[T]) Subscribe(observer AsyncObserver[T]) func() {
	e.mu.Lock()
	e.observers = append(e.observers, observer)
	idx := len(e.observers) - 1
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		e.observers[idx] = nil
		e.mu.Unlock()
	}
}

func (e *AsyncEventEmitter[T]) snapshot() []AsyncObserver[T] {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return slices.Clone(e.observers)
}

// Parallel notification — one goroutine per observer.
func (e *AsyncEventEmitter[T]) NotifyAll(ctx context.Context, event T) {
	var wg sync.WaitGroup
	for _, observer := range e.snapshot() {
		if observer == nil {
			continue
		}
		wg.Add(1)
		go func(o AsyncObserver[T]) {
			defer wg.Done()
			if err := o.Handle(ctx, event); err != nil {
				log.Printf("observer error: %v", err)
			}
		}(observer)
	}
	wg.Wait()
}

// Sequential notification.
func (e *AsyncEventEmitter[T]) NotifySequential(ctx context.Context, event T) {
	for _, observer := range e.snapshot() {
		if observer == nil {
			continue
		}
		if err := observer.Handle(ctx, event); err != nil {
			log.Printf("observer error: %v", err)
		}
	}
}

// With per-observer timeout (via context).
func (e *AsyncEventEmitter[T]) NotifyWithTimeout(ctx context.Context, event T, timeout time.Duration) {
	var wg sync.WaitGroup
	for _, observer := range e.snapshot() {
		if observer == nil {
			continue
		}
		wg.Add(1)
		go func(o AsyncObserver[T]) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			if err := o.Handle(cctx, event); err != nil {
				log.Printf("observer error: %v", err)
			}
		}(observer)
	}
	wg.Wait()
}

// Example: order processing with async observers
type InventoryObserver struct {
	inventory InventoryService
}

func (o InventoryObserver) Handle(ctx context.Context, event OrderEvent) error {
	if event.Type == "order:placed" {
		return o.inventory.Reserve(ctx, event.OrderID, event.Items)
	}
	return nil
}

type EmailObserver struct {
	emails EmailService
}

func (o EmailObserver) Handle(ctx context.Context, event OrderEvent) error {
	if event.Type == "order:placed" {
		return o.emails.SendOrderConfirmation(ctx, event.UserID, event.OrderID)
	}
	return nil
}
```

## Pub/Sub with Channels

```go
// Channels are Go's native decoupling primitive for pub/sub.
type PubSub struct {
	mu       sync.RWMutex
	channels map[string]map[int]chan any
	nextID   int
}

func NewPubSub() *PubSub {
	return &PubSub{channels: make(map[string]map[int]chan any)}
}

// Subscribe returns a receive-only channel and an unsubscribe function.
func (ps *PubSub) Subscribe(topic string) (<-chan any, func()) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.channels[topic] == nil {
		ps.channels[topic] = make(map[int]chan any)
	}
	id := ps.nextID
	ps.nextID++
	ch := make(chan any, 16)
	ps.channels[topic][id] = ch

	return ch, func() {
		ps.mu.Lock()
		defer ps.mu.Unlock()
		if subs, ok := ps.channels[topic]; ok {
			delete(subs, id)
			close(ch)
		}
	}
}

func (ps *PubSub) Publish(topic string, message any) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	for _, ch := range ps.channels[topic] {
		select {
		case ch <- message:
		default: // drop if the subscriber is not keeping up
		}
	}
}

// Usage
pubsub := NewPubSub()

orders, unsubscribe := pubsub.Subscribe("orders:placed")
defer unsubscribe()

go func() {
	for msg := range orders {
		fmt.Println("New order:", msg)
	}
}()

pubsub.Publish("orders:placed", map[string]any{"orderId": "123", "total": 99.99})
```

## Observable State Container

```go
// Observable state container
type ObservableState[T any] struct {
	mu        sync.RWMutex
	state     T
	nextID    int
	listeners map[int]func(T)
}

func NewObservableState[T any](initial T) *ObservableState[T] {
	return &ObservableState[T]{state: initial, listeners: make(map[int]func(T))}
}

func (o *ObservableState[T]) State() T {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.state
}

// SetState applies an updater and notifies listeners with the new state.
func (o *ObservableState[T]) SetState(update func(prev T) T) {
	o.mu.Lock()
	o.state = update(o.state)
	next := o.state
	listeners := make([]func(T), 0, len(o.listeners))
	for _, l := range o.listeners {
		listeners = append(listeners, l)
	}
	o.mu.Unlock()

	for _, l := range listeners {
		l(next)
	}
}

func (o *ObservableState[T]) Subscribe(listener func(T)) func() {
	o.mu.Lock()
	id := o.nextID
	o.nextID++
	o.listeners[id] = listener
	o.mu.Unlock()
	return func() {
		o.mu.Lock()
		delete(o.listeners, id)
		o.mu.Unlock()
	}
}

// Usage
type AppState struct {
	User          *User
	Cart          []CartItem
	Notifications []Notification
}

store := NewObservableState(AppState{})

// Subscribe to state changes and derive what you care about.
unsubscribe := store.Subscribe(func(s AppState) {
	fmt.Printf("Cart has %d items\n", len(s.Cart))
})
defer unsubscribe()

// Update state immutably
store.SetState(func(s AppState) AppState {
	s.Cart = append(s.Cart, CartItem{ProductID: "123", Quantity: 1})
	return s
})
```

## Domain Events

```go
// Domain event interface
type DomainEvent interface {
	EventType() string
	OccurredOn() time.Time
}

type baseEvent struct {
	occurredOn time.Time
}

func (e baseEvent) OccurredOn() time.Time { return e.occurredOn }

// Concrete events
type OrderPlacedEvent struct {
	baseEvent
	OrderID    string
	CustomerID string
	Total      float64
}

func (OrderPlacedEvent) EventType() string { return "OrderPlaced" }

type OrderShippedEvent struct {
	baseEvent
	OrderID        string
	TrackingNumber string
}

func (OrderShippedEvent) EventType() string { return "OrderShipped" }

// Domain event dispatcher
type DomainEventDispatcher struct {
	mu       sync.RWMutex
	handlers map[string][]func(context.Context, DomainEvent) error
}

func NewDomainEventDispatcher() *DomainEventDispatcher {
	return &DomainEventDispatcher{handlers: make(map[string][]func(context.Context, DomainEvent) error)}
}

func (d *DomainEventDispatcher) Register(eventType string, handler func(context.Context, DomainEvent) error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.handlers[eventType] = append(d.handlers[eventType], handler)
}

func (d *DomainEventDispatcher) Dispatch(ctx context.Context, event DomainEvent) error {
	d.mu.RLock()
	handlers := d.handlers[event.EventType()]
	d.mu.RUnlock()
	for _, h := range handlers {
		if err := h(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

func (d *DomainEventDispatcher) DispatchAll(ctx context.Context, events []DomainEvent) error {
	for _, event := range events {
		if err := d.Dispatch(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

// Usage with aggregates
type Order struct {
	ID             string
	CustomerID     string
	Total          float64
	Status         string
	TrackingNumber string
	events         []DomainEvent
}

func (o *Order) Place() {
	o.Status = "placed"
	o.events = append(o.events, OrderPlacedEvent{
		baseEvent:  baseEvent{occurredOn: time.Now()},
		OrderID:    o.ID,
		CustomerID: o.CustomerID,
		Total:      o.Total,
	})
}

func (o *Order) Ship(trackingNumber string) {
	o.Status = "shipped"
	o.TrackingNumber = trackingNumber
	o.events = append(o.events, OrderShippedEvent{
		baseEvent:      baseEvent{occurredOn: time.Now()},
		OrderID:        o.ID,
		TrackingNumber: trackingNumber,
	})
}

// PullEvents returns and clears the buffered events.
func (o *Order) PullEvents() []DomainEvent {
	events := o.events
	o.events = nil
	return events
}

// Register handlers
dispatcher := NewDomainEventDispatcher()

dispatcher.Register("OrderPlaced", func(ctx context.Context, e DomainEvent) error {
	ev := e.(OrderPlacedEvent)
	return emailService.SendOrderConfirmation(ctx, ev.CustomerID, ev.OrderID)
})
dispatcher.Register("OrderPlaced", func(ctx context.Context, e DomainEvent) error {
	return analyticsService.TrackOrder(ctx, e.(OrderPlacedEvent))
})
dispatcher.Register("OrderShipped", func(ctx context.Context, e DomainEvent) error {
	ev := e.(OrderShippedEvent)
	return emailService.SendShippingNotification(ctx, ev.OrderID, ev.TrackingNumber)
})

// In the repository, dispatch events after persisting the aggregate.
func (r *OrderRepository) Save(ctx context.Context, order *Order) error {
	if err := r.db.Save(ctx, order); err != nil {
		return err
	}
	return r.dispatcher.DispatchAll(ctx, order.PullEvents())
}
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Loose Coupling | Subjects and observers don't know each other directly |
| Open/Closed | Add observers without modifying the subject |
| Broadcast | One notification reaches all interested parties |
| Dynamic | Add/remove observers at runtime |

## When to Use

- State changes should trigger multiple actions
- Decoupled event-driven systems
- UI updates from model changes
- Cross-cutting concerns (logging, analytics)
- Implementing message queues
