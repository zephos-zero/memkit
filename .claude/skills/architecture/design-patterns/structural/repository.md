---
name: repository-pattern
description: "Abstracting data access behind a collection-like interface. WARNING for Go: do not export a producer-side multi-method interface (interface pollution); export a concrete Store and let the consumer declare the tiny interface it needs. Read the marked section; see code-quality interfaces.md."
phase: [design]
category: architecture/design-patterns/structural
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Repository Pattern

## Overview

The Repository pattern mediates between the domain and data mapping layers,
acting like an in-memory collection of domain objects. It provides a clean
separation between data access logic and business logic.

## ⚠️ In Go: Keep the Store, Drop the Producer-Side Interface

> **Precedence:** below the package boundary, [code-quality](../../../code-quality/SKILL.md) overrides this file. See [interfaces.md](../../../code-quality/patterns/interfaces.md) and [code-smells.md](../../../code-quality/refactoring/code-smells.md) (smell #2, *Interface Pollution*).

The **concept** — isolate persistence behind a type so the domain doesn't know about SQL — is right and transfers. The **shape below does not.** Two specific problems with the `Repository[T, ID]` / `UserRepository` interfaces in this file:

**1. The interface is too big.** Six methods (`FindByID`, `FindAll`, `Save`, `Delete`, `Exists`, `FindByEmail`). Every fake must implement all six, even for a caller that only reads one. *"The bigger the interface, the weaker the abstraction."*

**2. It is declared by the producer.** In Go the **consumer** declares the interface it needs, so it stays minimal and the producing package has no dependency on it at all.

```go
// ❌ As written in this file — a 6-method interface, declared next to its
//    own implementation. This is code-smells.md #2, verbatim.
package store

type UserRepository interface {
    FindByID(ctx context.Context, id string) (*User, error)
    FindAll(ctx context.Context) ([]User, error)
    Save(ctx context.Context, u User) (User, error)
    Delete(ctx context.Context, id string) error
    Exists(ctx context.Context, id string) (bool, error)
    FindByEmail(ctx context.Context, email string) (*User, error)
}

type PostgresUserRepository struct{ db *sql.DB }

// ✅ Go — the producer exports a concrete type. No interface at all.
package store

type UserStore struct{ db *sql.DB }

func NewUserStore(db *sql.DB) *UserStore { ... }
func (s *UserStore) User(ctx context.Context, id string) (*User, error) { ... }

// ✅ ...and the CONSUMER declares the one method it actually calls.
package notify

type userGetter interface {
    User(ctx context.Context, id string) (*store.User, error)
}

type Notifier struct{ users userGetter }
```

Now `notify` is tested with a four-line fake, and `store` has never heard of `notify`.

**Corollaries for Go:**
- Name it `Store`, not `Repository` — and never `store.UserRepository` (see the no-stutter rule).
- Return a concrete `*UserStore`; **accept interfaces, return structs**.
- Don't build a generic `Repository[T, ID]`. It maximizes exactly the interface size you want to minimize.
- The `InMemoryUserRepository` below is a **test double**, not a reason for a production interface. It belongs behind the consumer's tiny interface — see [test-doubles.md](../../../code-quality/testing/test-doubles.md).

## Basic Repository Interface

```go
// Generic repository interface (Go 1.18+ generics)
type Repository[T any, ID comparable] interface {
	FindByID(ctx context.Context, id ID) (*T, error)
	FindAll(ctx context.Context) ([]T, error)
	Save(ctx context.Context, entity T) (T, error)
	Delete(ctx context.Context, id ID) error
	Exists(ctx context.Context, id ID) (bool, error)
}

// Domain-specific repository
type UserRepository interface {
	Repository[User, string]
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindByRole(ctx context.Context, role UserRole) ([]User, error)
	FindActive(ctx context.Context) ([]User, error)
}

type OrderRepository interface {
	Repository[Order, string]
	FindByCustomerID(ctx context.Context, customerID string) ([]Order, error)
	FindByStatus(ctx context.Context, status OrderStatus) ([]Order, error)
	FindByDateRange(ctx context.Context, start, end time.Time) ([]Order, error)
}
```

## Implementation

### In-Memory Repository (Testing)

```go
type InMemoryUserRepository struct {
	mu    sync.RWMutex
	users map[string]User
}

func NewInMemoryUserRepository() *InMemoryUserRepository {
	return &InMemoryUserRepository{users: make(map[string]User)}
}

func (r *InMemoryUserRepository) FindByID(ctx context.Context, id string) (*User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if u, ok := r.users[id]; ok {
		return &u, nil
	}
	return nil, nil
}

func (r *InMemoryUserRepository) FindAll(ctx context.Context) ([]User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]User, 0, len(r.users))
	for _, u := range r.users {
		out = append(out, u)
	}
	return out, nil
}

func (r *InMemoryUserRepository) Save(ctx context.Context, user User) (User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users[user.ID] = user
	return user, nil
}

func (r *InMemoryUserRepository) Delete(ctx context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.users, id)
	return nil
}

func (r *InMemoryUserRepository) Exists(ctx context.Context, id string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.users[id]
	return ok, nil
}

func (r *InMemoryUserRepository) FindByEmail(ctx context.Context, email string) (*User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, u := range r.users {
		if u.Email == email {
			return &u, nil
		}
	}
	return nil, nil
}

func (r *InMemoryUserRepository) FindByRole(ctx context.Context, role UserRole) ([]User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []User
	for _, u := range r.users {
		if u.Role == role {
			out = append(out, u)
		}
	}
	return out, nil
}

func (r *InMemoryUserRepository) FindActive(ctx context.Context) ([]User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []User
	for _, u := range r.users {
		if u.IsActive {
			out = append(out, u)
		}
	}
	return out, nil
}

// Test helpers
func (r *InMemoryUserRepository) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users = make(map[string]User)
}

func (r *InMemoryUserRepository) Seed(users []User) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range users {
		r.users[u.ID] = u
	}
}
```

### SQL Repository

```go
type PostgresUserRepository struct {
	db *sql.DB
}

func NewPostgresUserRepository(db *sql.DB) *PostgresUserRepository {
	return &PostgresUserRepository{db: db}
}

func (r *PostgresUserRepository) FindByID(ctx context.Context, id string) (*User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT * FROM users WHERE id = $1`, id)
	return r.scanOne(row)
}

func (r *PostgresUserRepository) FindAll(ctx context.Context) ([]User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT * FROM users ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanMany(rows)
}

func (r *PostgresUserRepository) Save(ctx context.Context, user User) (User, error) {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, email, name, role, is_active, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (id) DO UPDATE SET
		   email = $2, name = $3, role = $4, is_active = $5, updated_at = $7`,
		user.ID, user.Email, user.Name, user.Role, user.IsActive, user.CreatedAt, time.Now(),
	)
	if err != nil {
		return User{}, err
	}
	return user, nil
}

func (r *PostgresUserRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, id)
	return err
}

func (r *PostgresUserRepository) Exists(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, id).Scan(&exists)
	return exists, err
}

func (r *PostgresUserRepository) FindByEmail(ctx context.Context, email string) (*User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT * FROM users WHERE email = $1`, email)
	return r.scanOne(row)
}

func (r *PostgresUserRepository) FindByRole(ctx context.Context, role UserRole) ([]User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT * FROM users WHERE role = $1`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanMany(rows)
}

func (r *PostgresUserRepository) FindActive(ctx context.Context) ([]User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT * FROM users WHERE is_active = true`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanMany(rows)
}

func (r *PostgresUserRepository) scanOne(row *sql.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *PostgresUserRepository) scanMany(rows *sql.Rows) ([]User, error) {
	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}
```

### ORM Repository (GORM)

```go
// UserEntity is the persistence model mapped by GORM.
type UserEntity struct {
	ID        string `gorm:"primaryKey"`
	Email     string
	Name      string
	Role      string
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type GormUserRepository struct {
	db *gorm.DB
}

func NewGormUserRepository(db *gorm.DB) *GormUserRepository {
	return &GormUserRepository{db: db}
}

func (r *GormUserRepository) FindByID(ctx context.Context, id string) (*User, error) {
	var e UserEntity
	err := r.db.WithContext(ctx).First(&e, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.toDomain(e), nil
}

func (r *GormUserRepository) FindAll(ctx context.Context) ([]User, error) {
	var entities []UserEntity
	if err := r.db.WithContext(ctx).Order("created_at DESC").Find(&entities).Error; err != nil {
		return nil, err
	}
	return r.toDomainSlice(entities), nil
}

func (r *GormUserRepository) Save(ctx context.Context, user User) (User, error) {
	e := r.toEntity(user)
	if err := r.db.WithContext(ctx).Save(&e).Error; err != nil {
		return User{}, err
	}
	return *r.toDomain(e), nil
}

func (r *GormUserRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Delete(&UserEntity{}, "id = ?", id).Error
}

func (r *GormUserRepository) Exists(ctx context.Context, id string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&UserEntity{}).Where("id = ?", id).Count(&count).Error
	return count > 0, err
}

func (r *GormUserRepository) FindByEmail(ctx context.Context, email string) (*User, error) {
	var e UserEntity
	err := r.db.WithContext(ctx).First(&e, "email = ?", email).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.toDomain(e), nil
}

func (r *GormUserRepository) FindByRole(ctx context.Context, role UserRole) ([]User, error) {
	var entities []UserEntity
	if err := r.db.WithContext(ctx).Where("role = ?", role).Find(&entities).Error; err != nil {
		return nil, err
	}
	return r.toDomainSlice(entities), nil
}

func (r *GormUserRepository) FindActive(ctx context.Context) ([]User, error) {
	var entities []UserEntity
	if err := r.db.WithContext(ctx).Where("is_active = ?", true).Find(&entities).Error; err != nil {
		return nil, err
	}
	return r.toDomainSlice(entities), nil
}

func (r *GormUserRepository) toDomain(e UserEntity) *User {
	return &User{
		ID:        e.ID,
		Email:     e.Email,
		Name:      e.Name,
		Role:      UserRole(e.Role),
		IsActive:  e.IsActive,
		CreatedAt: e.CreatedAt,
		UpdatedAt: e.UpdatedAt,
	}
}

func (r *GormUserRepository) toDomainSlice(entities []UserEntity) []User {
	out := make([]User, len(entities))
	for i, e := range entities {
		out[i] = *r.toDomain(e)
	}
	return out
}

func (r *GormUserRepository) toEntity(u User) UserEntity {
	return UserEntity{
		ID:        u.ID,
		Email:     u.Email,
		Name:      u.Name,
		Role:      string(u.Role),
		IsActive:  u.IsActive,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}
```

## Specification Pattern

```go
// Specification interface
type Specification[T any] interface {
	IsSatisfiedBy(entity T) bool
	ToSQL() (sql string, params []any)
}

// Specifications
type UserIsActiveSpec struct{}

func (UserIsActiveSpec) IsSatisfiedBy(u User) bool     { return u.IsActive }
func (UserIsActiveSpec) ToSQL() (string, []any)        { return "is_active = true", nil }

type UserHasRoleSpec struct {
	Role UserRole
}

func (s UserHasRoleSpec) IsSatisfiedBy(u User) bool { return u.Role == s.Role }
func (s UserHasRoleSpec) ToSQL() (string, []any)    { return "role = $1", []any{s.Role} }

type UserCreatedAfterSpec struct {
	Date time.Time
}

func (s UserCreatedAfterSpec) IsSatisfiedBy(u User) bool { return u.CreatedAt.After(s.Date) }
func (s UserCreatedAfterSpec) ToSQL() (string, []any)    { return "created_at > $1", []any{s.Date} }

// Composite specification
type AndSpecification[T any] struct {
	Specs []Specification[T]
}

func (a AndSpecification[T]) IsSatisfiedBy(entity T) bool {
	for _, spec := range a.Specs {
		if !spec.IsSatisfiedBy(entity) {
			return false
		}
	}
	return true
}

func (a AndSpecification[T]) ToSQL() (string, []any) {
	var clauses []string
	var params []any
	offset := 0
	for _, spec := range a.Specs {
		sql, p := spec.ToSQL()
		clauses = append(clauses, "("+renumberParams(sql, offset)+")")
		params = append(params, p...)
		offset += len(p)
	}
	return strings.Join(clauses, " AND "), params
}

// renumberParams shifts $1, $2, ... by offset.
func renumberParams(sql string, offset int) string {
	re := regexp.MustCompile(`\$(\d+)`)
	return re.ReplaceAllStringFunc(sql, func(m string) string {
		n, _ := strconv.Atoi(m[1:])
		return "$" + strconv.Itoa(n+offset)
	})
}

// Repository with specification support
type SpecificationRepository[T any, ID comparable] interface {
	Repository[T, ID]
	FindBySpec(ctx context.Context, spec Specification[T]) ([]T, error)
	CountBySpec(ctx context.Context, spec Specification[T]) (int, error)
}

func (r *PostgresUserRepository) FindBySpec(ctx context.Context, spec Specification[User]) ([]User, error) {
	sql, params := spec.ToSQL()
	rows, err := r.db.QueryContext(ctx, `SELECT * FROM users WHERE `+sql, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanMany(rows)
}

func (r *PostgresUserRepository) CountBySpec(ctx context.Context, spec Specification[User]) (int, error) {
	sql, params := spec.ToSQL()
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE `+sql, params...).Scan(&count)
	return count, err
}

// Usage
activeAdmins, err := userRepo.FindBySpec(ctx, AndSpecification[User]{
	Specs: []Specification[User]{
		UserIsActiveSpec{},
		UserHasRoleSpec{Role: "admin"},
		UserCreatedAfterSpec{Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
	},
})
```

## Unit of Work Pattern

```go
type UnitOfWork interface {
	Users() UserRepository
	Orders() OrderRepository
	Commit() error
	Rollback() error
}

type PostgresUnitOfWork struct {
	tx    *sql.Tx
	users UserRepository
	orders OrderRepository
}

func BeginUnitOfWork(ctx context.Context, db *sql.DB) (*PostgresUnitOfWork, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &PostgresUnitOfWork{tx: tx}, nil
}

func (u *PostgresUnitOfWork) Users() UserRepository {
	if u.users == nil {
		u.users = NewPostgresUserRepositoryTx(u.tx)
	}
	return u.users
}

func (u *PostgresUnitOfWork) Orders() OrderRepository {
	if u.orders == nil {
		u.orders = NewPostgresOrderRepositoryTx(u.tx)
	}
	return u.orders
}

func (u *PostgresUnitOfWork) Commit() error   { return u.tx.Commit() }
func (u *PostgresUnitOfWork) Rollback() error { return u.tx.Rollback() }

// Usage
func TransferOrder(ctx context.Context, db *sql.DB, userID, orderID string) error {
	uow, err := BeginUnitOfWork(ctx, db)
	if err != nil {
		return err
	}
	// Rollback is a no-op after a successful Commit.
	defer uow.Rollback()

	user, err := uow.Users().FindByID(ctx, userID)
	if err != nil {
		return err
	}
	order, err := uow.Orders().FindByID(ctx, orderID)
	if err != nil {
		return err
	}
	if user == nil || order == nil {
		return errors.New("not found")
	}

	order.AssignTo(*user)

	if _, err := uow.Orders().Save(ctx, *order); err != nil {
		return err
	}
	return uow.Commit()
}
```

## Caching Repository Decorator

```go
type CachedUserRepository struct {
	repo  UserRepository
	cache Cache
	ttl   time.Duration
}

func NewCachedUserRepository(repo UserRepository, cache Cache, ttl time.Duration) *CachedUserRepository {
	return &CachedUserRepository{repo: repo, cache: cache, ttl: ttl}
}

func (r *CachedUserRepository) FindByID(ctx context.Context, id string) (*User, error) {
	key := "user:" + id
	if cached, ok := r.cache.Get(ctx, key); ok {
		u := cached.(User)
		return &u, nil
	}

	user, err := r.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if user != nil {
		r.cache.Set(ctx, key, *user, r.ttl)
	}
	return user, nil
}

func (r *CachedUserRepository) Save(ctx context.Context, user User) (User, error) {
	saved, err := r.repo.Save(ctx, user)
	if err != nil {
		return User{}, err
	}
	r.cache.Delete(ctx, "user:"+user.ID)
	r.cache.Delete(ctx, "user:email:"+user.Email)
	return saved, nil
}

func (r *CachedUserRepository) FindByEmail(ctx context.Context, email string) (*User, error) {
	key := "user:email:" + email
	if cached, ok := r.cache.Get(ctx, key); ok {
		u := cached.(User)
		return &u, nil
	}

	user, err := r.repo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user != nil {
		r.cache.Set(ctx, key, *user, r.ttl)
	}
	return user, nil
}

// ... delegate other methods to r.repo ...
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Testability | Easy to fake with an interface for unit tests |
| Separation | Data access isolated from business logic |
| Flexibility | Swap storage implementations |
| Domain Focus | Domain objects stay pure |
| Query Reuse | Common queries defined once |

## When to Use

- Complex domain models
- Multiple data sources
- Need for unit testing
- ORM abstraction needed
- CQRS/Clean Architecture
