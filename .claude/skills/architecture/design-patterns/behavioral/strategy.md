---
name: strategy-pattern
description: "Interchangeable algorithms behind one interface, selected at runtime; in Go often just a function value or a small interface. Use when a switch over behavior variants keeps growing. Closely tied to the Open/Closed Principle in solid.md."
phase: [design]
category: architecture/design-patterns/behavioral
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Strategy Pattern

## Overview

The Strategy pattern defines a family of algorithms, encapsulates each one,
and makes them interchangeable. It lets the algorithm vary independently
from clients that use it. In Go, a strategy is an interface (or a function
type) whose implementations are swapped at runtime.

## Problem

```go
// ❌ Monolithic function with a growing switch
type PaymentProcessor struct{}

func (p *PaymentProcessor) Process(order Order, paymentType string) PaymentResult {
	switch paymentType {
	case "credit_card":
		// 50 lines of credit card logic: validation, API calls, error handling...
	case "paypal":
		// 50 lines of PayPal logic: OAuth, redirects, webhooks...
	case "bank_transfer":
		// 50 lines of bank transfer logic: account validation, SWIFT codes...
	case "crypto":
		// 50 lines of crypto logic: wallet addresses, blockchain verification...
	}
	// Adding a new payment type requires modifying this function
	return PaymentResult{}
}
```

## Solution: Strategy Pattern

```go
// ✅ Strategy interface
type PaymentStrategy interface {
	Process(ctx context.Context, order Order) (PaymentResult, error)
	Name() string
	Validate(order Order) ValidationResult
}

// Concrete strategies
type CreditCardStrategy struct {
	gateway CreditCardGateway
}

func (s CreditCardStrategy) Process(ctx context.Context, order Order) (PaymentResult, error) {
	result, err := s.gateway.Charge(ctx, ChargeInput{
		Amount:     order.Total,
		CardNumber: order.PaymentDetails.CardNumber,
		Expiry:     order.PaymentDetails.Expiry,
		CVV:        order.PaymentDetails.CVV,
	})
	if err != nil {
		return PaymentResult{}, err
	}
	return PaymentResult{
		Success:       result.Status == "approved",
		TransactionID: result.TransactionID,
		Message:       result.Message,
	}, nil
}

func (s CreditCardStrategy) Name() string { return "Credit Card" }

func (s CreditCardStrategy) Validate(order Order) ValidationResult {
	var errs []string
	if order.PaymentDetails.CardNumber == "" {
		errs = append(errs, "Card number is required")
	}
	if order.PaymentDetails.CVV == "" {
		errs = append(errs, "CVV is required")
	}
	return ValidationResult{Valid: len(errs) == 0, Errors: errs}
}

type PayPalStrategy struct {
	paypal PayPalClient
}

func (s PayPalStrategy) Process(ctx context.Context, order Order) (PaymentResult, error) {
	payment, err := s.paypal.CreatePayment(ctx, PayPalPayment{
		Amount:    order.Total,
		Currency:  order.Currency,
		ReturnURL: order.ReturnURL,
		CancelURL: order.CancelURL,
	})
	if err != nil {
		return PaymentResult{}, err
	}
	return PaymentResult{Success: true, TransactionID: payment.ID, RedirectURL: payment.ApprovalURL}, nil
}

func (s PayPalStrategy) Name() string                       { return "PayPal" }
func (s PayPalStrategy) Validate(order Order) ValidationResult { return ValidationResult{Valid: true} }

type CryptoStrategy struct {
	gateway CryptoGateway
}

func (s CryptoStrategy) Process(ctx context.Context, order Order) (PaymentResult, error) {
	currency := order.PaymentDetails.CryptoCurrency
	if currency == "" {
		currency = "BTC"
	}
	invoice, err := s.gateway.CreateInvoice(ctx, CryptoInvoice{Amount: order.Total, Currency: "USD", CryptoCurrency: currency})
	if err != nil {
		return PaymentResult{}, err
	}
	return PaymentResult{
		Success:       true,
		TransactionID: invoice.ID,
		WalletAddress: invoice.Address,
		Amount:        invoice.CryptoAmount,
	}, nil
}

func (s CryptoStrategy) Name() string                       { return "Cryptocurrency" }
func (s CryptoStrategy) Validate(order Order) ValidationResult { return ValidationResult{Valid: true} }

// Context
type PaymentProcessor struct {
	strategy PaymentStrategy
}

func NewPaymentProcessor(strategy PaymentStrategy) *PaymentProcessor {
	return &PaymentProcessor{strategy: strategy}
}

func (p *PaymentProcessor) SetStrategy(strategy PaymentStrategy) {
	p.strategy = strategy
}

func (p *PaymentProcessor) ProcessPayment(ctx context.Context, order Order) (PaymentResult, error) {
	if v := p.strategy.Validate(order); !v.Valid {
		return PaymentResult{Success: false, Errors: v.Errors}, nil
	}
	return p.strategy.Process(ctx, order)
}

// Usage
processor := NewPaymentProcessor(CreditCardStrategy{gateway: creditCardGateway})
result, _ := processor.ProcessPayment(ctx, order)

// Switch strategy at runtime
processor.SetStrategy(PayPalStrategy{paypal: paypalClient})
result2, _ := processor.ProcessPayment(ctx, anotherOrder)
```

## Strategy Factory

```go
// Factory that creates strategies based on configuration
type PaymentStrategyFactory struct {
	strategies map[string]func() PaymentStrategy
}

func NewPaymentStrategyFactory(cc CreditCardGateway, pp PayPalClient, crypto CryptoGateway) *PaymentStrategyFactory {
	f := &PaymentStrategyFactory{strategies: make(map[string]func() PaymentStrategy)}
	f.strategies["credit_card"] = func() PaymentStrategy { return CreditCardStrategy{gateway: cc} }
	f.strategies["paypal"] = func() PaymentStrategy { return PayPalStrategy{paypal: pp} }
	f.strategies["crypto"] = func() PaymentStrategy { return CryptoStrategy{gateway: crypto} }
	return f
}

func (f *PaymentStrategyFactory) Create(kind string) (PaymentStrategy, error) {
	build, ok := f.strategies[kind]
	if !ok {
		return nil, fmt.Errorf("unknown payment type: %s", kind)
	}
	return build(), nil
}

func (f *PaymentStrategyFactory) AvailableTypes() []string {
	types := make([]string, 0, len(f.strategies))
	for k := range f.strategies {
		types = append(types, k)
	}
	return types
}

// Usage
factory := NewPaymentStrategyFactory(creditCard, paypal, crypto)
strategy, _ := factory.Create(order.PaymentType)
processor := NewPaymentProcessor(strategy)
```

## Real-World Examples

### Compression Strategy

```go
type CompressionStrategy interface {
	Compress(data []byte) ([]byte, error)
	Decompress(data []byte) ([]byte, error)
	Extension() string
}

type GzipStrategy struct{}

func (GzipStrategy) Compress(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	return buf.Bytes(), w.Close()
}

func (GzipStrategy) Decompress(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func (GzipStrategy) Extension() string { return ".gz" }

type NoCompressionStrategy struct{}

func (NoCompressionStrategy) Compress(data []byte) ([]byte, error)   { return data, nil }
func (NoCompressionStrategy) Decompress(data []byte) ([]byte, error) { return data, nil }
func (NoCompressionStrategy) Extension() string                      { return "" }

type FileArchiver struct {
	compression CompressionStrategy
}

func (a *FileArchiver) Archive(files []File, outputPath string) error {
	combined, err := a.combineFiles(files)
	if err != nil {
		return err
	}
	compressed, err := a.compression.Compress(combined)
	if err != nil {
		return err
	}
	return os.WriteFile(outputPath+a.compression.Extension(), compressed, 0o644)
}

func (a *FileArchiver) combineFiles(files []File) ([]byte, error) {
	var buf bytes.Buffer
	for _, f := range files {
		data, err := f.Read()
		if err != nil {
			return nil, err
		}
		buf.Write(data)
	}
	return buf.Bytes(), nil
}
```

### Sorting Strategy

```go
// A strategy can simply be a function type — often the most idiomatic form in Go.
type SortStrategy[T any] func(items []T, less func(a, b T) bool) []T

func QuickSort[T any](items []T, less func(a, b T) bool) []T {
	if len(items) <= 1 {
		return items
	}
	pivot := items[len(items)/2]
	var left, middle, right []T
	for _, item := range items {
		switch {
		case less(item, pivot):
			left = append(left, item)
		case less(pivot, item):
			right = append(right, item)
		default:
			middle = append(middle, item)
		}
	}
	return append(append(QuickSort(left, less), middle...), QuickSort(right, less)...)
}

func MergeSort[T any](items []T, less func(a, b T) bool) []T {
	if len(items) <= 1 {
		return items
	}
	mid := len(items) / 2
	left := MergeSort(items[:mid], less)
	right := MergeSort(items[mid:], less)
	return merge(left, right, less)
}

func merge[T any](left, right []T, less func(a, b T) bool) []T {
	result := make([]T, 0, len(left)+len(right))
	i, j := 0, 0
	for i < len(left) && j < len(right) {
		if !less(right[j], left[i]) {
			result = append(result, left[i])
			i++
		} else {
			result = append(result, right[j])
			j++
		}
	}
	result = append(result, left[i:]...)
	return append(result, right[j:]...)
}

// Adaptive selection: pick the algorithm based on input size.
func AdaptiveSort[T any](items []T, less func(a, b T) bool) []T {
	const threshold = 1000
	if len(items) < threshold {
		return QuickSort(items, less)
	}
	return MergeSort(items, less)
}
```

### Pricing Strategy

```go
type PricingStrategy interface {
	CalculatePrice(basePrice float64, customer Customer) float64
	Description() string
}

type RegularPricingStrategy struct{}

func (RegularPricingStrategy) CalculatePrice(base float64, _ Customer) float64 { return base }
func (RegularPricingStrategy) Description() string                             { return "Regular pricing" }

type VIPPricingStrategy struct {
	DiscountPercent float64
}

func (s VIPPricingStrategy) CalculatePrice(base float64, _ Customer) float64 {
	return base * (1 - s.DiscountPercent/100)
}
func (s VIPPricingStrategy) Description() string {
	return fmt.Sprintf("VIP pricing (%.0f%% discount)", s.DiscountPercent)
}

type SeasonalPricingStrategy struct {
	Multiplier float64
	Season     string
}

func (s SeasonalPricingStrategy) CalculatePrice(base float64, _ Customer) float64 {
	return base * s.Multiplier
}
func (s SeasonalPricingStrategy) Description() string {
	return fmt.Sprintf("%s pricing (%.2fx)", s.Season, s.Multiplier)
}

type BulkTier struct {
	MinQuantity int
	Discount    float64
}

type BulkPricingStrategy struct {
	Tiers []BulkTier
}

func (s BulkPricingStrategy) CalculatePrice(base float64, customer Customer) float64 {
	tiers := slices.Clone(s.Tiers)
	sort.Slice(tiers, func(i, j int) bool { return tiers[i].MinQuantity > tiers[j].MinQuantity })
	for _, t := range tiers {
		if customer.CurrentOrderQuantity >= t.MinQuantity {
			return base * (1 - t.Discount/100)
		}
	}
	return base
}
func (s BulkPricingStrategy) Description() string { return "Bulk pricing" }

// Context with strategy selection
type PricingEngine struct {
	strategies      map[string]PricingStrategy
	defaultStrategy PricingStrategy
	now             func() time.Time
}

func NewPricingEngine(now func() time.Time) *PricingEngine {
	return &PricingEngine{
		defaultStrategy: RegularPricingStrategy{},
		now:             now,
		strategies: map[string]PricingStrategy{
			"regular": RegularPricingStrategy{},
			"vip":     VIPPricingStrategy{DiscountPercent: 20},
			"holiday": SeasonalPricingStrategy{Multiplier: 1.25, Season: "Holiday"},
			"bulk": BulkPricingStrategy{Tiers: []BulkTier{
				{MinQuantity: 100, Discount: 15},
				{MinQuantity: 50, Discount: 10},
				{MinQuantity: 20, Discount: 5},
			}},
		},
	}
}

func (e *PricingEngine) CalculatePrice(base float64, customer Customer) PriceResult {
	key := e.selectStrategy(customer)
	strategy, ok := e.strategies[key]
	if !ok {
		strategy = e.defaultStrategy
	}
	final := strategy.CalculatePrice(base, customer)
	return PriceResult{
		BasePrice:   base,
		FinalPrice:  final,
		Strategy:    key,
		Description: strategy.Description(),
		Savings:     base - final,
	}
}

func (e *PricingEngine) selectStrategy(customer Customer) string {
	switch {
	case customer.IsVIP:
		return "vip"
	case customer.CurrentOrderQuantity >= 20:
		return "bulk"
	case e.isHolidaySeason():
		return "holiday"
	default:
		return "regular"
	}
}

func (e *PricingEngine) isHolidaySeason() bool {
	month := e.now().Month()
	return month == time.December || month == time.January
}
```

## Benefits

| Benefit | Description |
|---------|-------------|
| Open/Closed | Add new strategies without modifying the context |
| Single Responsibility | Each strategy handles one algorithm |
| Runtime Flexibility | Switch algorithms at runtime |
| Testability | Strategies can be tested independently |
| Eliminates Conditionals | No switch/if-else for algorithm selection |

## When to Use

- Multiple algorithms for a task
- Need to switch algorithms at runtime
- A type has multiple conditional behaviors
- Algorithm implementations should be independent
