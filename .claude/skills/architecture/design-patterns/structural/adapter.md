---
name: adapter-pattern
description: "Converting one interface into another so incompatible types can work together; object adapters and anti-corruption layers. Use when integrating a third-party or legacy API whose shape you do not control. For a simplifying front over many subsystems instead, see facade.md."
phase: [design]
category: architecture/design-patterns/structural
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Adapter Pattern

## Overview

The Adapter pattern converts the interface of a type into another
interface that clients expect. It allows types with incompatible
interfaces to work together. In Go, an adapter is a struct that wraps
the adaptee and satisfies the target interface.

## Problem

```go
// Existing interface your code expects
type PaymentGateway interface {
	Charge(ctx context.Context, amount float64, currency string) (PaymentResult, error)
	Refund(ctx context.Context, transactionID string) (RefundResult, error)
}

// Third-party SDK with a different interface
type StripeSDK struct{}

func (s *StripeSDK) CreatePaymentIntent(ctx context.Context, params StripeIntentParams) (StripePaymentIntent, error) {
	/* ... */
	return StripePaymentIntent{}, nil
}

func (s *StripeSDK) CreateRefund(ctx context.Context, params StripeRefundParams) (StripeRefund, error) {
	/* ... */
	return StripeRefund{}, nil
}

// Problem: *StripeSDK does not satisfy PaymentGateway.
// var gateway PaymentGateway = &StripeSDK{} // ❌ compile error
```

## Solution: Adapter

```go
// ✅ Adapter wraps the Stripe SDK and satisfies PaymentGateway
type StripeAdapter struct {
	stripe *StripeSDK
}

func NewStripeAdapter(stripe *StripeSDK) *StripeAdapter {
	return &StripeAdapter{stripe: stripe}
}

func (a *StripeAdapter) Charge(ctx context.Context, amount float64, currency string) (PaymentResult, error) {
	intent, err := a.stripe.CreatePaymentIntent(ctx, StripeIntentParams{
		Amount:             int64(math.Round(amount * 100)), // convert to cents
		Currency:           strings.ToLower(currency),
		PaymentMethodTypes: []string{"card"},
	})
	if err != nil {
		return PaymentResult{}, err
	}
	return PaymentResult{
		Success:       intent.Status == "succeeded",
		TransactionID: intent.ID,
		Amount:        float64(intent.Amount) / 100,
		Currency:      strings.ToUpper(intent.Currency),
	}, nil
}

func (a *StripeAdapter) Refund(ctx context.Context, transactionID string) (RefundResult, error) {
	refund, err := a.stripe.CreateRefund(ctx, StripeRefundParams{PaymentIntent: transactionID})
	if err != nil {
		return RefundResult{}, err
	}
	return RefundResult{
		Success:  refund.Status == "succeeded",
		RefundID: refund.ID,
		Amount:   float64(refund.Amount) / 100,
	}, nil
}

// Now usable as a PaymentGateway
var gateway PaymentGateway = NewStripeAdapter(&StripeSDK{})
_, _ = gateway.Charge(ctx, 99.99, "USD")
```

## Object Adapter via Composition

```go
// Go has no inheritance, so adapters use composition: the adapter HAS-A adaptee.
type PayPalAdapter struct {
	paypal *PayPalSDK
}

func (a *PayPalAdapter) Charge(ctx context.Context, amount float64, currency string) (PaymentResult, error) {
	order, err := a.paypal.CreateOrder(ctx, PayPalOrder{
		Intent: "CAPTURE",
		PurchaseUnits: []PayPalUnit{
			{Amount: PayPalAmount{Value: fmt.Sprintf("%.2f", amount), CurrencyCode: currency}},
		},
	})
	if err != nil {
		return PaymentResult{}, err
	}
	return a.toPaymentResult(order), nil
}

// Embedding can expose the adaptee's methods automatically when that's desired:
//
//   type PayPalAdapter struct {
//       *PayPalSDK // promoted methods, plus the adapter's own Charge/Refund
//   }
```

## Real-World Examples

### Database Adapter

```go
// Common interface for database operations
type Database interface {
	Connect(ctx context.Context) error
	Query(ctx context.Context, sql string, params ...any) (*sql.Rows, error)
	Execute(ctx context.Context, sql string, params ...any) error
	Disconnect() error
}

// PostgreSQL adapter
type PostgreSQLAdapter struct {
	db  *sql.DB
	dsn string
}

func NewPostgreSQLAdapter(dsn string) *PostgreSQLAdapter {
	return &PostgreSQLAdapter{dsn: dsn}
}

func (a *PostgreSQLAdapter) Connect(ctx context.Context) error {
	db, err := sql.Open("pgx", a.dsn)
	if err != nil {
		return err
	}
	a.db = db
	return a.db.PingContext(ctx)
}

func (a *PostgreSQLAdapter) Query(ctx context.Context, sql string, params ...any) (*sql.Rows, error) {
	return a.db.QueryContext(ctx, sql, params...)
}

func (a *PostgreSQLAdapter) Execute(ctx context.Context, sql string, params ...any) error {
	_, err := a.db.ExecContext(ctx, sql, params...)
	return err
}

func (a *PostgreSQLAdapter) Disconnect() error { return a.db.Close() }

// MySQL adapter
type MySQLAdapter struct {
	db  *sql.DB
	dsn string
}

func NewMySQLAdapter(dsn string) *MySQLAdapter {
	return &MySQLAdapter{dsn: dsn}
}

func (a *MySQLAdapter) Connect(ctx context.Context) error {
	db, err := sql.Open("mysql", a.dsn)
	if err != nil {
		return err
	}
	a.db = db
	return nil // MySQL driver connects lazily
}

func (a *MySQLAdapter) Query(ctx context.Context, sql string, params ...any) (*sql.Rows, error) {
	return a.db.QueryContext(ctx, sql, params...)
}

func (a *MySQLAdapter) Execute(ctx context.Context, sql string, params ...any) error {
	_, err := a.db.ExecContext(ctx, sql, params...)
	return err
}

func (a *MySQLAdapter) Disconnect() error { return a.db.Close() }

// Application code works with any database
type UserRepository struct {
	db Database
}

func (r *UserRepository) FindByID(ctx context.Context, id string) (*User, error) {
	rows, err := r.db.Query(ctx, "SELECT * FROM users WHERE id = $1", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil
	}
	var u User
	if err := rows.Scan(&u.ID, &u.Email, &u.Name); err != nil {
		return nil, err
	}
	return &u, nil
}
```

### Logger Adapter

```go
// Application logging interface
type Logger interface {
	Debug(message string, fields map[string]any)
	Info(message string, fields map[string]any)
	Warn(message string, fields map[string]any)
	Error(message string, err error, fields map[string]any)
}

// zap adapter
type ZapAdapter struct {
	logger *zap.Logger
}

func NewZapAdapter(logger *zap.Logger) *ZapAdapter {
	return &ZapAdapter{logger: logger}
}

func (a *ZapAdapter) Debug(message string, fields map[string]any) {
	a.logger.Debug(message, toZapFields(fields)...)
}

func (a *ZapAdapter) Info(message string, fields map[string]any) {
	a.logger.Info(message, toZapFields(fields)...)
}

func (a *ZapAdapter) Warn(message string, fields map[string]any) {
	a.logger.Warn(message, toZapFields(fields)...)
}

func (a *ZapAdapter) Error(message string, err error, fields map[string]any) {
	a.logger.Error(message, append(toZapFields(fields), zap.Error(err))...)
}

// slog adapter (standard library, Go 1.21+)
type SlogAdapter struct {
	logger *slog.Logger
}

func NewSlogAdapter(logger *slog.Logger) *SlogAdapter {
	return &SlogAdapter{logger: logger}
}

func (a *SlogAdapter) Debug(message string, fields map[string]any) {
	a.logger.Debug(message, toAttrs(fields)...)
}

func (a *SlogAdapter) Info(message string, fields map[string]any) {
	a.logger.Info(message, toAttrs(fields)...)
}

func (a *SlogAdapter) Warn(message string, fields map[string]any) {
	a.logger.Warn(message, toAttrs(fields)...)
}

func (a *SlogAdapter) Error(message string, err error, fields map[string]any) {
	a.logger.Error(message, append(toAttrs(fields), slog.Any("error", err))...)
}
```

### External API Adapter

```go
// Internal weather interface
type WeatherService interface {
	GetCurrentWeather(ctx context.Context, city string) (Weather, error)
	GetForecast(ctx context.Context, city string, days int) ([]Forecast, error)
}

type Weather struct {
	Temperature float64 // Celsius
	Humidity    int     // Percentage
	Description string
	WindSpeed   float64 // km/h
}

// OpenWeatherMap adapter
type OpenWeatherMapAdapter struct {
	apiKey string
	http   HTTPClient
}

func (a *OpenWeatherMapAdapter) GetCurrentWeather(ctx context.Context, city string) (Weather, error) {
	var resp owmCurrentResponse
	err := a.http.GetJSON(ctx, "https://api.openweathermap.org/data/2.5/weather",
		map[string]string{"q": city, "appid": a.apiKey, "units": "metric"}, &resp)
	if err != nil {
		return Weather{}, err
	}
	// Transform external format to internal format
	return Weather{
		Temperature: resp.Main.Temp,
		Humidity:    resp.Main.Humidity,
		Description: resp.Weather[0].Description,
		WindSpeed:   resp.Wind.Speed * 3.6, // m/s to km/h
	}, nil
}

func (a *OpenWeatherMapAdapter) GetForecast(ctx context.Context, city string, days int) ([]Forecast, error) {
	var resp owmForecastResponse
	err := a.http.GetJSON(ctx, "https://api.openweathermap.org/data/2.5/forecast",
		map[string]string{"q": city, "appid": a.apiKey, "units": "metric", "cnt": strconv.Itoa(days * 8)}, &resp)
	if err != nil {
		return nil, err
	}
	return a.transformForecast(resp.List), nil
}

func (a *OpenWeatherMapAdapter) transformForecast(items []owmForecastItem) []Forecast {
	out := make([]Forecast, len(items))
	for i, item := range items {
		out[i] = Forecast{
			Date:        time.Unix(item.DT, 0),
			Temperature: item.Main.Temp,
			Description: item.Weather[0].Description,
		}
	}
	return out
}

// WeatherAPI.com adapter (different API, same interface)
type WeatherAPIAdapter struct {
	apiKey string
	http   HTTPClient
}

func (a *WeatherAPIAdapter) GetCurrentWeather(ctx context.Context, city string) (Weather, error) {
	var resp weatherAPIResponse
	err := a.http.GetJSON(ctx, "https://api.weatherapi.com/v1/current.json",
		map[string]string{"key": a.apiKey, "q": city}, &resp)
	if err != nil {
		return Weather{}, err
	}
	return Weather{
		Temperature: resp.Current.TempC,
		Humidity:    resp.Current.Humidity,
		Description: resp.Current.Condition.Text,
		WindSpeed:   resp.Current.WindKph,
	}, nil
}

func (a *WeatherAPIAdapter) GetForecast(ctx context.Context, city string, days int) ([]Forecast, error) {
	// Implementation for WeatherAPI.com
	return nil, nil
}
```

## Anti-Corruption Layer

```go
// In DDD, adapters form the Anti-Corruption Layer between bounded contexts.
type InventoryAntiCorruptionLayer struct {
	legacy LegacyInventoryAPI
}

func (l *InventoryAntiCorruptionLayer) CheckStock(ctx context.Context, productID string) (StockStatus, error) {
	// Call the legacy system
	resp, err := l.legacy.GetItemAvailability(ctx, l.toLegacyProductCode(productID))
	if err != nil {
		return StockStatus{}, err
	}
	// Translate to our domain model
	return StockStatus{
		ProductID:         productID,
		Available:         resp.QtyAvailable > 0,
		Quantity:          resp.QtyAvailable,
		WarehouseLocation: l.mapWarehouse(resp.WhseID),
	}, nil
}

func (l *InventoryAntiCorruptionLayer) toLegacyProductCode(productID string) string {
	return "PROD-" + strings.ToUpper(productID)
}

func (l *InventoryAntiCorruptionLayer) mapWarehouse(legacyID string) string {
	warehouseMap := map[string]string{
		"WH001": "warehouse-east",
		"WH002": "warehouse-west",
		"WH003": "warehouse-central",
	}
	if name, ok := warehouseMap[legacyID]; ok {
		return name
	}
	return "unknown"
}
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Compatibility | Makes incompatible interfaces work together |
| Reusability | Reuse existing code without modification |
| Single Responsibility | Conversion logic isolated in the adapter |
| Flexibility | Easy to switch implementations |

## When to Use

- Integrating third-party libraries
- Working with legacy systems
- Creating unified interfaces for multiple services
- Building anti-corruption layers in DDD
