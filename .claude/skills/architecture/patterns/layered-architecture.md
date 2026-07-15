---
name: layered-architecture
description: "Classic N-tier layering and its dependency rule. WARNING: presentation/business/data are not Go package names; Go organizes packages by domain. Take the dependency direction, ignore the folder layout in Go. See the marked note in the file and code-quality package-naming.md."
phase: [design]
category: architecture/patterns
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Layered Architecture (N-Tier)

## Overview

Layered Architecture organizes code into horizontal layers, where each
layer has a specific role and only depends on the layer directly below it.

## ⚠️ In Go: Do Not Use the Layer Names as Package Names

> **Precedence:** below the package boundary, [code-quality](../../code-quality/SKILL.md) overrides this file. See [package-naming.md](../../code-quality/naming/package-naming.md).

The *dependency rule* below (each layer depends only on the one beneath it) is sound and transfers to Go. **The package layout does not.**

The examples in this file use `package presentation`, `package business`, and `package data`. Those are **construct names, not domain names** — they group code by *what it is* rather than *what it's about*. Go organizes by domain:

```go
// ❌ Layered, as written below — every feature is smeared across three packages,
//    and every change touches all three.
package presentation   // UserHandler, OrderHandler, InvoiceHandler
package business       // UserService, OrderService, InvoiceService
package data           // UserRepository, OrderRepository, InvoiceRepository

// ✅ Go — each package owns its type, its storage, and its rules.
//    A change to invoicing touches one package.
package user           // user.User, user.Store, user.ErrNotFound
package order          // order.Order, order.Store, order.StatusPending
package billing        // billing.Invoice, billing.Charge
```

Keep the layering as a **dependency direction inside and between domain packages** (handlers may call domain logic; domain logic may not import handlers). Enforce it with an import policy, not with a directory named after a tier.

`package-naming.md` bans `models`, `types`, `interfaces`, `constants`, and by the same reasoning `presentation`, `business`, and `data`.

Two further things in the examples below do not transfer to Go:

**The `shared/` tree.** The directory structure below contains `shared/util/`, `shared/constant/`, and `shared/httputil/`. `util`, `shared`, and `constant` are the canonical **junk-drawer** names — they describe nothing, so they attract everything, and eventually every package imports them. Split by purpose instead (`httpx`, `retry`, `sanitize`). See [package-naming.md](../../code-quality/naming/package-naming.md) and, for genuinely domain-less helpers like `ptr()`, the carve-out in [utility-functions.md](../../code-quality/patterns/utility-functions.md).

**The `business.UserService` interface.** `ports.go` below declares a 4-method `UserService` interface next to its only implementation (`userService`), and `NewUserService` returns the interface rather than the struct. That is the same interface pollution as [repository.md](../design-patterns/structural/repository.md) — see [interfaces.md](../../code-quality/patterns/interfaces.md): **accept interfaces, return structs**, and let the *consumer* declare the interface it needs.

## Traditional 3-Tier Architecture

```
┌─────────────────────────────────────┐
│       Presentation Layer            │  ← UI, API Handlers
│   (User Interface / API Layer)      │
├─────────────────────────────────────┤
│          │                          │
│          ▼                          │
├─────────────────────────────────────┤
│        Business Layer               │  ← Business Logic, Services
│     (Business Logic Layer)          │
├─────────────────────────────────────┤
│          │                          │
│          ▼                          │
├─────────────────────────────────────┤
│         Data Layer                  │  ← Data Access, ORM
│     (Data Access Layer)             │
└─────────────────────────────────────┘
              │
              ▼
        ┌───────────┐
        │ Database  │
        └───────────┘
```

## 4-Tier Architecture (with Domain)

```
┌─────────────────────────────────────┐
│       Presentation Layer            │
├─────────────────────────────────────┤
│        Application Layer            │  ← Use Cases, Orchestration
├─────────────────────────────────────┤
│          Domain Layer               │  ← Business Rules, Entities
├─────────────────────────────────────┤
│      Infrastructure Layer           │  ← Data Access, External APIs
└─────────────────────────────────────┘
```

## Directory Structure

```
internal/
├── presentation/              # Layer 1: UI/API
│   ├── user_handler.go
│   ├── order_handler.go
│   ├── middleware.go          # auth, error handling
│   ├── validator.go
│   └── dto.go                 # request/response DTOs
│
├── business/                  # Layer 2: Business Logic
│   ├── user_service.go
│   ├── order_service.go
│   ├── rules.go
│   └── ports.go               # service interfaces
│
├── data/                      # Layer 3: Data Access
│   ├── user_repository.go
│   ├── order_repository.go
│   ├── entity.go              # persistence models
│   └── migrations/
│
└── shared/                    # Cross-cutting concerns
    ├── util/
    ├── constant/
    └── httputil/
```

## Implementation

### Presentation Layer

```go
// internal/presentation/user_handler.go
package presentation

type UserHandler struct {
	users business.UserService
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var dto CreateUserDTO
	if err := decodeAndValidate(r, &dto); err != nil {
		writeError(w, err)
		return
	}
	user, err := h.users.Create(r.Context(), dto)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toResponse(user))
}

func (h *UserHandler) FindOne(w http.ResponseWriter, r *http.Request) {
	user, err := h.users.FindByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	if user == nil {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(user))
}

func (h *UserHandler) FindAll(w http.ResponseWriter, r *http.Request) {
	users, err := h.users.FindAll(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	resp := make([]UserResponseDTO, len(users))
	for i, u := range users {
		resp[i] = toResponse(u)
	}
	writeJSON(w, http.StatusOK, resp)
}

// internal/presentation/dto.go
type CreateUserDTO struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

func (d CreateUserDTO) Validate() error {
	switch {
	case !strings.Contains(d.Email, "@"):
		return &ValidationError{Field: "email", Msg: "invalid email"}
	case len(d.Name) < 2:
		return &ValidationError{Field: "name", Msg: "too short"}
	case len(d.Password) < 8:
		return &ValidationError{Field: "password", Msg: "too short"}
	}
	return nil
}

func toResponse(u *data.User) UserResponseDTO {
	return UserResponseDTO{
		ID:        u.ID,
		Email:     u.Email,
		Name:      u.Name,
		CreatedAt: u.CreatedAt.Format(time.RFC3339),
	}
}
```

### Business Layer

```go
// internal/business/user_service.go
package business

type UserService interface {
	Create(ctx context.Context, dto CreateUserDTO) (*data.User, error)
	FindByID(ctx context.Context, id string) (*data.User, error)
	FindAll(ctx context.Context) ([]*data.User, error)
	UpdatePassword(ctx context.Context, userID, newPassword string) error
}

type userService struct {
	users data.UserRepository
}

func NewUserService(users data.UserRepository) UserService {
	return &userService{users: users}
}

func (s *userService) Create(ctx context.Context, dto CreateUserDTO) (*data.User, error) {
	// Business validation
	existing, err := s.users.FindByEmail(ctx, dto.Email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, &ConflictError{Msg: "email already exists"}
	}

	// Business logic
	hashed, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	user := &data.User{
		Email:     dto.Email,
		Name:      dto.Name,
		Password:  string(hashed),
		CreatedAt: time.Now(),
	}
	return s.users.Save(ctx, user)
}

func (s *userService) FindByID(ctx context.Context, id string) (*data.User, error) {
	return s.users.FindByID(ctx, id)
}

func (s *userService) FindAll(ctx context.Context) ([]*data.User, error) {
	return s.users.FindAll(ctx)
}

func (s *userService) UpdatePassword(ctx context.Context, userID, newPassword string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return &NotFoundError{Msg: "user not found"}
	}
	// Business rule: password must differ from the current one
	if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(newPassword)) == nil {
		return &BadRequestError{Msg: "new password must be different"}
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	user.Password = string(hashed)
	_, err = s.users.Save(ctx, user)
	return err
}

// internal/business/order_service.go
type orderService struct {
	orders   data.OrderRepository
	products data.ProductRepository
	users    UserService // services can compose other services
}

func (s *orderService) CreateOrder(ctx context.Context, userID string, items []OrderItemDTO) (*data.Order, error) {
	// Verify the user exists
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, &NotFoundError{Msg: "user not found"}
	}

	// Calculate total and validate stock
	var total int64
	for _, item := range items {
		product, err := s.products.FindByID(ctx, item.ProductID)
		if err != nil {
			return nil, err
		}
		if product == nil {
			return nil, &NotFoundError{Msg: "product " + item.ProductID + " not found"}
		}
		if product.Stock < item.Quantity {
			return nil, &BadRequestError{Msg: "insufficient stock for " + product.Name}
		}
		total += product.Price * int64(item.Quantity)
	}

	order := &data.Order{
		UserID:    userID,
		Items:     items,
		Total:     total,
		Status:    "pending",
		CreatedAt: time.Now(),
	}
	return s.orders.Save(ctx, order)
}
```

### Data Layer

```go
// internal/data/entity.go
package data

type User struct {
	ID        string    `gorm:"primaryKey;type:uuid;default:gen_random_uuid()"`
	Email     string    `gorm:"uniqueIndex"`
	Name      string
	Password  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// internal/data/user_repository.go
type UserRepository interface {
	Save(ctx context.Context, user *User) (*User, error)
	FindByID(ctx context.Context, id string) (*User, error)
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindAll(ctx context.Context) ([]*User, error)
	Delete(ctx context.Context, id string) error
}

type gormUserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &gormUserRepository{db: db}
}

func (r *gormUserRepository) Save(ctx context.Context, user *User) (*User, error) {
	if err := r.db.WithContext(ctx).Save(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

func (r *gormUserRepository) FindByID(ctx context.Context, id string) (*User, error) {
	var u User
	err := r.db.WithContext(ctx).First(&u, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &u, err
}

func (r *gormUserRepository) FindByEmail(ctx context.Context, email string) (*User, error) {
	var u User
	err := r.db.WithContext(ctx).First(&u, "email = ?", email).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &u, err
}

func (r *gormUserRepository) FindAll(ctx context.Context) ([]*User, error) {
	var users []*User
	err := r.db.WithContext(ctx).Order("created_at DESC").Find(&users).Error
	return users, err
}

func (r *gormUserRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Delete(&User{}, "id = ?", id).Error
}
```

## Layer Dependencies

```
✅ Allowed Dependencies:
Presentation → Business → Data

❌ Forbidden Dependencies:
Data → Business (data layer shouldn't know business rules)
Business → Presentation (service shouldn't know about HTTP)
Data → Presentation (repository shouldn't format responses)
```

## Strict vs Relaxed Layering

### Strict Layering
Each layer can only access the layer immediately below.

```go
// ❌ Presentation directly accessing the Data layer
type UserHandler struct {
	users data.UserRepository // WRONG!
}

// ✅ Presentation goes through the Business layer
type UserHandler struct {
	users business.UserService // CORRECT
}
```

### Relaxed Layering
Layers can access any layer below them.

```go
// Presentation can read directly from Data for simple queries
type ReportHandler struct {
	orders  business.OrderService    // Business layer
	reports data.ReportRepository    // Data layer (for reads)
}
```

## Cross-Cutting Concerns

```
┌─────────────────────────────────────┐
│       Presentation Layer            │
├──────────────────────┬──────────────┤
│                      │              │
│    Business Layer    │  Logging     │
│                      │  Security    │
├──────────────────────┤  Caching     │
│                      │  Error       │
│      Data Layer      │  Handling    │
│                      │              │
└──────────────────────┴──────────────┘
```

### Implementation

```go
// internal/shared/httputil/logging.go — cross-cutting via middleware
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s - %s", r.Method, r.URL.Path, time.Since(start))
	})
}

// internal/shared/httputil/errors.go — centralized error handling
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeJSON(w, http.StatusInternalServerError, map[string]any{
					"statusCode": 500,
					"message":    "Internal server error",
					"timestamp":  time.Now().Format(time.RFC3339),
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
```

## Advantages and Disadvantages

### Advantages

| Advantage | Description |
|-----------|-------------|
| Simplicity | Easy to understand and implement |
| Separation | Clear separation of concerns |
| Testability | Layers can be tested independently |
| Familiar | Well-known pattern, easy onboarding |

### Disadvantages

| Disadvantage | Description |
|--------------|-------------|
| Coupling | Changes can cascade through layers |
| Overhead | May require passing data through layers |
| Rigidity | Strict rules can feel constraining |
| Database-Centric | Often becomes data-driven design |

## When to Use

### Good Fit
- CRUD-heavy applications
- Small to medium projects
- Teams familiar with traditional patterns
- Applications with clear layer boundaries

### Consider Alternatives When
- Complex domain logic (use DDD)
- Multiple delivery mechanisms (use Hexagonal)
- Microservices (use Clean Architecture)
- Event-driven systems (use CQRS)

## Migration Path

```
Layered Architecture
        ↓
Add interfaces at layer boundaries
        ↓
Introduce a domain layer
        ↓
Clean Architecture / Hexagonal
```
