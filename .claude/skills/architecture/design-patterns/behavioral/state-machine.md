---
name: state-machine-pattern
description: "Modeling an object whose behavior changes with its state: explicit states, transitions, guards, workflow engines. Use when status-driven if/switch logic is spreading and illegal transitions are a real risk. Overkill for a two-state flag."
phase: [design]
category: architecture/design-patterns/behavioral
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# State Machine Pattern

## Overview

The State Machine pattern allows an object to alter its behavior when its
internal state changes. The object will appear to change its type.

## Basic Implementation

```go
// State interface — each transition returns an error instead of panicking.
type OrderState interface {
	Name() string
	Confirm(order *Order) error
	Ship(order *Order, trackingNumber string) error
	Deliver(order *Order) error
	Cancel(order *Order, reason string) error
}

// Concrete states
type PendingState struct{}

func (PendingState) Name() string { return "pending" }

func (PendingState) Confirm(order *Order) error {
	order.setState(ConfirmedState{})
	order.addEvent(OrderEvent{Type: "confirmed", Timestamp: time.Now()})
	return nil
}

func (PendingState) Ship(order *Order, _ string) error {
	return &InvalidStateTransitionError{Msg: "cannot ship pending order"}
}

func (PendingState) Deliver(order *Order) error {
	return &InvalidStateTransitionError{Msg: "cannot deliver pending order"}
}

func (PendingState) Cancel(order *Order, reason string) error {
	order.setState(CancelledState{Reason: reason})
	order.addEvent(OrderEvent{Type: "cancelled", Reason: reason, Timestamp: time.Now()})
	return nil
}

type ConfirmedState struct{}

func (ConfirmedState) Name() string { return "confirmed" }

func (ConfirmedState) Confirm(order *Order) error {
	return &InvalidStateTransitionError{Msg: "order already confirmed"}
}

func (ConfirmedState) Ship(order *Order, trackingNumber string) error {
	order.setTrackingNumber(trackingNumber)
	order.setState(ShippedState{})
	order.addEvent(OrderEvent{Type: "shipped", TrackingNumber: trackingNumber, Timestamp: time.Now()})
	return nil
}

func (ConfirmedState) Deliver(order *Order) error {
	return &InvalidStateTransitionError{Msg: "cannot deliver before shipping"}
}

func (ConfirmedState) Cancel(order *Order, reason string) error {
	order.setState(CancelledState{Reason: reason})
	order.addEvent(OrderEvent{Type: "cancelled", Reason: reason, Timestamp: time.Now()})
	return nil
}

type ShippedState struct{}

func (ShippedState) Name() string                            { return "shipped" }
func (ShippedState) Confirm(*Order) error                    { return &InvalidStateTransitionError{Msg: "order already shipped"} }
func (ShippedState) Ship(*Order, string) error               { return &InvalidStateTransitionError{Msg: "order already shipped"} }

func (ShippedState) Deliver(order *Order) error {
	order.setState(DeliveredState{})
	order.addEvent(OrderEvent{Type: "delivered", Timestamp: time.Now()})
	return nil
}

func (ShippedState) Cancel(*Order, string) error {
	return &InvalidStateTransitionError{Msg: "cannot cancel shipped order"}
}

type DeliveredState struct{}

func (DeliveredState) Name() string              { return "delivered" }
func (DeliveredState) Confirm(*Order) error      { return &InvalidStateTransitionError{Msg: "order already delivered"} }
func (DeliveredState) Ship(*Order, string) error { return &InvalidStateTransitionError{Msg: "order already delivered"} }
func (DeliveredState) Deliver(*Order) error      { return &InvalidStateTransitionError{Msg: "order already delivered"} }
func (DeliveredState) Cancel(*Order, string) error {
	return &InvalidStateTransitionError{Msg: "cannot cancel delivered order"}
}

type CancelledState struct {
	Reason string
}

func (CancelledState) Name() string                { return "cancelled" }
func (CancelledState) Confirm(*Order) error        { return &InvalidStateTransitionError{Msg: "cannot modify cancelled order"} }
func (CancelledState) Ship(*Order, string) error   { return &InvalidStateTransitionError{Msg: "cannot modify cancelled order"} }
func (CancelledState) Deliver(*Order) error        { return &InvalidStateTransitionError{Msg: "cannot modify cancelled order"} }
func (CancelledState) Cancel(*Order, string) error { return &InvalidStateTransitionError{Msg: "order already cancelled"} }

// Context
type Order struct {
	ID             string
	CustomerID     string
	Items          []OrderItem
	state          OrderState
	events         []OrderEvent
	trackingNumber string
}

func NewOrder(id, customerID string, items []OrderItem) *Order {
	return &Order{ID: id, CustomerID: customerID, Items: items, state: PendingState{}}
}

func (o *Order) setState(state OrderState)         { o.state = state }
func (o *Order) State() string                     { return o.state.Name() }
func (o *Order) setTrackingNumber(number string)   { o.trackingNumber = number }
func (o *Order) addEvent(event OrderEvent)         { o.events = append(o.events, event) }

// Delegate to the current state
func (o *Order) Confirm() error                     { return o.state.Confirm(o) }
func (o *Order) Ship(trackingNumber string) error   { return o.state.Ship(o, trackingNumber) }
func (o *Order) Deliver() error                     { return o.state.Deliver(o) }
func (o *Order) Cancel(reason string) error         { return o.state.Cancel(o, reason) }

// Usage
order := NewOrder("ORD-001", "CUST-001", items)
fmt.Println(order.State()) // pending

order.Confirm()
fmt.Println(order.State()) // confirmed

order.Ship("TRK-12345")
fmt.Println(order.State()) // shipped

order.Deliver()
fmt.Println(order.State()) // delivered

// This returns an error
// err := order.Cancel("Changed mind") // InvalidStateTransitionError
```

## Declarative State Machine

```go
// A transition table drives the machine declaratively.
type Transition[C any] struct {
	Target string
	Guard  func(ctx *C) bool
	Action func(ctx *C)
}

type StateNode[C any] struct {
	On      map[string]Transition[C]
	OnEntry func(ctx *C)
	OnExit  func(ctx *C)
}

type StateMachineConfig[C any] struct {
	Initial string
	States  map[string]StateNode[C]
}

type StateMachine[C any] struct {
	config  StateMachineConfig[C]
	current string
	context *C
}

func NewStateMachine[C any](config StateMachineConfig[C], initialContext C) *StateMachine[C] {
	m := &StateMachine[C]{config: config, current: config.Initial, context: &initialContext}
	m.executeEntry(m.current)
	return m
}

func (m *StateMachine[C]) State() string { return m.current }
func (m *StateMachine[C]) Context() *C   { return m.context }

// Send attempts an event; it returns false if the event is invalid in the current state.
func (m *StateMachine[C]) Send(event string) bool {
	node := m.config.States[m.current]
	transition, ok := node.On[event]
	if !ok {
		return false // event not valid in current state
	}
	if transition.Guard != nil && !transition.Guard(m.context) {
		return false
	}

	m.executeExit(m.current)
	if transition.Action != nil {
		transition.Action(m.context)
	}
	m.current = transition.Target
	m.executeEntry(m.current)
	return true
}

func (m *StateMachine[C]) executeEntry(state string) {
	if fn := m.config.States[state].OnEntry; fn != nil {
		fn(m.context)
	}
}

func (m *StateMachine[C]) executeExit(state string) {
	if fn := m.config.States[state].OnExit; fn != nil {
		fn(m.context)
	}
}

// Define an order state machine
type OrderContext struct {
	OrderID        string
	TrackingNumber string
	CancelReason   string
	now            func() time.Time
}

orderMachine := StateMachineConfig[OrderContext]{
	Initial: "pending",
	States: map[string]StateNode[OrderContext]{
		"pending": {
			On: map[string]Transition[OrderContext]{
				"CONFIRM": {Target: "confirmed"},
				"CANCEL": {Target: "cancelled", Action: func(ctx *OrderContext) {
					ctx.CancelReason = "Cancelled while pending"
				}},
			},
			OnEntry: func(ctx *OrderContext) { fmt.Printf("Order %s is pending\n", ctx.OrderID) },
		},
		"confirmed": {
			On: map[string]Transition[OrderContext]{
				"SHIP": {Target: "shipped", Action: func(ctx *OrderContext) {
					ctx.TrackingNumber = fmt.Sprintf("TRK-%d", ctx.now().UnixNano())
				}},
				"CANCEL": {Target: "cancelled"},
			},
			OnEntry: func(ctx *OrderContext) { fmt.Printf("Order %s confirmed\n", ctx.OrderID) },
		},
		"shipped": {
			On: map[string]Transition[OrderContext]{
				"DELIVER": {Target: "delivered"},
			},
			OnEntry: func(ctx *OrderContext) { fmt.Printf("Order %s shipped: %s\n", ctx.OrderID, ctx.TrackingNumber) },
		},
		"delivered": {OnEntry: func(ctx *OrderContext) { fmt.Printf("Order %s delivered!\n", ctx.OrderID) }},
		"cancelled": {OnEntry: func(ctx *OrderContext) { fmt.Printf("Order %s cancelled\n", ctx.OrderID) }},
	},
}

// Usage
machine := NewStateMachine(orderMachine, OrderContext{OrderID: "ORD-001", now: time.Now})

machine.Send("CONFIRM") // pending → confirmed
machine.Send("SHIP")    // confirmed → shipped
machine.Send("DELIVER") // shipped → delivered
machine.Send("CANCEL")  // returns false — not valid in delivered state
```

## Hierarchical States

```go
// Nested states let a parent state contain its own sub-machine.
type Action[C any, E any] func(ctx *C, event E)

type HierarchicalTransition[C any, E any] struct {
	Target  string // "#order.cancelled" references an absolute path
	Guard   func(ctx *C, event E) bool
	Actions []Action[C, E]
}

type HierarchicalNode[C any, E any] struct {
	Initial string
	States  map[string]HierarchicalNode[C, E]
	On      map[string]HierarchicalTransition[C, E]
	Entry   []Action[C, E]
	Exit    []Action[C, E]
	Final   bool
}

type MachineDefinition[C any, E any] struct {
	ID      string
	Initial string
	Context C
	States  map[string]HierarchicalNode[C, E]
}

// Order machine with nested states
orderMachineDef := MachineDefinition[OrderContext, OrderEvent]{
	ID:      "order",
	Initial: "pending",
	States: map[string]HierarchicalNode[OrderContext, OrderEvent]{
		"pending": {
			On: map[string]HierarchicalTransition[OrderContext, OrderEvent]{
				"CONFIRM": {
					Target:  "processing",
					Guard:   func(ctx *OrderContext, _ OrderEvent) bool { return len(ctx.Items) > 0 },
					Actions: []Action[OrderContext, OrderEvent]{func(ctx *OrderContext, _ OrderEvent) { ctx.ConfirmedAt = time.Now() }},
				},
				"CANCEL": {Target: "cancelled"},
			},
		},
		"processing": {
			Initial: "payment",
			States: map[string]HierarchicalNode[OrderContext, OrderEvent]{
				"payment": {
					On: map[string]HierarchicalTransition[OrderContext, OrderEvent]{
						"PAYMENT_SUCCESS": {Target: "fulfillment"},
						"PAYMENT_FAILED":  {Target: "#order.cancelled"},
					},
				},
				"fulfillment": {
					On: map[string]HierarchicalTransition[OrderContext, OrderEvent]{
						"SHIPPED": {Target: "#order.shipped"},
					},
				},
			},
		},
		"shipped": {
			On: map[string]HierarchicalTransition[OrderContext, OrderEvent]{
				"DELIVERED": {Target: "delivered"},
				"RETURNED":  {Target: "returned"},
			},
		},
		"delivered": {Final: true},
		"cancelled": {Final: true},
		"returned":  {Final: true},
	},
}
```

## Workflow Engine

```go
// Simple workflow engine using a step table.
type WorkflowResult struct {
	Success  bool
	Data     map[string]any
	NextStep string
}

type WorkflowStep struct {
	ID      string
	Name    string
	Handler func(ctx context.Context, wc *WorkflowContext) (WorkflowResult, error)
	Next    string
	OnError string
}

type WorkflowDefinition struct {
	ID          string
	Name        string
	InitialStep string
	Steps       map[string]WorkflowStep
}

type WorkflowContext struct {
	WorkflowID  string
	Data        map[string]any
	CurrentStep string
	History     []WorkflowHistoryEntry
}

type WorkflowEngine struct {
	def    WorkflowDefinition
	newID  func() string
}

func (e *WorkflowEngine) Start(ctx context.Context, initialData map[string]any) (*WorkflowContext, error) {
	wc := &WorkflowContext{
		WorkflowID:  e.newID(),
		Data:        initialData,
		CurrentStep: e.def.InitialStep,
	}
	return e.execute(ctx, wc)
}

func (e *WorkflowEngine) execute(ctx context.Context, wc *WorkflowContext) (*WorkflowContext, error) {
	for wc.CurrentStep != "" {
		step, ok := e.def.Steps[wc.CurrentStep]
		if !ok {
			return wc, fmt.Errorf("unknown step: %s", wc.CurrentStep)
		}

		entry := WorkflowHistoryEntry{Step: step.ID, StartedAt: time.Now(), Status: "running"}

		result, err := step.Handler(ctx, wc)
		if err != nil {
			entry.Status = "failed"
			entry.Error = err.Error()
			wc.History = append(wc.History, entry)
			if step.OnError != "" {
				wc.CurrentStep = step.OnError
				continue
			}
			return wc, err
		}

		for k, v := range result.Data {
			wc.Data[k] = v
		}
		entry.Status = "completed"
		entry.CompletedAt = time.Now()
		wc.History = append(wc.History, entry)

		// Determine the next step
		switch {
		case result.NextStep != "":
			wc.CurrentStep = result.NextStep
		default:
			wc.CurrentStep = step.Next
		}
	}
	return wc, nil
}

// Define an order-fulfillment workflow
orderWorkflow := WorkflowDefinition{
	ID:          "order-fulfillment",
	Name:        "Order Fulfillment Workflow",
	InitialStep: "validate",
	Steps: map[string]WorkflowStep{
		"validate": {
			ID:   "validate",
			Name: "Validate Order",
			Handler: func(ctx context.Context, wc *WorkflowContext) (WorkflowResult, error) {
				if items, _ := wc.Data["items"].([]OrderItem); len(items) == 0 {
					return WorkflowResult{}, errors.New("order has no items")
				}
				return WorkflowResult{Success: true}, nil
			},
			Next:    "reserve-inventory",
			OnError: "handle-error",
		},
		"reserve-inventory": {
			ID:   "reserve-inventory",
			Name: "Reserve Inventory",
			Handler: func(ctx context.Context, wc *WorkflowContext) (WorkflowResult, error) {
				reservationID, err := inventoryService.Reserve(ctx, wc.Data["items"])
				if err != nil {
					return WorkflowResult{}, err
				}
				return WorkflowResult{Success: true, Data: map[string]any{"reservationId": reservationID}}, nil
			},
			Next:    "process-payment",
			OnError: "handle-error",
		},
		"process-payment": {
			ID:   "process-payment",
			Name: "Process Payment",
			Handler: func(ctx context.Context, wc *WorkflowContext) (WorkflowResult, error) {
				result, err := paymentService.Process(ctx, wc.Data["paymentInfo"])
				if err != nil {
					return WorkflowResult{}, err
				}
				return WorkflowResult{Success: result.Success, Data: map[string]any{"paymentId": result.ID}}, nil
			},
			Next:    "create-shipment",
			OnError: "rollback-inventory",
		},
		"create-shipment": {
			ID:   "create-shipment",
			Name: "Create Shipment",
			Handler: func(ctx context.Context, wc *WorkflowContext) (WorkflowResult, error) {
				shipment, err := shippingService.CreateShipment(ctx, wc.Data)
				if err != nil {
					return WorkflowResult{}, err
				}
				return WorkflowResult{Success: true, Data: map[string]any{"trackingNumber": shipment.TrackingNumber}}, nil
			},
			Next: "send-confirmation",
		},
		"send-confirmation": {
			ID:   "send-confirmation",
			Name: "Send Confirmation",
			Handler: func(ctx context.Context, wc *WorkflowContext) (WorkflowResult, error) {
				if err := emailService.SendOrderConfirmation(ctx, wc.Data); err != nil {
					return WorkflowResult{}, err
				}
				return WorkflowResult{Success: true}, nil
			},
			Next: "", // end of workflow
		},
		"rollback-inventory": {
			ID:   "rollback-inventory",
			Name: "Rollback Inventory",
			Handler: func(ctx context.Context, wc *WorkflowContext) (WorkflowResult, error) {
				if err := inventoryService.Release(ctx, wc.Data["reservationId"]); err != nil {
					return WorkflowResult{}, err
				}
				return WorkflowResult{Success: true}, nil
			},
			Next: "handle-error",
		},
		"handle-error": {
			ID:   "handle-error",
			Name: "Handle Error",
			Handler: func(ctx context.Context, wc *WorkflowContext) (WorkflowResult, error) {
				notificationService.NotifyAdmin(ctx, wc)
				return WorkflowResult{Success: true}, nil
			},
			Next: "",
		},
	},
}

// Usage
engine := &WorkflowEngine{def: orderWorkflow, newID: uuid.NewString}
result, err := engine.Start(ctx, map[string]any{
	"orderId":     "ORD-001",
	"items":       []OrderItem{{ProductID: "PROD-1", Quantity: 2}},
	"paymentInfo": PaymentInfo{Method: "credit_card", Token: "tok_xxx"},
})
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Explicit States | All possible states are clearly defined |
| Controlled Transitions | Invalid state changes are prevented |
| Self-Documenting | The state diagram documents behavior |
| Testable | Easy to test each state and transition |
| Maintainable | State logic is organized and isolated |

## When to Use

- Objects with distinct behavioral states
- Complex workflows with defined steps
- Game development (AI, game states)
- UI component states
- Order/transaction processing
- Protocol implementations
