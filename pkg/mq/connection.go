package mq

import (
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Connection wraps an AMQP connection with auto-reconnect.
type Connection struct {
	url  string
	conn *amqp.Connection
	mu   sync.Mutex

	reconnect    bool
	maxRetries   int
	retryBackoff time.Duration
	closed       bool
}

type ConnectionOption func(*Connection)

func WithReconnect(enabled bool) ConnectionOption {
	return func(c *Connection) { c.reconnect = enabled }
}

func WithMaxRetries(n int) ConnectionOption {
	return func(c *Connection) { c.maxRetries = n }
}

// NewConnection creates a new AMQP connection.
func NewConnection(url string, opts ...ConnectionOption) (*Connection, error) {
	c := &Connection{
		url:          url,
		reconnect:    true,
		maxRetries:   30,
		retryBackoff: 2 * time.Second,
	}
	for _, opt := range opts {
		opt(c)
	}

	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("amqp dial: %w", err)
	}
	c.conn = conn

	if c.reconnect {
		go c.watchConnection()
	}
	return c, nil
}

func (c *Connection) watchConnection() {
	for {
		reason, ok := <-c.conn.NotifyClose(make(chan *amqp.Error))
		if !ok {
			// Connection closed cleanly
			return
		}
		log.Printf("[mq] connection lost: %v, reconnecting...", reason)
		c.reconnectLoop()
	}
}

func (c *Connection) reconnectLoop() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return
	}

	for i := 0; i < c.maxRetries; i++ {
		backoff := c.retryBackoff * time.Duration(1<<min(i, 4)) // max 32x base
		time.Sleep(backoff)

		conn, err := amqp.Dial(c.url)
		if err != nil {
			log.Printf("[mq] reconnect attempt %d/%d failed: %v", i+1, c.maxRetries, err)
			continue
		}

		c.conn = conn
		log.Printf("[mq] reconnected after %d attempts", i+1)
		go c.watchConnection()
		return
	}
	log.Printf("[mq] failed to reconnect after %d attempts", c.maxRetries)
}

// Channel creates a new AMQP channel.
func (c *Connection) Channel() (*amqp.Channel, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || c.conn.IsClosed() {
		return nil, fmt.Errorf("amqp connection is closed")
	}
	return c.conn.Channel()
}

// Close closes the connection.
func (c *Connection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	if c.conn != nil && !c.conn.IsClosed() {
		return c.conn.Close()
	}
	return nil
}

// DeclareTopology sets up exchanges, queues, and bindings. Idempotent.
func DeclareTopology(c *Connection) error {
	ch, err := c.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	// Main topic exchange
	if err := ch.ExchangeDeclare(ExchangeName, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange %s: %w", ExchangeName, err)
	}

	// DLX exchange (fanout for simplicity)
	if err := ch.ExchangeDeclare(ExchangeDLX, "fanout", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange %s: %w", ExchangeDLX, err)
	}

	// Work queues with DLX
	queueArgs := amqp.Table{
		"x-dead-letter-exchange": ExchangeDLX,
	}

	queues := []struct {
		name       string
		routingKey string
	}{
		{QueueHigh, "build.high.*"},
		{QueueNormal, "build.normal.*"},
		{QueueLow, "build.low.*"},
	}

	for _, q := range queues {
		if _, err := ch.QueueDeclare(q.name, true, false, false, false, queueArgs); err != nil {
			return fmt.Errorf("declare queue %s: %w", q.name, err)
		}
		if err := ch.QueueBind(q.name, q.routingKey, ExchangeName, false, nil); err != nil {
			return fmt.Errorf("bind queue %s: %w", q.name, err)
		}
	}

	// DLX queue — messages land here on nack/reject
	if _, err := ch.QueueDeclare(QueueDLX, true, false, false, false, amqp.Table{
		"x-message-ttl":          int32(60000), // 60s TTL before re-route
		"x-dead-letter-exchange": ExchangeName, // re-route back to main exchange
	}); err != nil {
		return fmt.Errorf("declare queue %s: %w", QueueDLX, err)
	}
	if err := ch.QueueBind(QueueDLX, "", ExchangeDLX, false, nil); err != nil {
		return fmt.Errorf("bind queue %s: %w", QueueDLX, err)
	}

	// Failed queue — messages that exceed max retries
	if _, err := ch.QueueDeclare(QueueFailed, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare queue %s: %w", QueueFailed, err)
	}

	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
