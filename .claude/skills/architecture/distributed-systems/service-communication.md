---
name: service-communication
description: "How services talk: REST, gRPC, message queues, events, service discovery, API gateways, with a comparison table. Use when choosing an inter-service communication style. Pairs with resilience-patterns.md for the failure handling around each call."
phase: [design]
category: architecture/distributed-systems
applies_to: all
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
---

# Service Communication Patterns

## Overview

Service communication defines how services interact in distributed systems.
Choosing the right communication pattern impacts reliability, performance,
and system complexity.

## Communication Styles

### Synchronous vs Asynchronous

```
┌─────────────────────────────────────────────────────────────┐
│                    SYNCHRONOUS                               │
│  ┌────────┐    Request    ┌────────┐                        │
│  │Service │ ────────────► │Service │                        │
│  │   A    │ ◄──────────── │   B    │                        │
│  └────────┘    Response   └────────┘                        │
│         Caller blocks until response                        │
└─────────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────────┐
│                   ASYNCHRONOUS                               │
│  ┌────────┐    Message    ┌────────┐    Message  ┌────────┐ │
│  │Service │ ────────────► │ Queue  │ ──────────► │Service │ │
│  │   A    │               │        │             │   B    │ │
│  └────────┘               └────────┘             └────────┘ │
│         Caller continues immediately                        │
└─────────────────────────────────────────────────────────────┘
```

## REST API Communication

```go
// REST client with retry and circuit breaker
type HTTPClientConfig struct {
	BaseURL        string
	Timeout        time.Duration
	Retries        int
	CircuitBreaker CircuitBreakerConfig
}

type ServiceClient struct {
	config  HTTPClientConfig
	http    *http.Client
	breaker *CircuitBreaker
}

func NewServiceClient(config HTTPClientConfig) *ServiceClient {
	return &ServiceClient{
		config:  config,
		http:    &http.Client{Timeout: config.Timeout},
		breaker: NewCircuitBreaker(config.CircuitBreaker),
	}
}

func Get[T any](ctx context.Context, c *ServiceClient, path string) (T, error) {
	var out T
	err := c.breaker.Execute(func() error {
		return c.withRetry(ctx, func() error {
			return c.doJSON(ctx, http.MethodGet, path, nil, &out)
		})
	})
	return out, err
}

func Post[T, R any](ctx context.Context, c *ServiceClient, path string, data T) (R, error) {
	var out R
	err := c.breaker.Execute(func() error {
		return c.withRetry(ctx, func() error {
			return c.doJSON(ctx, http.MethodPost, path, data, &out)
		})
	})
	return out, err
}

func (c *ServiceClient) withRetry(ctx context.Context, fn func() error) error {
	var lastErr error
	for attempt := 0; attempt < c.config.Retries; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err
		if !isRetryable(err) {
			return err
		}
		select {
		case <-time.After(backoff(attempt)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return lastErr
}

func isRetryable(err error) bool {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.Status {
		case 408, 429, 500, 502, 503, 504:
			return true
		}
	}
	return false
}

func backoff(attempt int) time.Duration {
	d := time.Duration(math.Pow(2, float64(attempt))) * time.Second
	return min(d, 30*time.Second)
}

// Usage
userService := NewServiceClient(HTTPClientConfig{
	BaseURL: "http://user-service:3000",
	Timeout: 5 * time.Second,
	Retries: 3,
	CircuitBreaker: CircuitBreakerConfig{FailureThreshold: 5, Timeout: 30 * time.Second},
})

user, err := Get[User](ctx, userService, "/users/"+userID)
```

## gRPC Communication

```protobuf
// user.proto
syntax = "proto3";

service UserService {
  rpc GetUser(GetUserRequest) returns (User);
  rpc CreateUser(CreateUserRequest) returns (User);
  rpc ListUsers(ListUsersRequest) returns (stream User); // server streaming
  rpc UpdateUsers(stream UpdateUserRequest) returns (UpdateResult); // client streaming
}

message User {
  string id = 1;
  string email = 2;
  string name = 3;
}
```

```go
// gRPC server — implements the generated userpb.UserServiceServer.
type UserServiceServer struct {
	userpb.UnimplementedUserServiceServer
	users UserRepository
}

func (s *UserServiceServer) GetUser(ctx context.Context, req *userpb.GetUserRequest) (*userpb.User, error) {
	user, err := s.users.FindByID(ctx, req.GetId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if user == nil {
		return nil, status.Errorf(codes.NotFound, "user %s not found", req.GetId())
	}
	return &userpb.User{Id: user.ID, Email: user.Email, Name: user.Name}, nil
}

// Server streaming
func (s *UserServiceServer) ListUsers(req *userpb.ListUsersRequest, stream userpb.UserService_ListUsersServer) error {
	users, err := s.users.FindByCriteria(stream.Context(), req.GetCriteria())
	if err != nil {
		return status.Errorf(codes.Internal, "%v", err)
	}
	for _, user := range users {
		if err := stream.Send(&userpb.User{Id: user.ID, Email: user.Email, Name: user.Name}); err != nil {
			return err
		}
	}
	return nil
}

func serve() error {
	lis, err := net.Listen("tcp", "0.0.0.0:50051")
	if err != nil {
		return err
	}
	server := grpc.NewServer()
	userpb.RegisterUserServiceServer(server, &UserServiceServer{users: repo})
	return server.Serve(lis)
}

// gRPC client
type GRPCUserClient struct {
	client userpb.UserServiceClient
}

func NewGRPCUserClient(address string) (*GRPCUserClient, error) {
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &GRPCUserClient{client: userpb.NewUserServiceClient(conn)}, nil
}

func (c *GRPCUserClient) GetUser(ctx context.Context, userID string) (*userpb.User, error) {
	return c.client.GetUser(ctx, &userpb.GetUserRequest{Id: userID})
}

// Stream handling — the client ranges over the stream.
func (c *GRPCUserClient) ListUsers(ctx context.Context, criteria string) ([]*userpb.User, error) {
	stream, err := c.client.ListUsers(ctx, &userpb.ListUsersRequest{Criteria: criteria})
	if err != nil {
		return nil, err
	}
	var users []*userpb.User
	for {
		user, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, nil
}
```

## Message Queue Communication

```go
// Message broker abstraction
type MessageBroker interface {
	Publish(ctx context.Context, topic string, message Message) error
	Subscribe(ctx context.Context, topic string, handler MessageHandler) error
	Unsubscribe(topic string) error
}

type MessageHandler func(ctx context.Context, message Message) error

type Message struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Payload  json.RawMessage `json:"payload"`
	Metadata MessageMetadata `json:"metadata"`
}

type MessageMetadata struct {
	CorrelationID string    `json:"correlationId"`
	Timestamp     time.Time `json:"timestamp"`
	Source        string    `json:"source"`
	Version       string    `json:"version"`
}

// RabbitMQ implementation
type RabbitMQBroker struct {
	conn *amqp.Connection
	ch   *amqp.Channel
}

func (b *RabbitMQBroker) Publish(ctx context.Context, topic string, message Message) error {
	if err := b.ch.ExchangeDeclare(topic, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return b.ch.PublishWithContext(ctx, topic, message.Type, false, false, amqp.Publishing{
		DeliveryMode:  amqp.Persistent,
		MessageId:     message.ID,
		CorrelationId: message.Metadata.CorrelationID,
		Timestamp:     message.Metadata.Timestamp,
		ContentType:   "application/json",
		Body:          body,
		Headers:       amqp.Table{"source": message.Metadata.Source, "version": message.Metadata.Version},
	})
}

func (b *RabbitMQBroker) Subscribe(ctx context.Context, topic string, handler MessageHandler) error {
	if err := b.ch.ExchangeDeclare(topic, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	queue, err := b.ch.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		return err
	}
	if err := b.ch.QueueBind(queue.Name, "#", topic, false, nil); err != nil {
		return err
	}
	deliveries, err := b.ch.Consume(queue.Name, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	go func() {
		for msg := range deliveries {
			var message Message
			if err := json.Unmarshal(msg.Body, &message); err != nil {
				msg.Nack(false, false) // dead-letter malformed messages
				continue
			}
			if err := handler(ctx, message); err != nil {
				msg.Nack(false, false) // dead-letter failed messages
				continue
			}
			msg.Ack(false)
		}
	}()
	return nil
}

// Kafka implementation (segmentio/kafka-go)
type KafkaBroker struct {
	writer *kafka.Writer
	reader *kafka.Reader
}

func (b *KafkaBroker) Publish(ctx context.Context, topic string, message Message) error {
	value, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return b.writer.WriteMessages(ctx, kafka.Message{
		Topic: topic,
		Key:   []byte(message.Metadata.CorrelationID),
		Value: value,
		Headers: []kafka.Header{
			{Key: "message-type", Value: []byte(message.Type)},
			{Key: "source", Value: []byte(message.Metadata.Source)},
			{Key: "version", Value: []byte(message.Metadata.Version)},
		},
	})
}

func (b *KafkaBroker) Subscribe(ctx context.Context, topic string, handler MessageHandler) error {
	go func() {
		for {
			msg, err := b.reader.ReadMessage(ctx)
			if err != nil {
				return // context cancelled or reader closed
			}
			var message Message
			if err := json.Unmarshal(msg.Value, &message); err == nil {
				_ = handler(ctx, message)
			}
		}
	}()
	return nil
}

// Usage
broker := &RabbitMQBroker{ /* connected */ }

// Publisher
payload, _ := json.Marshal(map[string]any{"orderId": "123", "customerId": "456", "total": 99.99})
broker.Publish(ctx, "orders", Message{
	ID:      uuid.NewString(),
	Type:    "order.created",
	Payload: payload,
	Metadata: MessageMetadata{
		CorrelationID: uuid.NewString(),
		Timestamp:     time.Now(),
		Source:        "order-service",
		Version:       "1.0",
	},
})

// Subscriber
broker.Subscribe(ctx, "orders", func(ctx context.Context, message Message) error {
	if message.Type == "order.created" {
		return inventoryService.ReserveItems(ctx, message.Payload)
	}
	return nil
})
```

## Event-Driven Communication

```go
// Domain events
type DomainEvent interface {
	EventType() string
	EventID() string
	OccurredOn() time.Time
}

type OrderPlacedEvent struct {
	ID         string
	OrderID    string
	CustomerID string
	Items      []OrderItem
	Total      int64
	occurredOn time.Time
}

func (OrderPlacedEvent) EventType() string       { return "order.placed" }
func (e OrderPlacedEvent) EventID() string        { return e.ID }
func (e OrderPlacedEvent) OccurredOn() time.Time  { return e.occurredOn }

// Event bus over a message broker
type EventBus interface {
	Publish(ctx context.Context, event DomainEvent) error
	Subscribe(eventType string, handler func(ctx context.Context, event DomainEvent) error)
}

type DistributedEventBus struct {
	broker      MessageBroker
	serviceName string
}

func (b *DistributedEventBus) Publish(ctx context.Context, event DomainEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return b.broker.Publish(ctx, "domain-events", Message{
		ID:      event.EventID(),
		Type:    event.EventType(),
		Payload: payload,
		Metadata: MessageMetadata{
			CorrelationID: event.EventID(),
			Timestamp:     event.OccurredOn(),
			Source:        b.serviceName,
			Version:       "1.0",
		},
	})
}

// Event handlers in different services
// Inventory service
eventBus.Subscribe("order.placed", func(ctx context.Context, event DomainEvent) error {
	e := event.(OrderPlacedEvent)
	return inventoryService.ReserveItems(ctx, e.Items)
})

// Notification service
eventBus.Subscribe("order.placed", func(ctx context.Context, event DomainEvent) error {
	e := event.(OrderPlacedEvent)
	return notificationService.SendOrderConfirmation(ctx, e.CustomerID, e.OrderID)
})

// Analytics service
eventBus.Subscribe("order.placed", func(ctx context.Context, event DomainEvent) error {
	return analyticsService.TrackOrder(ctx, event.(OrderPlacedEvent))
})
```

## Service Discovery

```go
// Service registry interface
type ServiceRegistry interface {
	Register(ctx context.Context, service ServiceInstance) error
	Deregister(ctx context.Context, serviceID string) error
	Discover(ctx context.Context, serviceName string) ([]ServiceInstance, error)
	Watch(serviceName string, callback func([]ServiceInstance))
}

type ServiceInstance struct {
	ID             string
	Name           string
	Host           string
	Port           int
	Metadata       map[string]string
	HealthCheckURL string
}

// Consul implementation
type ConsulServiceRegistry struct {
	consul *consulapi.Client
}

func (r *ConsulServiceRegistry) Register(ctx context.Context, service ServiceInstance) error {
	return r.consul.Agent().ServiceRegister(&consulapi.AgentServiceRegistration{
		ID:      service.ID,
		Name:    service.Name,
		Address: service.Host,
		Port:    service.Port,
		Meta:    service.Metadata,
		Check: &consulapi.AgentServiceCheck{
			HTTP:     service.HealthCheckURL,
			Interval: "10s",
			Timeout:  "5s",
		},
	})
}

func (r *ConsulServiceRegistry) Discover(ctx context.Context, serviceName string) ([]ServiceInstance, error) {
	entries, _, err := r.consul.Health().Service(serviceName, "", true, nil)
	if err != nil {
		return nil, err
	}
	instances := make([]ServiceInstance, len(entries))
	for i, e := range entries {
		instances[i] = ServiceInstance{
			ID:             e.Service.ID,
			Name:           e.Service.Service,
			Host:           e.Service.Address,
			Port:           e.Service.Port,
			Metadata:       e.Service.Meta,
			HealthCheckURL: fmt.Sprintf("http://%s:%d/health", e.Service.Address, e.Service.Port),
		}
	}
	return instances, nil
}

// Load balancer with service discovery (round-robin)
type LoadBalancedClient struct {
	registry    ServiceRegistry
	serviceName string
	mu          sync.Mutex
	instances   []ServiceInstance
	index       uint64
}

func (c *LoadBalancedClient) Initialize(ctx context.Context) error {
	instances, err := c.registry.Discover(ctx, c.serviceName)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.instances = instances
	c.mu.Unlock()

	c.registry.Watch(c.serviceName, func(instances []ServiceInstance) {
		c.mu.Lock()
		c.instances = instances
		c.mu.Unlock()
	})
	return nil
}

func (c *LoadBalancedClient) NextInstance() (ServiceInstance, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.instances) == 0 {
		return ServiceInstance{}, fmt.Errorf("no instances available for %s", c.serviceName)
	}
	i := atomic.AddUint64(&c.index, 1)
	return c.instances[i%uint64(len(c.instances))], nil
}

func (c *LoadBalancedClient) Call(ctx context.Context, path string, out any) error {
	instance, err := c.NextInstance()
	if err != nil {
		return err
	}
	url := fmt.Sprintf("http://%s:%d%s", instance.Host, instance.Port, path)
	return getJSON(ctx, url, out)
}
```

## API Gateway Pattern

```go
// API Gateway
type RouteConfig struct {
	Path         string
	Service      string
	TargetPath   string
	Methods      []string
	RequiresAuth bool
	Timeout      time.Duration
}

type APIGateway struct {
	registry ServiceRegistry
	breakers map[string]*CircuitBreaker
	limiter  *RateLimiter
	auth     AuthService
	routes   map[string]RouteConfig
}

func (g *APIGateway) RegisterRoute(config RouteConfig) {
	g.routes[config.Path] = config
}

func (g *APIGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Rate limiting
	if !g.limiter.Allow(clientIP(r)) {
		http.Error(w, `{"error":"Too many requests"}`, http.StatusTooManyRequests)
		return
	}

	route, ok := g.findRoute(r.URL.Path)
	if !ok {
		http.Error(w, `{"error":"Not found"}`, http.StatusNotFound)
		return
	}

	// Authentication
	var user *User
	if route.RequiresAuth {
		result, err := g.auth.Validate(r.Context(), r.Header.Get("Authorization"))
		if err != nil || !result.Valid {
			http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		user = result.User
	}

	// Route to the service through its circuit breaker
	breaker := g.breakers[route.Service]
	err := breaker.Execute(func() error {
		instances, err := g.registry.Discover(r.Context(), route.Service)
		if err != nil {
			return err
		}
		instance := selectInstance(instances)
		return g.forwardRequest(w, r, instance, route, user)
	})
	if err != nil {
		if errors.Is(err, ErrCircuitOpen) {
			http.Error(w, `{"error":"Service temporarily unavailable"}`, http.StatusServiceUnavailable)
			return
		}
		http.Error(w, `{"error":"Internal server error"}`, http.StatusInternalServerError)
	}
}

func (g *APIGateway) forwardRequest(w http.ResponseWriter, r *http.Request, instance ServiceInstance, route RouteConfig, user *User) error {
	ctx, cancel := context.WithTimeout(r.Context(), route.Timeout)
	defer cancel()

	target := fmt.Sprintf("http://%s:%d%s", instance.Host, instance.Port, route.TargetPath)
	req, err := http.NewRequestWithContext(ctx, r.Method, target, r.Body)
	if err != nil {
		return err
	}
	transformHeaders(req, r, user)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.WriteHeader(resp.StatusCode)
	_, err = io.Copy(w, resp.Body)
	return err
}

func transformHeaders(req *http.Request, orig *http.Request, user *User) {
	// Add internal headers
	req.Header.Set("X-Request-ID", uuid.NewString())
	req.Header.Set("X-Forwarded-For", orig.Header.Get("X-Real-IP"))
	if user != nil {
		req.Header.Set("X-User-ID", user.ID)
		req.Header.Set("X-User-Roles", strings.Join(user.Roles, ","))
	}
	// Do NOT forward the client's auth header to internal services
	req.Header.Del("Authorization")
}

// Usage
gateway.RegisterRoute(RouteConfig{
	Path: "/api/users/", Service: "user-service", TargetPath: "/users/",
	Methods: []string{"GET", "POST", "PUT", "DELETE"}, RequiresAuth: true, Timeout: 5 * time.Second,
})
gateway.RegisterRoute(RouteConfig{
	Path: "/api/orders/", Service: "order-service", TargetPath: "/orders/",
	Methods: []string{"GET", "POST"}, RequiresAuth: true, Timeout: 10 * time.Second,
})
```

## Communication Pattern Comparison

| Pattern | Latency | Coupling | Reliability | Complexity |
|---------|---------|----------|-------------|------------|
| REST | Low | High | Medium | Low |
| gRPC | Very Low | High | Medium | Medium |
| Message Queue | Medium | Low | High | Medium |
| Event-Driven | Medium | Very Low | High | High |

## When to Use

| Pattern | Use Case |
|---------|----------|
| REST | Public APIs, CRUD operations |
| gRPC | Internal services, streaming |
| Message Queue | Task processing, decoupling |
| Event-Driven | Complex workflows, eventual consistency |
