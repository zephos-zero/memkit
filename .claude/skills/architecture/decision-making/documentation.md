---
name: documentation
description: "Documenting architecture for humans: C4 model, documentation levels, API docs, runbooks, README templates. Use when onboarding pain or tribal knowledge signals the design was never written down. For Go-specific godoc and README rules, see code-quality documentation/."
phase: [design, maintain]
category: architecture/decision-making
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Architecture Documentation

## Overview

Good architecture documentation helps teams understand, maintain, and evolve
systems. It should be accurate, accessible, and maintainable—avoiding both
over-documentation and under-documentation.

## Documentation Levels

```
┌─────────────────────────────────────────────────────────────┐
│                 DOCUMENTATION PYRAMID                        │
│                                                             │
│                      ┌─────────┐                            │
│                      │  Code   │  ← Self-documenting code   │
│                      └────┬────┘                            │
│                     ┌─────┴─────┐                           │
│                     │ API Docs  │  ← OpenAPI, JSDoc         │
│                     └─────┬─────┘                           │
│                   ┌───────┴───────┐                         │
│                   │ Architecture  │  ← C4, ADRs, diagrams   │
│                   └───────┬───────┘                         │
│                 ┌─────────┴─────────┐                       │
│                 │    Runbooks      │  ← Operations guides    │
│                 └─────────┬─────────┘                       │
│               ┌───────────┴───────────┐                     │
│               │    Onboarding        │  ← Getting started    │
│               └───────────────────────┘                     │
│                                                             │
│  More specific ▲                         ▼ More general     │
└─────────────────────────────────────────────────────────────┘
```

## C4 Model

### Level 1: System Context

```go
// Documents the system and its relationships with users and other systems

type SystemContext struct {
	System struct {
		Name        string
		Description string
		Technology  string
	}
	People          []Person
	ExternalSystems []ExternalSystem
	Relationships   []Relationship
}

// Example: E-Commerce Platform context
var ecommerceContext = SystemContext{
	System: struct {
		Name, Description, Technology string
	}{
		Name:        "E-Commerce Platform",
		Description: "Allows customers to browse products and place orders",
	},
	People: []Person{
		{Name: "Customer", Description: "Browses and purchases products"},
		{Name: "Admin", Description: "Manages products and orders"},
	},
	ExternalSystems: []ExternalSystem{
		{Name: "Payment Gateway", Description: "Processes credit card payments"},
		{Name: "Shipping Provider", Description: "Handles order fulfillment"},
		{Name: "Email Service", Description: "Sends transactional emails"},
	},
	Relationships: []Relationship{
		{From: "Customer", To: "E-Commerce Platform", Description: "Uses"},
		{From: "E-Commerce Platform", To: "Payment Gateway", Description: "Processes payments via"},
	},
}
```

```
┌─────────────────────────────────────────────────────────────┐
│                    SYSTEM CONTEXT                            │
│                                                             │
│    ┌──────────┐                      ┌──────────────┐       │
│    │ Customer │──────Uses───────────►│  E-Commerce  │       │
│    └──────────┘                      │   Platform   │       │
│                                      └──────┬───────┘       │
│    ┌──────────┐                             │               │
│    │  Admin   │──────Manages────────────────┤               │
│    └──────────┘                             │               │
│                                             │               │
│            ┌────────────────────────────────┼───────┐       │
│            │                                │       │       │
│            ▼                                ▼       ▼       │
│    ┌──────────────┐  ┌──────────────┐  ┌──────────────┐    │
│    │   Payment    │  │   Shipping   │  │    Email     │    │
│    │   Gateway    │  │   Provider   │  │   Service    │    │
│    └──────────────┘  └──────────────┘  └──────────────┘    │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

### Level 2: Container Diagram

```go
// Shows the high-level technical building blocks

type ContainerDiagram struct {
	Containers    []Container
	Relationships []ContainerRelationship
}

type Container struct {
	Name        string
	Type        string // "web-app" | "mobile-app" | "api" | "database" | "queue" | "file-store"
	Technology  string
	Description string
}

// Example
var ecommerceContainers = ContainerDiagram{
	Containers: []Container{
		{Name: "Web Application", Type: "web-app", Technology: "React, TypeScript", Description: "Customer-facing storefront"},
		{Name: "API Gateway", Type: "api", Technology: "Kong", Description: "Routes and rate-limits API requests"},
		{Name: "Order Service", Type: "api", Technology: "Go, net/http", Description: "Handles order processing"},
		{Name: "Order Database", Type: "database", Technology: "PostgreSQL", Description: "Stores order data"},
		{Name: "Message Queue", Type: "queue", Technology: "RabbitMQ", Description: "Async communication between services"},
	},
	Relationships: []ContainerRelationship{
		{From: "Web Application", To: "API Gateway", Protocol: "HTTPS", Description: "API calls"},
		{From: "API Gateway", To: "Order Service", Protocol: "HTTP", Description: "Routes requests"},
		{From: "Order Service", To: "Order Database", Protocol: "TCP", Description: "Reads/writes data"},
		{From: "Order Service", To: "Message Queue", Protocol: "AMQP", Description: "Publishes events"},
	},
}
```

### Level 3: Component Diagram

```go
// Shows the internal structure of a container

type ComponentDiagram struct {
	Container     string
	Components    []Component
	Relationships []ComponentRelationship
}

type Component struct {
	Name           string
	Responsibility string
	Technology     string
}

// Example: Order Service components
var orderServiceComponents = ComponentDiagram{
	Container: "Order Service",
	Components: []Component{
		{Name: "OrderHandler", Responsibility: "Handles HTTP requests", Technology: "net/http Handler"},
		{Name: "OrderService", Responsibility: "Business logic orchestration", Technology: "Go service struct"},
		{Name: "OrderRepository", Responsibility: "Data access abstraction", Technology: "sqlx/GORM repository"},
		{Name: "PaymentClient", Responsibility: "Payment gateway integration", Technology: "HTTP client"},
		{Name: "EventPublisher", Responsibility: "Publishes domain events", Technology: "RabbitMQ client"},
	},
	Relationships: []ComponentRelationship{
		{From: "OrderHandler", To: "OrderService", Description: "Uses"},
		{From: "OrderService", To: "OrderRepository", Description: "Persists via"},
		{From: "OrderService", To: "PaymentClient", Description: "Processes payments via"},
		{From: "OrderService", To: "EventPublisher", Description: "Publishes events via"},
	},
}
```

### Level 4: Code

```go
// Use doc comments and self-documenting code at this level (godoc conventions).

// OrderService handles order lifecycle operations.
//
// Responsibilities:
//   - Validate order data
//   - Process payments via PaymentClient
//   - Persist orders via OrderRepository
//   - Publish events for downstream systems
//
// Example:
//
//	order, err := svc.PlaceOrder(ctx, CreateOrderDTO{
//	    CustomerID: "cust-123",
//	    Items:      []OrderItem{{ProductID: "prod-1", Quantity: 2}},
//	})
type OrderService struct {
	orders    OrderRepository
	payments  PaymentClient
	publisher EventPublisher
}

func NewOrderService(orders OrderRepository, payments PaymentClient, publisher EventPublisher) *OrderService {
	return &OrderService{orders: orders, payments: payments, publisher: publisher}
}

// PlaceOrder places a new order.
//
// Flow:
//  1. Validate order data
//  2. Calculate totals
//  3. Process payment
//  4. Save order
//  5. Publish an OrderPlaced event
//
// It returns a *ValidationError if the order data is invalid, or a
// *PaymentError if payment processing fails.
func (s *OrderService) PlaceOrder(ctx context.Context, data CreateOrderDTO) (*Order, error) {
	// Implementation
	return nil, nil
}
```

## API Documentation

### OpenAPI/Swagger

```yaml
openapi: 3.0.3
info:
  title: Order Service API
  version: 1.0.0
  description: |
    API for managing orders in the e-commerce platform.

    ## Authentication
    All endpoints require Bearer token authentication.

    ## Rate Limiting
    - 100 requests per minute for standard users
    - 1000 requests per minute for premium users

paths:
  /orders:
    post:
      summary: Create a new order
      operationId: createOrder
      tags:
        - Orders
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/CreateOrderRequest'
            example:
              customerId: "cust-123"
              items:
                - productId: "prod-456"
                  quantity: 2
              shippingAddress:
                street: "123 Main St"
                city: "Tokyo"
                postalCode: "100-0001"
      responses:
        '201':
          description: Order created successfully
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Order'
        '400':
          description: Invalid request data
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Error'
        '402':
          description: Payment failed
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/PaymentError'

components:
  schemas:
    CreateOrderRequest:
      type: object
      required:
        - customerId
        - items
      properties:
        customerId:
          type: string
          description: Customer identifier
        items:
          type: array
          items:
            $ref: '#/components/schemas/OrderItem'
          minItems: 1
        shippingAddress:
          $ref: '#/components/schemas/Address'

    Order:
      type: object
      properties:
        id:
          type: string
          format: uuid
        status:
          type: string
          enum: [pending, confirmed, shipped, delivered, cancelled]
        total:
          type: number
          format: decimal
        createdAt:
          type: string
          format: date-time
```

## Runbooks

### Template

```markdown
# Runbook: {Service/Process Name}

## Overview
Brief description of the service and its role in the system.

## Quick Reference

| Item | Value |
|------|-------|
| Service URL | https://order-service.internal |
| Health Check | GET /health |
| Logs | Datadog: `service:order-service` |
| Dashboards | [Grafana](link) |
| On-Call | #platform-oncall |

## Common Operations

### Restart Service
```bash
kubectl rollout restart deployment/order-service -n production
```

### Scale Up
```bash
kubectl scale deployment/order-service --replicas=10 -n production
```

### Check Logs
```bash
kubectl logs -l app=order-service -n production --tail=100
```

## Alerts

### High Error Rate
**Trigger**: Error rate > 1% for 5 minutes
**Impact**: Customer orders may be failing
**Steps**:
1. Check recent deployments: `kubectl rollout history deployment/order-service`
2. Check downstream services: Payment, Inventory
3. Check database connectivity
4. If recent deploy, rollback: `kubectl rollout undo deployment/order-service`

### High Latency
**Trigger**: P99 latency > 2s for 5 minutes
**Impact**: Poor customer experience
**Steps**:
1. Check database slow queries
2. Check external service latency
3. Consider scaling up pods

## Disaster Recovery

### Database Restore
```bash
# List available backups
aws s3 ls s3://backups/order-db/

# Restore from backup
pg_restore -h $DB_HOST -d orders backup.dump
```

## Contacts
- Service Owner: @order-team
- Database: @platform-db
- Escalation: @engineering-manager
```

## README Templates

### Repository README

```markdown
# Order Service

Microservice responsible for order management in the e-commerce platform.

## Quick Start

```bash
# Prerequisites
- Node.js 20+
- Docker
- PostgreSQL 15+

# Setup
npm install
cp .env.example .env
npm run db:migrate

# Run
npm run dev

# Test
npm test
```

## Architecture

```
src/
├── controllers/     # HTTP handlers
├── services/        # Business logic
├── repositories/    # Data access
├── domain/          # Domain models
├── events/          # Event definitions
└── infrastructure/  # External integrations
```

## API Documentation

- [OpenAPI Spec](./docs/openapi.yaml)
- [Swagger UI](http://localhost:3000/docs) (when running locally)

## Configuration

| Variable | Description | Default |
|----------|-------------|---------|
| `DATABASE_URL` | PostgreSQL connection string | - |
| `RABBITMQ_URL` | RabbitMQ connection string | - |
| `PAYMENT_SERVICE_URL` | Payment service endpoint | - |

## Development

### Running Tests
```bash
npm test              # Unit tests
npm run test:e2e      # End-to-end tests
npm run test:coverage # With coverage
```

### Database Migrations
```bash
npm run db:migrate     # Run migrations
npm run db:migrate:new # Create new migration
npm run db:rollback    # Rollback last migration
```

## Deployment

Deployed via GitHub Actions to Kubernetes.
- `main` → Production
- `develop` → Staging

## Related

- [Architecture Decision Records](./docs/adr/)
- [Runbook](./docs/runbook.md)
- [API Documentation](./docs/api.md)
```

## Documentation Best Practices

### Keep Documentation Close to Code

```
project/
├── src/
│   ├── orders/
│   │   ├── README.md           # Module-specific docs
│   │   ├── order.service.ts
│   │   └── order.controller.ts
├── docs/
│   ├── architecture/
│   │   ├── c4-diagrams/
│   │   └── adr/
│   ├── api/
│   │   └── openapi.yaml
│   └── runbooks/
├── README.md                    # Project overview
└── CONTRIBUTING.md              # How to contribute
```

### Documentation as Code

```go
// Use tools that generate docs from code — godoc renders these comments directly.

// CalculateTotal calculates the total price of an order in minor units (cents).
//
// items is the order lines; discountPercent is an optional discount in the
// range 0-100 (pass 0 for no discount). It returns the calculated total.
//
// Example:
//
//	total := CalculateTotal([]OrderItem{
//	    {Price: 1000, Quantity: 2},
//	    {Price: 500, Quantity: 1},
//	}, 10)
//	// total == 2250 (10% discount applied)
func CalculateTotal(items []OrderItem, discountPercent int64) int64 {
	var subtotal int64
	for _, item := range items {
		subtotal += item.Price * int64(item.Quantity)
	}
	if discountPercent > 0 {
		return subtotal * (100 - discountPercent) / 100
	}
	return subtotal
}
```

### Living Documentation

```go
// Generate documentation from tests. Table-driven tests and descriptive
// subtest names (t.Run) read as living specifications.

func TestOrderService_PlaceOrder(t *testing.T) {
	t.Run("creates order with valid items", func(t *testing.T) {
		// Given
		items := []OrderItem{{ProductID: "prod-1", Quantity: 2}}

		// When
		order, err := orderService.PlaceOrder(ctx, CreateOrderDTO{CustomerID: "cust-1", Items: items})

		// Then
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if order.Status != "pending" {
			t.Errorf("status = %q, want pending", order.Status)
		}
		if len(order.Items) != 1 {
			t.Errorf("len(items) = %d, want 1", len(order.Items))
		}
	})

	t.Run("rejects order with empty items", func(t *testing.T) {
		// Given
		var items []OrderItem

		// When
		_, err := orderService.PlaceOrder(ctx, CreateOrderDTO{CustomerID: "cust-1", Items: items})

		// Then
		if err == nil || !strings.Contains(err.Error(), "at least one item") {
			t.Fatalf("expected 'at least one item' error, got %v", err)
		}
	})

	t.Run("processes payment before confirming order", func(t *testing.T) {
		// Given
		order := createPendingOrder(t)
		payments := &spyPaymentClient{}
		svc := NewOrderService(repo, payments, publisher)

		// When
		if err := svc.ConfirmOrder(ctx, order.ID); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Then
		if payments.chargedAmount != order.Total {
			t.Errorf("charged %d, want %d", payments.chargedAmount, order.Total)
		}
	})
}
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Onboarding | New team members ramp up faster |
| Maintenance | Understand system before changing it |
| Communication | Stakeholders understand architecture |
| Decision Support | Context for future decisions |
| Compliance | Audit requirements met |

## When to Document

- New systems or significant changes
- Decisions with long-term impact
- Non-obvious design choices
- Integration points
- Operational procedures
- Security considerations
