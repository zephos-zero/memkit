---
name: trade-offs
description: "A framework for analyzing and communicating architectural trade-offs: CAP, trade-off dimensions, and how to present them to stakeholders. Use when comparing options with no clear winner, or justifying a choice. Feeds directly into an ADR (architecture-decision-records.md)."
phase: [design]
category: architecture/decision-making
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Architectural Trade-offs

## Overview

Every architectural decision involves trade-offs. Understanding and
communicating these trade-offs is essential for making informed decisions
and setting appropriate expectations with stakeholders.

## The CAP Theorem

```
┌─────────────────────────────────────────────────────────────┐
│                    CAP THEOREM                               │
│                                                             │
│                    Consistency                              │
│                        ▲                                    │
│                       / \                                   │
│                      /   \                                  │
│                     /     \                                 │
│                    /  CA   \                                │
│                   /         \                               │
│                  /           \                              │
│ Availability ◄──────────────────► Partition Tolerance       │
│                  \           /                              │
│                   \   AP   /                                │
│                    \       /                                │
│                     \ CP  /                                 │
│                      \   /                                  │
│                       \ /                                   │
│                                                             │
│  In distributed systems, pick two:                          │
│  CA: Single-node systems (PostgreSQL, traditional RDBMS)    │
│  CP: Consistent but may be unavailable (HBase, MongoDB)     │
│  AP: Available but eventually consistent (Cassandra, DynamoDB)│
└─────────────────────────────────────────────────────────────┘
```

## Common Trade-off Dimensions

### Performance vs Maintainability

```go
// Trade-off: inline everything for performance vs modular code

// High performance (harder to maintain)
func processOrderOptimized(order RawOrder) ProcessedOrder {
	// Everything inlined for minimal function calls
	var total, tax, discount int64
	for _, item := range order.Items {
		itemTotal := item.Price * int64(item.Quantity)
		total += itemTotal

		// Inline tax calculation
		if item.Taxable {
			tax += itemTotal * 8 / 100
		}
		// Inline discount calculation
		if order.CouponCode != "" && item.Discountable {
			discount += itemTotal * 10 / 100
		}
	}
	return ProcessedOrder{Total: total, Tax: tax, Discount: discount, GrandTotal: total + tax - discount}
}

// Maintainable (slightly slower due to function calls)
func processOrderMaintainable(order RawOrder) ProcessedOrder {
	itemTotals := calculateItemTotals(order.Items)
	tax := calculateTax(order.Items, itemTotals)
	discount := calculateDiscount(order, itemTotals)
	total := sumTotals(itemTotals)
	return ProcessedOrder{Total: total, Tax: tax, Discount: discount, GrandTotal: total + tax - discount}
}

// Decision factors:
// - How often is this code modified? (maintainability wins)
// - Is this in a hot path? (performance may win)
// - What's the actual performance difference? (measure!)
```

### Consistency vs Availability

```go
// Trade-off: strong consistency vs high availability

// Strong consistency (lower availability)
type StrongConsistencyOrderService struct {
	coordinator TransactionCoordinator
	inventory   InventoryService
	payment     PaymentService
	orders      OrderRepository
}

func (s *StrongConsistencyOrderService) PlaceOrder(ctx context.Context, order Order) (OrderResult, error) {
	// Synchronous, distributed transaction
	txn, err := s.coordinator.Begin(ctx)
	if err != nil {
		return OrderResult{}, err
	}
	// All must succeed or all fail
	if err := s.inventory.Reserve(ctx, order.Items, txn); err != nil {
		txn.Rollback()
		return OrderResult{}, err
	}
	if err := s.payment.Charge(ctx, order.Total, txn); err != nil {
		txn.Rollback()
		return OrderResult{}, err
	}
	if err := s.orders.Save(ctx, order, txn); err != nil {
		txn.Rollback()
		return OrderResult{}, err
	}
	if err := txn.Commit(); err != nil {
		return OrderResult{}, err // order fails if any service is down
	}
	return OrderResult{Success: true, OrderID: order.ID}, nil
}

// High availability (eventual consistency)
type HighAvailabilityOrderService struct {
	orders OrderRepository
	bus    EventBus
}

func (s *HighAvailabilityOrderService) PlaceOrder(ctx context.Context, order Order) (OrderResult, error) {
	// Save the order locally first (always available)
	order.Status = "pending"
	if err := s.orders.Save(ctx, order, nil); err != nil {
		return OrderResult{}, err
	}
	// Publish an event for async processing
	if err := s.bus.Publish(ctx, OrderPlacedEvent{Order: order}); err != nil {
		return OrderResult{}, err
	}
	// Order accepted; it will be processed eventually
	return OrderResult{Success: true, OrderID: order.ID, Status: "pending"}, nil
}

// A separate handler processes the order asynchronously
func (s *HighAvailabilityOrderService) HandleOrderPlaced(ctx context.Context, event OrderPlacedEvent) error {
	if err := s.inventory.Reserve(ctx, event.Order.Items, nil); err != nil {
		s.orders.UpdateStatus(ctx, event.Order.ID, "failed")
		return s.compensate(ctx, event)
	}
	if err := s.payment.Charge(ctx, event.Order.Total, nil); err != nil {
		s.orders.UpdateStatus(ctx, event.Order.ID, "failed")
		return s.compensate(ctx, event)
	}
	return s.orders.UpdateStatus(ctx, event.Order.ID, "confirmed")
}
```

### Simplicity vs Flexibility

```go
// Trade-off: simple, opinionated vs flexible, complex

// Simple, opinionated (less flexible)
type SimpleConfig struct {
	DatabaseURL string
	Port        int
	LogLevel    string // "debug" | "info" | "warn" | "error"
}

type SimpleApp struct {
	db     Database
	server Server
	logger Logger
}

func NewSimpleApp(config SimpleConfig) *SimpleApp {
	// Fixed architecture decisions
	return &SimpleApp{
		db:     NewPostgresDatabase(config.DatabaseURL),
		server: NewHTTPServer(config.Port),
		logger: NewConsoleLogger(config.LogLevel),
	}
}

// Flexible, complex (more options, more complexity)
type FlexibleConfig struct {
	Database struct {
		Type        string // "postgres" | "mysql" | "mongodb" | "dynamodb"
		Connection  map[string]any
		PoolSize    int
		SSL         *SSLConfig
		Replication *ReplicationConfig
	}
	Server struct {
		Type       string // "net/http" | "gin" | "echo" | "fiber"
		Port       int
		Middleware []MiddlewareConfig
		CORS       *CORSConfig
		RateLimit  *RateLimitConfig
	}
	Logging struct {
		Type        string // "console" | "file" | "cloudwatch" | "datadog"
		Level       string
		Format      string // "json" | "text"
		Destination string
	}
}

type FlexibleApp struct {
	db     Database
	server Server
	logger Logger
}

func NewFlexibleApp(config FlexibleConfig) *FlexibleApp {
	return &FlexibleApp{
		db:     NewDatabase(config.Database),
		server: NewServer(config.Server),
		logger: NewLogger(config.Logging),
	}
}

// Decision factors:
// - How many use cases need to be supported?
// - Who will configure this? (developers vs operators)
// - What's the cost of wrong defaults?
```

## Trade-off Analysis Framework

```go
type TradeoffAnalysis struct {
	Decision       string
	Options        []Option
	Criteria       []Criterion
	Scores         map[string]map[string]int // option -> criterion -> score
	Recommendation Recommendation
}

type Option struct {
	Name        string
	Description string
}

type Criterion struct {
	Name        string
	Weight      int // 1-10 importance
	Description string
}

type Recommendation struct {
	ChosenOption string
	Rationale    string
	Risks        []string
	Mitigations  []string
}

// WeightedScore sums weight × score across all criteria for an option.
func (a TradeoffAnalysis) WeightedScore(option string) int {
	total := 0
	for _, c := range a.Criteria {
		total += c.Weight * a.Scores[option][c.Name]
	}
	return total
}

// Example: database selection
analysis := TradeoffAnalysis{
	Decision: "Select primary database for e-commerce platform",
	Options: []Option{
		{Name: "PostgreSQL", Description: "Open-source relational database"},
		{Name: "MongoDB", Description: "Document-oriented NoSQL database"},
		{Name: "DynamoDB", Description: "AWS managed NoSQL database"},
	},
	Criteria: []Criterion{
		{Name: "Consistency", Weight: 9, Description: "ACID compliance for transactions"},
		{Name: "Scalability", Weight: 7, Description: "Ability to handle growth"},
		{Name: "QueryFlexibility", Weight: 8, Description: "Complex query support"},
		{Name: "OperationalCost", Weight: 6, Description: "Total cost of ownership"},
		{Name: "TeamExpertise", Weight: 7, Description: "Existing team knowledge"},
		{Name: "Ecosystem", Weight: 5, Description: "Tools, libraries, community"},
	},
	Scores: map[string]map[string]int{
		"PostgreSQL": {"Consistency": 10, "Scalability": 6, "QueryFlexibility": 9, "OperationalCost": 7, "TeamExpertise": 9, "Ecosystem": 9},
		"MongoDB":    {"Consistency": 6, "Scalability": 8, "QueryFlexibility": 7, "OperationalCost": 6, "TeamExpertise": 4, "Ecosystem": 8},
		"DynamoDB":   {"Consistency": 7, "Scalability": 10, "QueryFlexibility": 4, "OperationalCost": 8, "TeamExpertise": 3, "Ecosystem": 6},
	},
	Recommendation: Recommendation{
		ChosenOption: "PostgreSQL",
		Rationale: "PostgreSQL scores highest on weighted criteria. Key factors: strong " +
			"consistency for financial transactions, team expertise, and query flexibility.",
		Risks:       []string{"Write scaling limited to a single node initially", "Need read replicas for high traffic"},
		Mitigations: []string{"Plan for read replicas at 10K concurrent users", "Evaluate Citus or partitioning if write scaling is needed"},
	},
}
```

## Visualizing Trade-offs

### Radar Chart Comparison

```
                    Consistency
                         10
                          │
                          │
       Ecosystem  8 ──────┼────── 8  Scalability
                    \     │     /
                     \    │    /
                      \   │   /
                       \  │  /
            Team  6 ────\ │ /──── 6  Cost
           Expertise     \│/
                          │
                          │
                    Query Flex

        ── PostgreSQL    -- MongoDB    ·· DynamoDB
```

### Decision Matrix Table

| Criterion | Weight | PostgreSQL | MongoDB | DynamoDB |
|-----------|--------|------------|---------|----------|
| Consistency | 9 | 10 (90) | 6 (54) | 7 (63) |
| Scalability | 7 | 6 (42) | 8 (56) | 10 (70) |
| Query Flexibility | 8 | 9 (72) | 7 (56) | 4 (32) |
| Operational Cost | 6 | 7 (42) | 6 (36) | 8 (48) |
| Team Expertise | 7 | 9 (63) | 4 (28) | 3 (21) |
| Ecosystem | 5 | 9 (45) | 8 (40) | 6 (30) |
| **Weighted Total** | | **354** | **270** | **264** |

## Common Trade-off Patterns

### Build vs Buy

```go
type BuildVsBuyAnalysis struct {
	Option string // "build" | "buy"

	BuildFactors struct {
		Customization        string // "high" | "medium" | "low"
		CompetitiveAdvantage bool
		TeamCapability       bool
		TimeToMarket         int // months
		MaintenanceCost      int // per year
	}

	BuyFactors struct {
		FitToRequirements string // "perfect" | "good" | "poor"
		VendorStability   string // "high" | "medium" | "low"
		LicenseCost       int    // per year
		IntegrationEffort int    // person-months
		LockInRisk        string // "high" | "medium" | "low"
	}
}

// Decision heuristics:
// BUILD when:
// - Core differentiator for your business
// - No suitable solution exists
// - Team has expertise and capacity
// - Long-term cost of ownership is lower

// BUY when:
// - Commodity functionality (auth, payments, email)
// - Time to market is critical
// - Vendor solution is mature and well-supported
// - Internal expertise is lacking
```

### Synchronous vs Asynchronous

```go
// Decision framework for sync vs async
type SyncAsyncDecision struct {
	Operation string

	SyncIndicators struct {
		UserWaitsForResult        bool
		OperationIsFast           bool // < 500ms
		StrongConsistencyRequired bool
		SimpleErrorHandling       bool
	}

	AsyncIndicators struct {
		LongRunningOperation     bool // > 1s
		CanBeProcessedLater      bool
		NeedsRetryLogic          bool
		CrossServiceOrchestration bool
		UserCanBePolledNotified  bool
	}
}

// Examples:
// SYNC:  login validation, add to cart, get product details
// ASYNC: order processing, report generation, bulk imports
```

### Monolith vs Microservices

```go
type ArchitectureStyleDecision struct {
	TeamSize            int
	DeploymentFrequency string // "daily" | "weekly" | "monthly"
	ScalingRequirements string // "uniform" | "varied"
	DomainComplexity    string // "simple" | "moderate" | "complex"
	OperationalMaturity string // "low" | "medium" | "high"
}

// Monolith indicators:
// - Small team (< 10 developers)
// - Simple domain
// - Uniform scaling needs
// - Low operational maturity
// - Early-stage product

// Microservices indicators:
// - Large team (> 20 developers)
// - Complex domain with clear boundaries
// - Different scaling needs per component
// - High operational maturity
// - Mature product with a proven domain model
```

## Communicating Trade-offs

### To Technical Stakeholders

```markdown
## Trade-off Summary: Event Sourcing

### We're Trading:
- **Complexity** for **Auditability**
- **Immediate Consistency** for **Scalability**
- **Simple Queries** for **Temporal Queries**

### Quantified Impact:
| Metric | Before | After |
|--------|--------|-------|
| Write Latency | 5ms | 8ms (+60%) |
| Storage | 100GB | 300GB (+200%) |
| Query Complexity | Simple SQL | Projections required |
| Audit Coverage | 40% | 100% |
| Rebuild Time | N/A | 2 hours for full rebuild |

### Risk Mitigation:
- Snapshot strategy reduces rebuild time to 10 minutes
- Read projections optimize common queries
- Team training planned for Q2
```

### To Business Stakeholders

```markdown
## Trade-off Summary: Database Selection

### Business Impact

**Option A: PostgreSQL**
- ✅ Proven reliability for financial transactions
- ✅ No licensing costs
- ⚠️ May need infrastructure investment at scale
- 📊 Supports current + 3-year growth projection

**Option B: Cloud-Managed Database**
- ✅ Automatic scaling, less operational burden
- ❌ Higher monthly cost ($5K → $15K/month)
- ⚠️ Vendor lock-in limits future options

### Recommendation
PostgreSQL for Phase 1, with planned evaluation of managed options
at 100K daily users (projected: Month 18).
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Informed Decisions | Understand full implications before committing |
| Stakeholder Alignment | Everyone understands what's being traded |
| Future Reference | Document why trade-offs were accepted |
| Risk Management | Identify and plan for negative consequences |

## When to Analyze Trade-offs

- Architectural decisions affecting multiple components
- Technology selections with long-term implications
- Performance optimizations with complexity cost
- Security measures affecting usability
- Scalability changes affecting consistency
