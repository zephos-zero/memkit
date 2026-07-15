---
name: builder-pattern
description: "Assembling one complex object step by step; fluent and step builders. Notes that functional options are the idiomatic Go alternative for most constructors. Use for genuinely multi-step construction; for optional constructor params reach for code-quality functional-options.md instead."
phase: [design]
category: architecture/design-patterns/creational
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Builder Pattern

## Overview

The Builder pattern separates the construction of a complex object from
its representation, allowing the same construction process to create
different representations. In Go this shows up as a fluent builder or,
more idiomatically, the **functional options** pattern (shown below).

## Problem

```go
// ❌ Constructor with many parameters
func NewEmail(
	to, from, subject, body string,
	cc, bcc []string,
	replyTo string,
	attachments []Attachment,
	priority string,
	readReceipt bool,
	headers map[string]string,
) Email {
	// Hard to read, easy to mix up parameters
	return Email{}
}

// Usage — confusing parameter order, lots of zero values
email := NewEmail(
	"user@example.com",
	"noreply@company.com",
	"Welcome!",
	"Hello...",
	nil,      // cc
	nil,      // bcc
	"",       // replyTo
	nil,      // attachments
	"high",   // priority
	true,     // readReceipt
	nil,      // headers
)
```

## Solution: Fluent Builder

```go
// ✅ Builder pattern
type EmailData struct {
	To          string
	From        string
	Subject     string
	Body        string
	CC          []string
	BCC         []string
	ReplyTo     string
	Attachments []Attachment
	Priority    string
	ReadReceipt bool
	Headers     map[string]string
}

type EmailBuilder struct {
	email EmailData
}

func NewEmailBuilder() *EmailBuilder { return &EmailBuilder{} }

func (b *EmailBuilder) To(address string) *EmailBuilder      { b.email.To = address; return b }
func (b *EmailBuilder) From(address string) *EmailBuilder    { b.email.From = address; return b }
func (b *EmailBuilder) Subject(s string) *EmailBuilder       { b.email.Subject = s; return b }
func (b *EmailBuilder) Body(content string) *EmailBuilder    { b.email.Body = content; return b }
func (b *EmailBuilder) CC(addresses ...string) *EmailBuilder { b.email.CC = addresses; return b }
func (b *EmailBuilder) BCC(addresses ...string) *EmailBuilder { b.email.BCC = addresses; return b }
func (b *EmailBuilder) ReplyTo(address string) *EmailBuilder { b.email.ReplyTo = address; return b }

func (b *EmailBuilder) Attach(a Attachment) *EmailBuilder {
	b.email.Attachments = append(b.email.Attachments, a)
	return b
}

func (b *EmailBuilder) Priority(level string) *EmailBuilder { b.email.Priority = level; return b }

func (b *EmailBuilder) RequestReadReceipt() *EmailBuilder { b.email.ReadReceipt = true; return b }

func (b *EmailBuilder) Header(name, value string) *EmailBuilder {
	if b.email.Headers == nil {
		b.email.Headers = make(map[string]string)
	}
	b.email.Headers[name] = value
	return b
}

func (b *EmailBuilder) Build() (Email, error) {
	// Validate required fields
	switch {
	case b.email.To == "":
		return Email{}, errors.New("to address is required")
	case b.email.From == "":
		return Email{}, errors.New("from address is required")
	case b.email.Subject == "":
		return Email{}, errors.New("subject is required")
	case b.email.Body == "":
		return Email{}, errors.New("body is required")
	}
	return NewEmailFrom(b.email), nil
}

// Usage — clear and readable
email, err := NewEmailBuilder().
	To("user@example.com").
	From("noreply@company.com").
	Subject("Welcome!").
	Body("Hello, welcome to our platform!").
	Priority("high").
	RequestReadReceipt().
	Attach(Attachment{Filename: "guide.pdf", Content: pdfBytes}).
	Build()
```

## Idiomatic Alternative: Functional Options

```go
// The Go community often prefers functional options over a fluent builder.
type Option func(*EmailData)

func WithCC(addresses ...string) Option { return func(e *EmailData) { e.CC = addresses } }
func WithPriority(level string) Option  { return func(e *EmailData) { e.Priority = level } }
func WithReadReceipt() Option           { return func(e *EmailData) { e.ReadReceipt = true } }
func WithAttachment(a Attachment) Option {
	return func(e *EmailData) { e.Attachments = append(e.Attachments, a) }
}

func NewEmailWithOptions(to, from, subject, body string, opts ...Option) (Email, error) {
	e := EmailData{To: to, From: from, Subject: subject, Body: body}
	for _, opt := range opts {
		opt(&e)
	}
	return NewEmailFrom(e), nil
}

// Usage
email, err := NewEmailWithOptions(
	"user@example.com", "noreply@company.com", "Welcome!", "Hello...",
	WithPriority("high"), WithReadReceipt(),
)
```

## Builder with Director

```go
// Director encapsulates common construction sequences
type EmailDirector struct{}

func (d EmailDirector) BuildWelcomeEmail(user User) (Email, error) {
	return NewEmailBuilder().
		To(user.Email).
		From("welcome@company.com").
		Subject("Welcome to Our Platform!").
		Body(d.welcomeTemplate(user)).
		Priority("normal").
		Build()
}

func (d EmailDirector) BuildPasswordResetEmail(user User, resetToken string) (Email, error) {
	return NewEmailBuilder().
		To(user.Email).
		From("security@company.com").
		Subject("Password Reset Request").
		Body(d.passwordResetTemplate(user, resetToken)).
		Priority("high").
		Header("X-Priority", "1").
		Build()
}

func (d EmailDirector) BuildOrderConfirmationEmail(user User, order Order) (Email, error) {
	return NewEmailBuilder().
		To(user.Email).
		From("orders@company.com").
		Subject(fmt.Sprintf("Order Confirmation #%s", order.ID)).
		Body(d.orderTemplate(order)).
		Attach(d.invoicePDF(order)).
		Build()
}

func (d EmailDirector) welcomeTemplate(user User) string {
	return fmt.Sprintf("Hello %s, welcome to our platform!", user.Name)
}

func (d EmailDirector) passwordResetTemplate(user User, token string) string {
	return fmt.Sprintf("Click here to reset: %s?token=%s", resetURL, token)
}

func (d EmailDirector) orderTemplate(order Order) string {
	return fmt.Sprintf("Thank you for your order #%s", order.ID)
}

func (d EmailDirector) invoicePDF(order Order) Attachment {
	return Attachment{Filename: fmt.Sprintf("invoice-%s.pdf", order.ID), Content: nil}
}

// Usage
director := EmailDirector{}
welcomeEmail, _ := director.BuildWelcomeEmail(user)
resetEmail, _ := director.BuildPasswordResetEmail(user, token)
```

## Builder for Complex Objects

```go
// Query builder
type joinClause struct {
	kind, table, condition string
}

type whereClause struct {
	condition string
	params    []any
	or        bool
}

type orderClause struct {
	column, direction string
}

type QueryBuilder struct {
	selectCols []string
	from       string
	wheres     []whereClause
	joins      []joinClause
	orderBys   []orderClause
	limit      *int
	offset     *int
}

func NewQueryBuilder() *QueryBuilder {
	return &QueryBuilder{selectCols: []string{"*"}}
}

func (q *QueryBuilder) Select(cols ...string) *QueryBuilder { q.selectCols = cols; return q }
func (q *QueryBuilder) From(table string) *QueryBuilder     { q.from = table; return q }

func (q *QueryBuilder) Where(condition string, params ...any) *QueryBuilder {
	q.wheres = append(q.wheres, whereClause{condition: condition, params: params})
	return q
}

func (q *QueryBuilder) AndWhere(condition string, params ...any) *QueryBuilder {
	return q.Where(condition, params...)
}

func (q *QueryBuilder) OrWhere(condition string, params ...any) *QueryBuilder {
	q.wheres = append(q.wheres, whereClause{condition: condition, params: params, or: true})
	return q
}

func (q *QueryBuilder) Join(table, condition string) *QueryBuilder {
	q.joins = append(q.joins, joinClause{"INNER", table, condition})
	return q
}

func (q *QueryBuilder) LeftJoin(table, condition string) *QueryBuilder {
	q.joins = append(q.joins, joinClause{"LEFT", table, condition})
	return q
}

func (q *QueryBuilder) OrderBy(column, direction string) *QueryBuilder {
	if direction == "" {
		direction = "ASC"
	}
	q.orderBys = append(q.orderBys, orderClause{column, direction})
	return q
}

func (q *QueryBuilder) Limit(n int) *QueryBuilder  { q.limit = &n; return q }
func (q *QueryBuilder) Offset(n int) *QueryBuilder { q.offset = &n; return q }

func (q *QueryBuilder) ToSQL() (string, []any) {
	var params []any
	paramIndex := 1

	var b strings.Builder
	fmt.Fprintf(&b, "SELECT %s FROM %s", strings.Join(q.selectCols, ", "), q.from)

	for _, j := range q.joins {
		fmt.Fprintf(&b, " %s JOIN %s ON %s", j.kind, j.table, j.condition)
	}

	for i, w := range q.wheres {
		prefix := "AND"
		if i == 0 {
			prefix = "WHERE"
		} else if w.or {
			prefix = "OR"
		}
		condition := replacePlaceholders(w.condition, &paramIndex)
		params = append(params, w.params...)
		fmt.Fprintf(&b, " %s %s", prefix, condition)
	}

	if len(q.orderBys) > 0 {
		parts := make([]string, len(q.orderBys))
		for i, o := range q.orderBys {
			parts[i] = o.column + " " + o.direction
		}
		fmt.Fprintf(&b, " ORDER BY %s", strings.Join(parts, ", "))
	}

	if q.limit != nil {
		fmt.Fprintf(&b, " LIMIT %d", *q.limit)
	}
	if q.offset != nil {
		fmt.Fprintf(&b, " OFFSET %d", *q.offset)
	}
	return b.String(), params
}

func (q *QueryBuilder) Execute(ctx context.Context, db *sql.DB) (*sql.Rows, error) {
	sqlStr, params := q.ToSQL()
	return db.QueryContext(ctx, sqlStr, params...)
}

// Usage
sqlStr, params := NewQueryBuilder().
	Select("users.id", "users.name", "orders.total").
	From("users").
	LeftJoin("orders", "orders.user_id = users.id").
	Where("users.active = ?", true).
	AndWhere("users.created_at > ?", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)).
	OrderBy("users.name", "ASC").
	Limit(10).
	Offset(20).
	ToSQL()
```

## Builder for HTTP Requests

```go
type HTTPRequestBuilder struct {
	method  string
	url     string
	headers map[string]string
	body    io.Reader
	timeout time.Duration
	retries int
	delay   time.Duration
}

func NewHTTPRequestBuilder() *HTTPRequestBuilder {
	return &HTTPRequestBuilder{
		method:  http.MethodGet,
		headers: make(map[string]string),
		timeout: 30 * time.Second,
	}
}

func (b *HTTPRequestBuilder) URL(url string) *HTTPRequestBuilder    { b.url = url; return b }
func (b *HTTPRequestBuilder) Method(m string) *HTTPRequestBuilder   { b.method = m; return b }
func (b *HTTPRequestBuilder) Get(url string) *HTTPRequestBuilder    { return b.Method(http.MethodGet).URL(url) }
func (b *HTTPRequestBuilder) Post(url string) *HTTPRequestBuilder   { return b.Method(http.MethodPost).URL(url) }
func (b *HTTPRequestBuilder) Put(url string) *HTTPRequestBuilder    { return b.Method(http.MethodPut).URL(url) }
func (b *HTTPRequestBuilder) Delete(url string) *HTTPRequestBuilder { return b.Method(http.MethodDelete).URL(url) }

func (b *HTTPRequestBuilder) Header(name, value string) *HTTPRequestBuilder {
	b.headers[name] = value
	return b
}

func (b *HTTPRequestBuilder) BearerToken(token string) *HTTPRequestBuilder {
	return b.Header("Authorization", "Bearer "+token)
}

func (b *HTTPRequestBuilder) ContentType(t string) *HTTPRequestBuilder {
	return b.Header("Content-Type", t)
}

func (b *HTTPRequestBuilder) JSON(data any) *HTTPRequestBuilder {
	buf, _ := json.Marshal(data)
	b.body = bytes.NewReader(buf)
	return b.ContentType("application/json")
}

func (b *HTTPRequestBuilder) Timeout(d time.Duration) *HTTPRequestBuilder { b.timeout = d; return b }

func (b *HTTPRequestBuilder) Retry(count int, delay time.Duration) *HTTPRequestBuilder {
	b.retries = count
	b.delay = delay
	return b
}

func (b *HTTPRequestBuilder) Send(ctx context.Context) (*http.Response, error) {
	if b.url == "" {
		return nil, errors.New("url is required")
	}
	req, err := http.NewRequestWithContext(ctx, b.method, b.url, b.body)
	if err != nil {
		return nil, err
	}
	for k, v := range b.headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: b.timeout}
	return client.Do(req) // retry loop omitted for brevity
}

// Usage
resp, err := NewHTTPRequestBuilder().
	Post("https://api.example.com/users").
	BearerToken(token).
	JSON(map[string]string{"name": "John", "email": "john@example.com"}).
	Timeout(5 * time.Second).
	Retry(3, time.Second).
	Send(ctx)
```

## Step Builder (Compile-Time Required Fields)

```go
// Enforce required fields by returning a different interface at each step.
type EmailStepFrom interface {
	From(address string) EmailStepSubject
}

type EmailStepSubject interface {
	Subject(subject string) EmailStepBody
}

type EmailStepBody interface {
	Body(content string) EmailStepComplete
}

type EmailStepComplete interface {
	CC(addresses ...string) EmailStepComplete
	BCC(addresses ...string) EmailStepComplete
	Priority(level string) EmailStepComplete
	Build() Email
}

type stepEmailBuilder struct {
	data EmailData
}

// StepEmail starts the chain; To() must be called first.
func StepEmail(to string) EmailStepFrom {
	b := &stepEmailBuilder{}
	b.data.To = to
	return b
}

func (b *stepEmailBuilder) From(address string) EmailStepSubject { b.data.From = address; return b }
func (b *stepEmailBuilder) Subject(s string) EmailStepBody       { b.data.Subject = s; return b }
func (b *stepEmailBuilder) Body(content string) EmailStepComplete { b.data.Body = content; return b }

func (b *stepEmailBuilder) CC(addresses ...string) EmailStepComplete  { b.data.CC = addresses; return b }
func (b *stepEmailBuilder) BCC(addresses ...string) EmailStepComplete { b.data.BCC = addresses; return b }
func (b *stepEmailBuilder) Priority(level string) EmailStepComplete   { b.data.Priority = level; return b }
func (b *stepEmailBuilder) Build() Email                              { return NewEmailFrom(b.data) }

// Usage — the type system forces to → from → subject → body order
email := StepEmail("user@example.com"). // must call this first
	From("noreply@co.com").             // then From()
	Subject("Hello").                   // then Subject()
	Body("Content").                    // then Body()
	Priority("high").                   // optional
	Build()
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Readability | Clear, fluent API |
| Flexibility | Optional parameters without many constructors |
| Validation | Centralized validation in Build() |
| Immutability | Can produce immutable values |
| Testability | Easy to create test fixtures |
