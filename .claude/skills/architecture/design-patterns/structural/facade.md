---
name: facade-pattern
description: "A single simplified entry point over a complex subsystem. Use when callers must currently orchestrate several types to do one thing. Contrast adapter.md, which makes an incompatible interface fit: a facade simplifies, an adapter converts."
phase: [design]
category: architecture/design-patterns/structural
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Facade Pattern

## Overview

The Facade pattern provides a unified interface to a set of interfaces
in a subsystem. It defines a higher-level interface that makes the
subsystem easier to use.

## Problem

```go
// ❌ Client must know and coordinate multiple subsystems
type OrderProcessor struct{}

func (p *OrderProcessor) ProcessOrder(ctx context.Context, orderData OrderData) error {
	// Client must know all subsystems
	inventory := NewInventoryService()
	payment := NewPaymentGateway()
	shipping := NewShippingService()
	notification := NewNotificationService()
	analytics := NewAnalyticsService()
	fraud := NewFraudDetectionService()

	// Client must coordinate them correctly
	if err := fraud.Check(ctx, orderData); err != nil {
		return err
	}
	if err := inventory.Reserve(ctx, orderData.Items); err != nil {
		return err
	}
	if err := payment.Charge(ctx, orderData.PaymentDetails); err != nil {
		return err
	}
	shipment, err := shipping.CreateShipment(ctx, orderData)
	if err != nil {
		return err
	}
	if err := notification.SendConfirmation(ctx, orderData.Email, shipment); err != nil {
		return err
	}
	return analytics.TrackOrder(ctx, orderData)

	// What if payment fails after inventory was reserved?
	// The client must handle every error case and rollback.
}
```

## Solution: Facade

```go
// ✅ Facade hides complexity behind a simple interface
type OrderFacade struct {
	inventory    InventoryService
	payment      PaymentGateway
	shipping     ShippingService
	notification NotificationService
	analytics    AnalyticsService
	fraud        FraudDetectionService
}

func (f *OrderFacade) PlaceOrder(ctx context.Context, orderData OrderData) (OrderResult, error) {
	if err := f.validateOrder(ctx, orderData); err != nil {
		f.handleFailure(ctx, orderData, err)
		return OrderResult{}, err
	}
	if err := f.processPayment(ctx, orderData); err != nil {
		f.handleFailure(ctx, orderData, err)
		return OrderResult{}, err
	}
	shipment, err := f.arrangeShipping(ctx, orderData)
	if err != nil {
		f.handleFailure(ctx, orderData, err)
		return OrderResult{}, err
	}
	if err := f.notifyCustomer(ctx, orderData, shipment); err != nil {
		f.handleFailure(ctx, orderData, err)
		return OrderResult{}, err
	}
	f.trackAnalytics(ctx, orderData)

	return OrderResult{Success: true, OrderID: orderData.ID, Shipment: shipment}, nil
}

func (f *OrderFacade) validateOrder(ctx context.Context, orderData OrderData) error {
	// Fraud check
	result, err := f.fraud.Check(ctx, orderData)
	if err != nil {
		return err
	}
	if result.Suspicious {
		return &FraudDetectedError{Reason: result.Reason}
	}
	// Inventory check
	for _, item := range orderData.Items {
		available, err := f.inventory.CheckStock(ctx, item.ProductID, item.Quantity)
		if err != nil {
			return err
		}
		if !available {
			return &OutOfStockError{ProductID: item.ProductID}
		}
	}
	return nil
}

func (f *OrderFacade) processPayment(ctx context.Context, orderData OrderData) error {
	// Reserve inventory first
	reservationID, err := f.inventory.Reserve(ctx, orderData.Items)
	if err != nil {
		return err
	}
	err = f.payment.ChargeOrder(ctx, ChargeParams{
		Amount:   orderData.Total,
		Currency: orderData.Currency,
		Method:   orderData.PaymentDetails,
	})
	if err != nil {
		// Rollback on payment failure
		f.inventory.Release(ctx, reservationID)
		return err
	}
	return nil
}

func (f *OrderFacade) arrangeShipping(ctx context.Context, orderData OrderData) (Shipment, error) {
	return f.shipping.CreateShipmentFor(ctx, ShipmentRequest{
		Items:   orderData.Items,
		Address: orderData.ShippingAddress,
		Method:  orderData.ShippingMethod,
	})
}

func (f *OrderFacade) notifyCustomer(ctx context.Context, orderData OrderData, shipment Shipment) error {
	return f.notification.SendOrderConfirmation(ctx, OrderConfirmation{
		Email:          orderData.Email,
		OrderID:        orderData.ID,
		TrackingNumber: shipment.TrackingNumber,
	})
}

func (f *OrderFacade) trackAnalytics(ctx context.Context, orderData OrderData) {
	f.analytics.Track(ctx, "order_placed", map[string]any{
		"orderId":   orderData.ID,
		"total":     orderData.Total,
		"itemCount": len(orderData.Items),
	})
}

func (f *OrderFacade) handleFailure(ctx context.Context, orderData OrderData, err error) {
	f.analytics.Track(ctx, "order_failed", map[string]any{
		"orderId": orderData.ID,
		"error":   err.Error(),
	})
}

// Client code is now simple
orderFacade := &OrderFacade{ /* ... dependencies ... */ }
result, err := orderFacade.PlaceOrder(ctx, orderData)
```

## Real-World Examples

### Email Service Facade

```go
// Facade simplifies email operations across several subsystems.
type EmailFacade struct {
	smtp          SMTPClient
	templates     TemplateEngine
	attachments   AttachmentProcessor
	validator     EmailValidator
	queue         EmailQueue
	bounceHandler BounceHandler
	appURL        string
}

func (f *EmailFacade) SendTemplatedEmail(ctx context.Context, opts TemplatedEmailOptions) (EmailResult, error) {
	// Validate
	if !f.validator.Validate(opts.To).Valid {
		return EmailResult{}, &InvalidEmailError{Address: opts.To}
	}
	// Check bounce status
	bounced, err := f.bounceHandler.IsBounced(ctx, opts.To)
	if err != nil {
		return EmailResult{}, err
	}
	if bounced {
		return EmailResult{}, &BouncedEmailError{Address: opts.To}
	}
	// Render template
	html, err := f.templates.Render(opts.Template, opts.Data)
	if err != nil {
		return EmailResult{}, err
	}
	// Process attachments
	var processed []ProcessedAttachment
	if len(opts.Attachments) > 0 {
		processed, err = f.attachments.Process(opts.Attachments)
		if err != nil {
			return EmailResult{}, err
		}
	}
	// Queue for sending
	from := opts.From
	if from == "" {
		from = f.defaultFrom()
	}
	priority := opts.Priority
	if priority == "" {
		priority = "normal"
	}
	emailID, err := f.queue.Add(ctx, QueuedEmail{
		To:          opts.To,
		From:        from,
		Subject:     opts.Subject,
		HTML:        html,
		Attachments: processed,
		Priority:    priority,
	})
	if err != nil {
		return EmailResult{}, err
	}
	return EmailResult{EmailID: emailID, Status: "queued"}, nil
}

func (f *EmailFacade) SendSimpleEmail(ctx context.Context, to, subject, body string) (EmailResult, error) {
	return f.SendTemplatedEmail(ctx, TemplatedEmailOptions{
		To:       to,
		Subject:  subject,
		Template: "simple",
		Data:     map[string]any{"body": body},
	})
}

func (f *EmailFacade) SendWelcomeEmail(ctx context.Context, user User) (EmailResult, error) {
	return f.SendTemplatedEmail(ctx, TemplatedEmailOptions{
		To:       user.Email,
		Subject:  "Welcome!",
		Template: "welcome",
		Data:     map[string]any{"name": user.Name, "loginUrl": f.loginURL()},
		Priority: "high",
	})
}

func (f *EmailFacade) SendPasswordResetEmail(ctx context.Context, user User, token string) (EmailResult, error) {
	return f.SendTemplatedEmail(ctx, TemplatedEmailOptions{
		To:       user.Email,
		Subject:  "Reset Your Password",
		Template: "password-reset",
		Data:     map[string]any{"name": user.Name, "resetUrl": f.resetURL(token)},
		Priority: "high",
	})
}

func (f *EmailFacade) defaultFrom() string { return "noreply@company.com" }
func (f *EmailFacade) loginURL() string    { return f.appURL + "/login" }
func (f *EmailFacade) resetURL(token string) string {
	return f.appURL + "/reset-password?token=" + token
}

// Usage — simple and clear
emailFacade := &EmailFacade{ /* ... */ }
emailFacade.SendWelcomeEmail(ctx, newUser)
emailFacade.SendPasswordResetEmail(ctx, user, resetToken)
```

### File Storage Facade

```go
// Facade for file operations over several cloud subsystems.
type StorageFacade struct {
	s3        S3Client
	cdn       CloudFrontManager
	images    ImageProcessor
	video     VideoTranscoder
	metadata  MetadataExtractor
	acl       AccessControlManager
}

func (f *StorageFacade) UploadFile(ctx context.Context, file []byte, opts UploadOptions) (UploadResult, error) {
	// Extract metadata
	meta, err := f.metadata.Extract(file, opts.MIMEType)
	if err != nil {
		return UploadResult{}, err
	}
	// Generate unique key
	key := f.generateKey(opts.Filename, meta)

	// Process based on type
	processed := file
	if isImage(opts.MIMEType) {
		processed, err = f.images.Optimize(file, opts.ImageOptions)
		if err != nil {
			return UploadResult{}, err
		}
	}
	// Upload to S3
	if err := f.s3.Upload(ctx, S3Object{Key: key, Body: processed, ContentType: opts.MIMEType, Metadata: meta}); err != nil {
		return UploadResult{}, err
	}
	// Set access control
	visibility := opts.Visibility
	if visibility == "" {
		visibility = "private"
	}
	if err := f.acl.SetPermissions(ctx, key, visibility); err != nil {
		return UploadResult{}, err
	}
	// Generate a URL
	var url string
	if visibility == "public" {
		url, err = f.cdn.URL(key)
	} else {
		expiry := opts.URLExpiry
		if expiry == 0 {
			expiry = time.Hour
		}
		url, err = f.s3.SignedURL(ctx, key, expiry)
	}
	if err != nil {
		return UploadResult{}, err
	}
	return UploadResult{Key: key, URL: url, Metadata: meta}, nil
}

func (f *StorageFacade) UploadImage(ctx context.Context, file []byte, opts ImageUploadOptions) (ImageUploadResult, error) {
	// Generate thumbnails
	thumbnails, err := f.images.GenerateThumbnails(file, []ThumbnailSpec{
		{Width: 100, Height: 100, Suffix: "thumb"},
		{Width: 400, Height: 400, Suffix: "medium"},
		{Width: 800, Height: 800, Suffix: "large"},
	})
	if err != nil {
		return ImageUploadResult{}, err
	}
	// Upload original + all thumbnails
	original, err := f.UploadFile(ctx, file, opts.UploadOptions)
	if err != nil {
		return ImageUploadResult{}, err
	}
	results := map[string]UploadResult{}
	for _, thumb := range thumbnails {
		o := opts.UploadOptions
		o.Filename = opts.Filename + "-" + thumb.Suffix
		r, err := f.UploadFile(ctx, thumb.Data, o)
		if err != nil {
			return ImageUploadResult{}, err
		}
		results[thumb.Suffix] = r
	}
	return ImageUploadResult{Original: original, Thumbnails: results}, nil
}

func (f *StorageFacade) UploadVideo(ctx context.Context, file []byte, opts VideoUploadOptions) (VideoUploadResult, error) {
	original, err := f.UploadFile(ctx, file, opts.UploadOptions)
	if err != nil {
		return VideoUploadResult{}, err
	}
	formats := opts.Formats
	if len(formats) == 0 {
		formats = []string{"720p", "480p", "360p"}
	}
	job, err := f.video.StartJob(ctx, TranscodeJob{SourceKey: original.Key, Formats: formats, Thumbnail: true})
	if err != nil {
		return VideoUploadResult{}, err
	}
	return VideoUploadResult{Original: original, TranscodingJobID: job.ID, Status: "processing"}, nil
}

func (f *StorageFacade) DeleteFile(ctx context.Context, key string) error {
	if err := f.s3.Delete(ctx, key); err != nil {
		return err
	}
	return f.cdn.Invalidate(ctx, key)
}

func (f *StorageFacade) generateKey(filename string, meta Metadata) string {
	sum := sha256.Sum256([]byte(filename)) // combine with a request-scoped nonce in real code
	hash := hex.EncodeToString(sum[:8])
	return fmt.Sprintf("uploads/%s/%s/%s", meta.Type, hash, filename)
}

func isImage(mimeType string) bool { return strings.HasPrefix(mimeType, "image/") }
```

### Authentication Facade

```go
type AuthFacade struct {
	users       UserRepository
	hasher      PasswordHasher
	tokens      TokenService
	sessions    SessionManager
	mfa         MFAService
	audit       AuditLogger
	rateLimiter RateLimiter
}

func (f *AuthFacade) Login(ctx context.Context, creds LoginCredentials) (LoginResult, error) {
	// Rate limiting
	if err := f.rateLimiter.CheckLimit(ctx, creds.Email); err != nil {
		return LoginResult{}, err
	}
	// Find user
	user, err := f.users.FindByEmail(ctx, creds.Email)
	if err != nil {
		return LoginResult{}, err
	}
	if user == nil {
		f.audit.Log(ctx, "login_failed", map[string]any{"email": creds.Email, "reason": "user_not_found"})
		return LoginResult{}, &AuthenticationError{Msg: "Invalid credentials"}
	}
	// Verify password
	if err := f.hasher.Verify(creds.Password, user.Password); err != nil {
		f.audit.Log(ctx, "login_failed", map[string]any{"userId": user.ID, "reason": "invalid_password"})
		return LoginResult{}, &AuthenticationError{Msg: "Invalid credentials"}
	}
	// Check MFA
	if user.MFAEnabled {
		if creds.MFACode == "" {
			tempToken, err := f.tokens.CreateTempToken(ctx, user.ID)
			if err != nil {
				return LoginResult{}, err
			}
			return LoginResult{RequiresMFA: true, TempToken: tempToken}, nil
		}
		if err := f.mfa.Verify(ctx, user.ID, creds.MFACode); err != nil {
			return LoginResult{}, &AuthenticationError{Msg: "Invalid MFA code"}
		}
	}
	// Create session and tokens
	session, err := f.sessions.Create(ctx, user.ID, creds.DeviceInfo)
	if err != nil {
		return LoginResult{}, err
	}
	tokens, err := f.tokens.CreateTokenPair(ctx, user.ID, session.ID)
	if err != nil {
		return LoginResult{}, err
	}
	f.audit.Log(ctx, "login_success", map[string]any{"userId": user.ID, "sessionId": session.ID})

	return LoginResult{
		User:         sanitizeUser(*user),
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
	}, nil
}

func (f *AuthFacade) Logout(ctx context.Context, accessToken string) error {
	payload, err := f.tokens.Verify(ctx, accessToken)
	if err != nil {
		return err
	}
	if err := f.sessions.Invalidate(ctx, payload.SessionID); err != nil {
		return err
	}
	if err := f.tokens.Blacklist(ctx, accessToken); err != nil {
		return err
	}
	f.audit.Log(ctx, "logout", map[string]any{"userId": payload.UserID})
	return nil
}

func (f *AuthFacade) RefreshTokens(ctx context.Context, refreshToken string) (TokenPair, error) {
	return f.tokens.Refresh(ctx, refreshToken)
}

// sanitizeUser strips sensitive fields before returning to callers.
func sanitizeUser(user User) SafeUser {
	return SafeUser{ID: user.ID, Email: user.Email, Name: user.Name}
}
```

## Facade vs Adapter

| Aspect | Facade | Adapter |
|--------|--------|---------|
| Purpose | Simplify a complex subsystem | Make incompatible interfaces work |
| Scope | Entire subsystem | Single type/interface |
| Direction | New simple interface | Convert an existing interface |
| Complexity | Reduces complexity | Maintains complexity |

## Benefits

| Benefit | Description |
|---------|-------------|
| Simplicity | Hides subsystem complexity |
| Decoupling | Clients don't depend on subsystems |
| Flexibility | Can change subsystems without affecting clients |
| Testability | Easy to fake the facade for testing |
