---
name: separation-of-concerns
description: "Dividing a program so each part has one reason to change; horizontal vs vertical slicing and cross-cutting concerns. Use when one unit mixes parsing, business rules, and I/O. For the Go mechanics of splitting pure logic from I/O, see code-quality extract-function.md."
phase: [design]
category: architecture/principles
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Separation of Concerns (SoC)

## Overview

Separation of Concerns is the principle of dividing a program into
distinct sections, each addressing a separate concern. A concern is
a set of information that affects the code.

## Core Concept

```
┌─────────────────────────────────────────────────────────────┐
│                      Application                             │
├─────────────────┬─────────────────┬─────────────────────────┤
│   Presentation  │    Business     │     Data Access          │
│   (UI/API)      │    Logic        │     (Persistence)        │
├─────────────────┼─────────────────┼─────────────────────────┤
│ • Handlers      │ • Services      │ • Repositories           │
│ • Views         │ • Domain Models │ • Database Clients       │
│ • DTOs          │ • Validators    │ • ORMs                   │
│ • Serializers   │ • Business Rules│ • Cache                  │
└─────────────────┴─────────────────┴─────────────────────────┘
```

## Bad Example - Mixed Concerns

```go
// ❌ Handler doing everything
func (h *UserHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	// Validation (should be separate)
	if body.Email == "" || !strings.Contains(body.Email, "@") {
		writeJSON(w, 400, map[string]string{"error": "Invalid email"})
		return
	}
	if len(body.Password) < 8 {
		writeJSON(w, 400, map[string]string{"error": "Password too short"})
		return
	}

	// Business logic (should be in service)
	hashed, _ := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)

	// Direct database access (should be in repository)
	var exists bool
	h.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, body.Email).Scan(&exists)
	if exists {
		writeJSON(w, 409, map[string]string{"error": "Email already exists"})
		return
	}

	var id string
	var createdAt time.Time
	h.db.QueryRow(
		`INSERT INTO users (email, password, created_at) VALUES ($1, $2, NOW()) RETURNING id, created_at`,
		body.Email, string(hashed),
	).Scan(&id, &createdAt)

	// Email sending (should be a separate service)
	h.mailer.Send(body.Email, "Welcome!", "<h1>Welcome "+body.Email+"</h1>")

	// Logging mixed in (should be middleware)
	log.Printf("User created: %s", id)

	// Response formatting mixed with logic
	writeJSON(w, 201, map[string]any{"id": id, "email": body.Email, "createdAt": createdAt})
}
```

## Good Example - Separated Concerns

```go
// ✅ Presentation layer — handler
// presentation/user_handler.go
type UserHandler struct {
	service *UserService
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var dto CreateUserDTO
	if err := decodeAndValidate(r, &dto); err != nil {
		writeError(w, err)
		return
	}
	user, err := h.service.Create(r.Context(), dto)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toUserResponse(user))
}

// ✅ Presentation layer — DTO & validation
// presentation/dto.go
type CreateUserDTO struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (d CreateUserDTO) Validate() error {
	if d.Email == "" || !strings.Contains(d.Email, "@") {
		return &ValidationError{Field: "email", Msg: "invalid email"}
	}
	if len(d.Password) < 8 {
		return &ValidationError{Field: "password", Msg: "must be at least 8 characters"}
	}
	return nil
}

// ✅ Presentation layer — mapper
// presentation/mapper.go
type UserResponseDTO struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	CreatedAt string `json:"createdAt"`
}

func toUserResponse(u *User) UserResponseDTO {
	return UserResponseDTO{
		ID:        u.ID,
		Email:     u.Email,
		CreatedAt: u.CreatedAt.Format(time.RFC3339),
	}
}

// ✅ Business layer — service
// application/user_service.go
type UserService struct {
	users     UserRepository
	hasher    PasswordHasher
	publisher EventPublisher
}

func (s *UserService) Create(ctx context.Context, dto CreateUserDTO) (*User, error) {
	// Business validation
	exists, err := s.users.ExistsByEmail(ctx, dto.Email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, &EmailAlreadyExistsError{Email: dto.Email}
	}

	// Business logic
	hashed, err := s.hasher.Hash(dto.Password)
	if err != nil {
		return nil, err
	}
	user := NewUser(dto.Email, hashed)

	// Persistence
	if err := s.users.Save(ctx, user); err != nil {
		return nil, err
	}

	// Side effects via events
	s.publisher.Publish(ctx, UserCreatedEvent{User: user})
	return &user, nil
}

// ✅ Data access layer — repository
// infrastructure/user_repository.go
type PostgresUserRepository struct {
	db *sql.DB
}

func (r *PostgresUserRepository) Save(ctx context.Context, u User) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, email, password, created_at) VALUES ($1, $2, $3, $4)`,
		u.ID, u.Email, u.Password, u.CreatedAt)
	return err
}

func (r *PostgresUserRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, email).Scan(&exists)
	return exists, err
}

// ✅ Infrastructure — event handler (separate concern)
// infrastructure/user_created_handler.go
type UserCreatedHandler struct {
	emails EmailService
}

func (h *UserCreatedHandler) Handle(ctx context.Context, event UserCreatedEvent) error {
	return h.emails.SendWelcome(ctx, event.User.Email)
}
```

## Horizontal vs Vertical Separation

### Horizontal (Layer-based)

```
┌─────────────────────────────────────────┐
│           Presentation Layer            │  ← HTTP, gRPC, CLI
├─────────────────────────────────────────┤
│           Application Layer             │  ← Use Cases, Services
├─────────────────────────────────────────┤
│             Domain Layer                │  ← Business Logic
├─────────────────────────────────────────┤
│          Infrastructure Layer           │  ← DB, External APIs
└─────────────────────────────────────────┘
```

### Vertical (Feature-based)

```
┌─────────────┬─────────────┬─────────────┐
│    Users    │   Orders    │  Products   │
├─────────────┼─────────────┼─────────────┤
│ Handler     │ Handler     │ Handler     │
│ Service     │ Service     │ Service     │
│ Repository  │ Repository  │ Repository  │
│ Entity      │ Entity      │ Entity      │
└─────────────┴─────────────┴─────────────┘
```

### Combined Approach (Recommended)

```
internal/
├── user/                    # Vertical slice (Go package per feature)
│   ├── handler.go           # Presentation
│   ├── dto.go
│   ├── service.go           # Application
│   ├── user.go              # Domain entity
│   ├── repository.go        # Domain port (interface)
│   └── postgres_repo.go     # Infrastructure adapter
├── order/
└── product/
shared/                      # Cross-cutting concerns
├── middleware/
├── auth/
└── httputil/
```

## Cross-Cutting Concerns

Some concerns span multiple layers and need special handling.

### Logging

```go
// ❌ Logging scattered everywhere
func (s *OrderService) Create(ctx context.Context, dto CreateOrderDTO) (*Order, error) {
	log.Printf("Creating order: %+v", dto)
	order, err := s.doCreate(ctx, dto)
	if err != nil {
		log.Printf("Failed to create order: %v", err)
		return nil, err
	}
	log.Printf("Order created: %s", order.ID)
	return order, nil
}

// ✅ Logging as a cross-cutting concern (middleware)
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusRecorder{ResponseWriter: w, status: 200}

		next.ServeHTTP(rw, r)

		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rw.status, time.Since(start))
	})
}
```

### Authentication/Authorization

```go
// ❌ Auth logic mixed in handler
func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	// Auth check mixed with business logic
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	claims, err := jwt.Verify(token, secret)
	if err != nil || !slices.Contains(claims.Permissions, "create:orders") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// Business logic starts here...
}

// ✅ Auth as a separate concern (middleware)
// middleware/auth.go
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		claims, err := jwt.Verify(token, secret)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), userKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// middleware/permission.go
func RequirePermission(perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := r.Context().Value(userKey).(*Claims)
			if !slices.Contains(claims.Permissions, perm) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Usage — clean handler, auth applied at routing time
mux.Handle("POST /orders",
	RequireAuth(RequirePermission("create:orders")(http.HandlerFunc(orderHandler.Create))))
```

### Error Handling

```go
// ❌ Error handling mixed everywhere
func (s *ProductService) FindByID(ctx context.Context, id string) (*Product, error) {
	product, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrConnRefused) {
			return nil, &HTTPError{Status: 503, Message: "Database unavailable"}
		}
		return nil, err
	}
	if product == nil {
		return nil, &HTTPError{Status: 404, Message: "Product not found"}
	}
	return product, nil
}

// ✅ Centralized error handling
// Domain errors carry meaning, not transport concerns
type ProductNotFoundError struct{ ID string }

func (e *ProductNotFoundError) Error() string {
	return fmt.Sprintf("product %s not found", e.ID)
}

// Service returns domain errors
func (s *ProductService) FindByID(ctx context.Context, id string) (*Product, error) {
	product, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, &ProductNotFoundError{ID: id}
	}
	return product, nil
}

// A single mapper translates domain errors to HTTP responses
func writeError(w http.ResponseWriter, err error) {
	var notFound *ProductNotFoundError
	var validation *ValidationError
	switch {
	case errors.As(err, &notFound):
		writeJSON(w, 404, map[string]string{"error": "NOT_FOUND", "message": err.Error()})
	case errors.As(err, &validation):
		writeJSON(w, 400, map[string]any{"error": "VALIDATION_ERROR", "details": validation})
	default:
		writeJSON(w, 500, map[string]string{"error": "INTERNAL_ERROR", "message": "An unexpected error occurred"})
	}
}
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Maintainability | Changes in one area don't affect others |
| Testability | Units can be tested in isolation |
| Reusability | Components can be reused in different contexts |
| Understandability | Code is organized logically |
| Parallel Development | Teams can work on different concerns |

## Warning Signs of Mixed Concerns

- Handlers with database queries
- Services with HTTP response formatting
- Entities coupled to transport/serialization tags
- Business logic in middleware
- Database rows used directly as API responses
- Configuration values hardcoded in business logic
