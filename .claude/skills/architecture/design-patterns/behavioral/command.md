---
name: command-pattern
description: "Encapsulating a request as an object: queues, macros, undo/redo, CQRS commands. Use when you need to parameterize, queue, log, or reverse operations. Overkill for a direct function call."
phase: [design]
category: architecture/design-patterns/behavioral
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Command Pattern

## Overview

The Command pattern encapsulates a request as an object, letting you
parameterize clients with different requests, queue or log requests,
and support undoable operations.

## Basic Implementation

```go
// Command interface
type Command interface {
	Execute(ctx context.Context) error
	Name() string
}

// Undoable is an optional capability; commands that support undo satisfy it.
type Undoable interface {
	Undo(ctx context.Context) error
}

// Concrete commands
type CreateUserCommand struct {
	users         UserService
	data          CreateUserData
	createdUserID string
}

func (c *CreateUserCommand) Execute(ctx context.Context) error {
	user, err := c.users.Create(ctx, c.data)
	if err != nil {
		return err
	}
	c.createdUserID = user.ID
	return nil
}

func (c *CreateUserCommand) Undo(ctx context.Context) error {
	if c.createdUserID != "" {
		return c.users.Delete(ctx, c.createdUserID)
	}
	return nil
}

func (c *CreateUserCommand) Name() string { return "CreateUser: " + c.data.Email }

type UpdateUserCommand struct {
	users        UserService
	userID       string
	updates      UserData
	previousData *UserData
}

func (c *UpdateUserCommand) Execute(ctx context.Context) error {
	// Store previous state for undo
	user, err := c.users.FindByID(ctx, c.userID)
	if err != nil {
		return err
	}
	prev := user.Data()
	c.previousData = &prev
	return c.users.Update(ctx, c.userID, c.updates)
}

func (c *UpdateUserCommand) Undo(ctx context.Context) error {
	if c.previousData != nil {
		return c.users.Update(ctx, c.userID, *c.previousData)
	}
	return nil
}

func (c *UpdateUserCommand) Name() string { return "UpdateUser: " + c.userID }

type DeleteUserCommand struct {
	users       UserService
	userID      string
	deletedUser *UserData
}

func (c *DeleteUserCommand) Execute(ctx context.Context) error {
	user, err := c.users.FindByID(ctx, c.userID)
	if err != nil {
		return err
	}
	data := user.Data()
	c.deletedUser = &data
	return c.users.Delete(ctx, c.userID)
}

func (c *DeleteUserCommand) Undo(ctx context.Context) error {
	if c.deletedUser != nil {
		_, err := c.users.CreateFrom(ctx, *c.deletedUser)
		return err
	}
	return nil
}

func (c *DeleteUserCommand) Name() string { return "DeleteUser: " + c.userID }

// Invoker
type CommandInvoker struct {
	history []Command
	undone  []Command
}

func (i *CommandInvoker) Execute(ctx context.Context, command Command) error {
	if err := command.Execute(ctx); err != nil {
		return err
	}
	i.history = append(i.history, command)
	i.undone = nil // clear the redo stack
	return nil
}

func (i *CommandInvoker) Undo(ctx context.Context) error {
	if len(i.history) == 0 {
		return nil
	}
	command := i.history[len(i.history)-1]
	i.history = i.history[:len(i.history)-1]
	if u, ok := command.(Undoable); ok {
		if err := u.Undo(ctx); err != nil {
			return err
		}
		i.undone = append(i.undone, command)
	}
	return nil
}

func (i *CommandInvoker) Redo(ctx context.Context) error {
	if len(i.undone) == 0 {
		return nil
	}
	command := i.undone[len(i.undone)-1]
	i.undone = i.undone[:len(i.undone)-1]
	if err := command.Execute(ctx); err != nil {
		return err
	}
	i.history = append(i.history, command)
	return nil
}

func (i *CommandInvoker) History() []string {
	names := make([]string, len(i.history))
	for idx, cmd := range i.history {
		names[idx] = cmd.Name()
	}
	return names
}

// Usage
invoker := &CommandInvoker{}

invoker.Execute(ctx, &CreateUserCommand{users: userService, data: CreateUserData{Email: "john@example.com"}})
invoker.Execute(ctx, &UpdateUserCommand{users: userService, userID: "user-1", updates: UserData{Name: "John Doe"}})

fmt.Println(invoker.History())
// [CreateUser: john@example.com UpdateUser: user-1]

invoker.Undo(ctx) // reverts UpdateUser
invoker.Undo(ctx) // reverts CreateUser (deletes user)
invoker.Redo(ctx) // re-creates user
```

## Command Queue

```go
type QueueOptions struct {
	Priority    int
	ScheduledAt time.Time
	MaxRetries  int
}

type queuedCommand struct {
	Command
	id          string
	priority    int
	scheduledAt time.Time
	maxRetries  int
	retryCount  int
}

type CommandQueue struct {
	mu      sync.Mutex
	queue   []*queuedCommand
	running bool
	nextID  func() string
	now     func() time.Time
}

func (q *CommandQueue) Enqueue(command Command, opts QueueOptions) string {
	if opts.MaxRetries == 0 {
		opts.MaxRetries = 3
	}
	qc := &queuedCommand{
		Command:     command,
		id:          q.nextID(),
		priority:    opts.Priority,
		scheduledAt: opts.ScheduledAt,
		maxRetries:  opts.MaxRetries,
	}

	q.mu.Lock()
	q.queue = append(q.queue, qc)
	sort.SliceStable(q.queue, func(i, j int) bool { return q.queue[i].priority > q.queue[j].priority })
	start := !q.running
	q.running = q.running || start
	q.mu.Unlock()

	if start {
		go q.processQueue()
	}
	return qc.id
}

func (q *CommandQueue) processQueue() {
	for {
		q.mu.Lock()
		if len(q.queue) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		cmd := q.queue[0]
		q.queue = q.queue[1:]
		q.mu.Unlock()

		// Deferred until its scheduled time?
		if !cmd.scheduledAt.IsZero() && cmd.scheduledAt.After(q.now()) {
			q.mu.Lock()
			q.queue = append(q.queue, cmd)
			q.mu.Unlock()
			time.Sleep(time.Second)
			continue
		}

		if err := cmd.Execute(context.Background()); err != nil {
			cmd.retryCount++
			if cmd.retryCount < cmd.maxRetries {
				log.Printf("Retry %d/%d: %s", cmd.retryCount, cmd.maxRetries, cmd.Name())
				q.mu.Lock()
				q.queue = append(q.queue, cmd)
				q.mu.Unlock()
			} else {
				log.Printf("Failed after %d retries: %s", cmd.maxRetries, cmd.Name())
			}
			continue
		}
		log.Printf("Executed: %s", cmd.Name())
	}
}

// Usage
queue := &CommandQueue{nextID: uuid.NewString, now: time.Now}

queue.Enqueue(&SendEmailCommand{emails: emailService, data: emailData}, QueueOptions{Priority: 10})
queue.Enqueue(&ProcessPaymentCommand{payments: paymentService, data: paymentData}, QueueOptions{Priority: 20})
queue.Enqueue(&GenerateReportCommand{reports: reportService}, QueueOptions{
	Priority:    5,
	ScheduledAt: time.Now().Add(time.Minute),
})
```

## Macro Commands (Composite)

```go
type MacroCommand struct {
	commands []Command
	name     string
}

func (m *MacroCommand) Execute(ctx context.Context) error {
	for _, command := range m.commands {
		if err := command.Execute(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (m *MacroCommand) Undo(ctx context.Context) error {
	// Undo in reverse order
	for i := len(m.commands) - 1; i >= 0; i-- {
		if u, ok := m.commands[i].(Undoable); ok {
			if err := u.Undo(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *MacroCommand) Name() string { return m.name }

// Usage: create-order workflow
createOrderWorkflow := &MacroCommand{
	name: "CreateOrder",
	commands: []Command{
		&ValidateInventoryCommand{inventory: inventoryService, items: orderItems},
		&ReserveInventoryCommand{inventory: inventoryService, items: orderItems},
		&ProcessPaymentCommand{payments: paymentService, data: paymentData},
		&CreateOrderRecordCommand{orders: orderService, data: orderData},
		&SendConfirmationEmailCommand{emails: emailService, to: customerEmail},
	},
}

invoker := &CommandInvoker{}
invoker.Execute(ctx, createOrderWorkflow)

// Undo the entire workflow
invoker.Undo(ctx)
```

## Command with Result

```go
// Go generics let a command return a typed result.
type CommandWithResult[T any] interface {
	Execute(ctx context.Context) (T, error)
	Name() string
}

type CreateOrderCommand struct {
	orders OrderService
	data   CreateOrderData
}

func (c CreateOrderCommand) Execute(ctx context.Context) (Order, error) {
	return c.orders.Create(ctx, c.data)
}

func (c CreateOrderCommand) Name() string { return "CreateOrder: " + c.data.CustomerID }

// Generic handler adds logging/timing around any command.
func HandleCommand[T any](ctx context.Context, command CommandWithResult[T]) (T, error) {
	log.Printf("Executing: %s", command.Name())
	start := time.Now()

	result, err := command.Execute(ctx)
	if err != nil {
		log.Printf("Failed: %s: %v", command.Name(), err)
		return result, err
	}
	log.Printf("Completed: %s (%s)", command.Name(), time.Since(start))
	return result, nil
}

// Usage
order, err := HandleCommand[Order](ctx, CreateOrderCommand{orders: orderService, data: orderData})
```

## CQRS Commands

```go
// Command interface with a type discriminator
type CqrsCommand interface {
	CommandType() string
}

type PlaceOrderCommand struct {
	CustomerID      string
	Items           []OrderItem
	ShippingAddress Address
}

func (PlaceOrderCommand) CommandType() string { return "PlaceOrder" }

type CancelOrderCommand struct {
	OrderID string
	Reason  string
}

func (CancelOrderCommand) CommandType() string { return "CancelOrder" }

// Handler interface
type CqrsHandler interface {
	Handle(ctx context.Context, command CqrsCommand) error
}

// Concrete handlers
type PlaceOrderHandler struct {
	orders    OrderRepository
	inventory InventoryService
	payments  PaymentService
}

func (h *PlaceOrderHandler) Handle(ctx context.Context, command CqrsCommand) error {
	cmd := command.(PlaceOrderCommand)

	if err := h.inventory.ValidateAvailability(ctx, cmd.Items); err != nil {
		return err
	}
	order := NewOrder(cmd.CustomerID, cmd.Items, cmd.ShippingAddress)
	if err := h.payments.ProcessPayment(ctx, order); err != nil {
		return err
	}
	return h.orders.Save(ctx, order)
}

type CancelOrderHandler struct {
	orders   OrderRepository
	payments PaymentService
}

func (h *CancelOrderHandler) Handle(ctx context.Context, command CqrsCommand) error {
	cmd := command.(CancelOrderCommand)

	order, err := h.orders.FindByID(ctx, cmd.OrderID)
	if err != nil {
		return err
	}
	if order == nil {
		return &OrderNotFoundError{OrderID: cmd.OrderID}
	}
	order.Cancel(cmd.Reason)
	if err := h.payments.Refund(ctx, order.PaymentID); err != nil {
		return err
	}
	return h.orders.Save(ctx, order)
}

// Command bus
type CommandBus struct {
	handlers map[string]CqrsHandler
}

func NewCommandBus() *CommandBus {
	return &CommandBus{handlers: make(map[string]CqrsHandler)}
}

func (b *CommandBus) Register(commandType string, handler CqrsHandler) {
	b.handlers[commandType] = handler
}

func (b *CommandBus) Dispatch(ctx context.Context, command CqrsCommand) error {
	handler, ok := b.handlers[command.CommandType()]
	if !ok {
		return fmt.Errorf("no handler for command: %s", command.CommandType())
	}
	return handler.Handle(ctx, command)
}

// Setup
commandBus := NewCommandBus()
commandBus.Register("PlaceOrder", &PlaceOrderHandler{orders: orderRepo, inventory: inventoryService, payments: paymentService})
commandBus.Register("CancelOrder", &CancelOrderHandler{orders: orderRepo, payments: paymentService})

// Usage
commandBus.Dispatch(ctx, PlaceOrderCommand{CustomerID: customerID, Items: items, ShippingAddress: address})
commandBus.Dispatch(ctx, CancelOrderCommand{OrderID: orderID, Reason: "Customer requested"})
```

## Text Editor Example (Undo/Redo)

```go
// Synchronous text commands (no context needed for in-memory edits).
type TextCommand interface {
	Execute()
	Undo()
	Name() string
}

type InsertTextCommand struct {
	editor   *TextEditor
	text     string
	position int
}

func (c *InsertTextCommand) Execute() {
	c.editor.InsertAt(c.position, c.text)
}

func (c *InsertTextCommand) Undo() {
	c.editor.DeleteRange(c.position, c.position+len(c.text))
}

func (c *InsertTextCommand) Name() string {
	return fmt.Sprintf("Insert %q", truncate(c.text, 20))
}

type DeleteTextCommand struct {
	editor      *TextEditor
	start, end  int
	deletedText string
}

func (c *DeleteTextCommand) Execute() {
	c.deletedText = c.editor.GetRange(c.start, c.end)
	c.editor.DeleteRange(c.start, c.end)
}

func (c *DeleteTextCommand) Undo() {
	c.editor.InsertAt(c.start, c.deletedText)
}

func (c *DeleteTextCommand) Name() string {
	return fmt.Sprintf("Delete %q", truncate(c.deletedText, 20))
}

type ReplaceTextCommand struct {
	editor       *TextEditor
	start, end   int
	newText      string
	originalText string
}

func (c *ReplaceTextCommand) Execute() {
	c.originalText = c.editor.GetRange(c.start, c.end)
	c.editor.DeleteRange(c.start, c.end)
	c.editor.InsertAt(c.start, c.newText)
}

func (c *ReplaceTextCommand) Undo() {
	c.editor.DeleteRange(c.start, c.start+len(c.newText))
	c.editor.InsertAt(c.start, c.originalText)
}

func (c *ReplaceTextCommand) Name() string {
	return fmt.Sprintf("Replace %q with %q", truncate(c.originalText, 10), truncate(c.newText, 10))
}
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Decoupling | Sender and receiver are decoupled |
| Undo/Redo | Natural support for reversible operations |
| Queuing | Commands can be queued for later execution |
| Logging | Easy to log all commands |
| Transactions | Combine commands into macro operations |

## When to Use

- Need undo/redo functionality
- Queue operations for later
- Log operations for audit
- Parameterize objects with operations
- Implement transactional behavior
