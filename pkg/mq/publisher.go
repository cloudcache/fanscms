package mq

import (
	"context"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Publisher publishes build messages to RabbitMQ.
type Publisher struct {
	conn *Connection
	ch   *amqp.Channel
}

// NewPublisher creates a publisher with a dedicated channel.
func NewPublisher(conn *Connection) (*Publisher, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("create publisher channel: %w", err)
	}

	// Enable publisher confirms
	if err := ch.Confirm(false); err != nil {
		ch.Close()
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}

	return &Publisher{conn: conn, ch: ch}, nil
}

// Publish sends a BuildMessage to the appropriate queue based on priority.
func (p *Publisher) Publish(ctx context.Context, msg *BuildMessage) error {
	if msg.EnqueuedAt.IsZero() {
		msg.EnqueuedAt = time.Now()
	}
	if msg.MaxRetry == 0 {
		msg.MaxRetry = 3
	}

	body, err := msg.Marshal()
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	routingKey := RoutingKeyForPriority(msg.Priority)

	confirm, err := p.ch.PublishWithDeferredConfirmWithContext(ctx,
		ExchangeName,
		routingKey,
		true,  // mandatory
		false, // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         body,
			Priority:     msg.Priority,
			MessageId:    fmt.Sprintf("build-%d", msg.BuildJobID),
			Timestamp:    time.Now(),
		},
	)
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	// Wait for broker confirm
	ok := confirm.Wait()
	if !ok {
		return fmt.Errorf("publish: broker nacked message build-%d", msg.BuildJobID)
	}

	return nil
}

// Close closes the publisher channel.
func (p *Publisher) Close() error {
	if p.ch != nil {
		return p.ch.Close()
	}
	return nil
}
