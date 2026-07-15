---
name: test-doubles
description: "Test doubles in Go, usually just a small struct implementing the interface: the vocabulary (stub/fake/spy/mock) and why hand-written fakes beat mock frameworks. Use when isolating a collaborator in a test. Reaching for a mocking library is a decision you should have to justify."
phase: [implement]
category: code-quality/testing
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Test Doubles

## Overview

Go's implicit interfaces mean a test double is usually just a struct with the right methods — no framework, no code generation, no DSL. The default answer to "how do I mock this?" should be "write a ten-line struct," and reaching for a mocking library is a decision you should have to justify.

## The Vocabulary

| Double | What it does | Use when |
|--------|--------------|----------|
| **Stub** | Returns canned values | You need the dependency to return *something* |
| **Fake** | A real, working, simplified implementation | You need behavior (an in-memory store) |
| **Spy** | Records how it was called | The *call* is the thing under test |
| **Mock** | Asserts on calls, fails if expectations are unmet | Rarely — see below |

Names follow the behavior: `Stub`, `AlwaysDeclines`, `spyMailer`, `fakeStore`.

## Keep the Interface Small

The size of your double is decided by the size of the interface — and you control that, because the *consumer* declares it. See [interfaces.md](../patterns/interfaces.md).

```go
// ❌ Bad - The consumer depends on a 12-method interface, so every fake
// must implement 12 methods.
type Store interface {
    Get(context.Context, string) (*User, error)
    Put(context.Context, *User) error
    Delete(context.Context, string) error
    // ... 9 more
}

// ✅ Good - The consumer declares the one method it uses.
// The fake is now three lines.
package notify

type userGetter interface {
    Get(ctx context.Context, id string) (*user.User, error)
}

type Notifier struct {
    users userGetter
}
```

```go
// The entire double:
type fakeUserGetter struct {
    user *user.User
    err  error
}

func (f fakeUserGetter) Get(context.Context, string) (*user.User, error) {
    return f.user, f.err
}
```

## Stubs

The simplest useful double: canned answers, no logic.

```go
// ✅ Good - Function fields make each test configure exactly what it needs
type stubStore struct {
    getFn func(ctx context.Context, id string) (*User, error)
    putFn func(ctx context.Context, u *User) error
}

func (s stubStore) Get(ctx context.Context, id string) (*User, error) {
    return s.getFn(ctx, id)
}

func (s stubStore) Put(ctx context.Context, u *User) error {
    return s.putFn(ctx, u)
}
```

```go
func TestNotifier_Notify_StoreFails(t *testing.T) {
    n := New(stubStore{
        getFn: func(context.Context, string) (*User, error) {
            return nil, ErrNotFound
        },
    })

    err := n.Notify(context.Background(), "u1")
    if !errors.Is(err, ErrNotFound) {
        t.Errorf("Notify() error = %v, want ErrNotFound", err)
    }
}
```

Name stubs by their *behavior* when it's fixed — this reads far better at the call site than a configurable stub would:

```go
// ✅ Good
type alwaysDeclines struct{}

func (alwaysDeclines) Charge(context.Context, Money) error {
    return ErrCardDeclined
}

type alwaysCharges struct{}

func (alwaysCharges) Charge(context.Context, Money) error { return nil }

// The test reads as a sentence:
svc := New(alwaysDeclines{})
```

## Fakes

A fake is a real implementation with the production concerns removed — the classic being an in-memory store. Fakes give you high-fidelity tests without the setup cost of a database.

```go
// ✅ Good - A working store, backed by a map
type fakeStore struct {
    mu sync.Mutex
    m  map[string]*User
}

func newFakeStore(users ...*User) *fakeStore {
    m := make(map[string]*User, len(users))
    for _, u := range users {
        m[u.ID] = u
    }
    return &fakeStore{m: m}
}

func (f *fakeStore) Get(_ context.Context, id string) (*User, error) {
    f.mu.Lock()
    defer f.mu.Unlock()

    u, ok := f.m[id]
    if !ok {
        return nil, fmt.Errorf("get %q: %w", id, ErrNotFound)
    }
    return u, nil
}

func (f *fakeStore) Put(_ context.Context, u *User) error {
    f.mu.Lock()
    defer f.mu.Unlock()

    f.m[u.ID] = u
    return nil
}
```

The mutex matters: tests running with `t.Parallel()` and `-race` will find you otherwise.

A fake must honor the same contract as the real thing — including its errors. A fake that returns `nil, nil` for a missing key when the real store returns `ErrNotFound` produces tests that pass and production that panics.

## Spies

When the *fact of the call* is the behavior under test.

```go
// ✅ Good
type spyMailer struct {
    mu    sync.Mutex
    sent  []sentMail
}

type sentMail struct {
    To      string
    Subject string
}

func (s *spyMailer) Send(_ context.Context, to, subject, _ string) error {
    s.mu.Lock()
    defer s.mu.Unlock()

    s.sent = append(s.sent, sentMail{To: to, Subject: subject})
    return nil
}

func (s *spyMailer) Sent() []sentMail {
    s.mu.Lock()
    defer s.mu.Unlock()

    return slices.Clone(s.sent)  // return a copy; don't leak internal state
}
```

```go
func TestRegister_SendsWelcomeEmail(t *testing.T) {
    mailer := &spyMailer{}
    svc := New(newFakeStore(), mailer)

    if err := svc.Register(context.Background(), "ada@example.com"); err != nil {
        t.Fatalf("Register() error = %v", err)
    }

    want := []sentMail{{To: "ada@example.com", Subject: "Welcome"}}
    if diff := cmp.Diff(want, mailer.Sent()); diff != "" {
        t.Errorf("sent mail mismatch (-want +got):\n%s", diff)
    }
}
```

## Partial Doubles via Interface Embedding

When you must satisfy a wide interface but only care about one method, embed the interface and leave the rest nil. Anything unexpected panics — which is exactly the signal you want.

```go
// ✅ Good - Implement 1 of 12 methods; the other 11 panic if called,
// telling you the code under test did something you didn't predict.
type fakeStore struct {
    store.Store  // embedded interface, nil

    getFn func(context.Context, string) (*User, error)
}

func (f *fakeStore) Get(ctx context.Context, id string) (*User, error) {
    return f.getFn(ctx, id)
}
```

See [embedding.md](../patterns/embedding.md).

## Test Double Packages

Doubles that several packages need go in a `<pkg>test` package — the Google convention. This keeps them out of the production dependency graph.

```go
// creditcardtest/creditcardtest.go
package creditcardtest

// Stub implements creditcard.Service and charges successfully.
type Stub struct{}

func (Stub) Charge(context.Context, creditcard.Card, creditcard.Money) error {
    return nil
}

// AlwaysDeclines implements creditcard.Service and rejects every charge.
type AlwaysDeclines struct{}

func (AlwaysDeclines) Charge(context.Context, creditcard.Card, creditcard.Money) error {
    return creditcard.ErrDeclined
}
```

```go
import "github.com/acme/billing/creditcardtest"

svc := billing.New(creditcardtest.AlwaysDeclines{})
```

## Prefer the Real Thing

A double is a *model* of a dependency, and every model can drift from reality. When the real thing is fast and hermetic, use it.

```go
// ✅ Good - The real filesystem, in a temp dir the test framework cleans up
func TestConfig_Load(t *testing.T) {
    dir := t.TempDir()  // removed automatically
    path := filepath.Join(dir, "config.yaml")

    if err := os.WriteFile(path, []byte("addr: :8080"), 0o600); err != nil {
        t.Fatal(err)
    }

    cfg, err := Load(path)
    ...
}

// ✅ Good - A real HTTP server, no HTTP client mock in sight
func TestClient_Get(t *testing.T) {
    srv := httptest.NewServer(http.HandlerFunc(
        func(w http.ResponseWriter, r *http.Request) {
            if got := r.URL.Path; got != "/users/1" {
                t.Errorf("path = %q, want %q", got, "/users/1")
            }
            json.NewEncoder(w).Encode(User{ID: "1"})
        }))
    defer srv.Close()

    c := New(srv.URL)
    got, err := c.Get(context.Background(), "1")
    ...
}

// ✅ Good - Real in-memory filesystem via fstest
fsys := fstest.MapFS{
    "config.yaml": &fstest.MapFile{Data: []byte("addr: :8080")},
}
```

`httptest`, `t.TempDir`, `fstest.MapFS`, and an in-memory SQLite all beat a hand-written double, because they can't drift from the contract.

## On Mocking Frameworks

`gomock` and `testify/mock` bring expectation DSLs, call-order assertions, and generated code. They are occasionally the right tool — a very wide interface, a large legacy surface — but the cost is real:

- Tests assert on *interactions* rather than *outcomes*, so they break during refactors that changed nothing observable.
- Generated mocks drift from the interface and must be regenerated.
- The DSL is a second language your team has to know.

Start with a hand-written struct. It's usually less code than the mock's setup lines, and it never goes stale.

```go
// ❌ Heavy - Framework setup, order assertions, and a test coupled to
// exactly how the implementation calls its dependency
mockStore.EXPECT().Get(gomock.Any(), "u1").Return(&User{}, nil).Times(1)

// ✅ Light - Same coverage, no framework, tests the outcome
svc := New(stubStore{
    getFn: func(context.Context, string) (*User, error) {
        return &User{ID: "u1"}, nil
    },
})
```

## Checklist

- [ ] Interfaces are small, declared by the consumer
- [ ] Doubles are hand-written structs, not generated mocks, by default
- [ ] Named for behavior: `alwaysDeclines`, `spyMailer`, `fakeStore`
- [ ] Shared doubles live in a `<pkg>test` package
- [ ] Fakes are safe for concurrent use (`t.Parallel()` + `-race`)
- [ ] Fakes return the same errors the real implementation does
- [ ] Spies return copies, not their internal slices
- [ ] The real implementation is used where it's fast (`httptest`, `t.TempDir`, `fstest`)
- [ ] Tests assert on outcomes, not on interaction sequences

## Related

- [interfaces.md](../patterns/interfaces.md) — consumer-declared interfaces
- [embedding.md](../patterns/embedding.md) — partial doubles
- [table-driven-tests.md](table-driven-tests.md) — the table that drives them
