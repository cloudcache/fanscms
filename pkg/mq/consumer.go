package mq

import (
	"fmt"
	"log"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Consumer consumes build messages from RabbitMQ.
type Consumer struct {
	conn       *Connection
	ch         *amqp.Channel
	prefetch   int
	deliveries map[string]<-chan amqp.Delivery // queue name → deliveries
}

// NewConsumer creates a consumer that listens to all build queues.
func NewConsumer(conn *Connection, prefetch int) (*Consumer, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("create consumer channel: %w", err)
	}

	// Set prefetch count for backpressure control
	if err := ch.Qos(prefetch, 0, false); err != nil {
		ch.Close()
		return nil, fmt.Errorf("set qos: %w", err)
	}

	c := &Consumer{
		conn:       conn,
		ch:         ch,
		prefetch:   prefetch,
		deliveries: make(map[string]<-chan amqp.Delivery),
	}

	// Start consuming from all three priority queues
	for _, queue := range []string{QueueHigh, QueueNormal, QueueLow} {
		msgs, err := ch.Consume(
			queue,
			fmt.Sprintf("builder-%s", queue), // consumer tag
			false,                             // auto-ack = false (manual ack)
			false,                             // exclusive
			false,                             // no-local
			false,                             // no-wait
			nil,
		)
		if err != nil {
			ch.Close()
			return nil, fmt.Errorf("consume queue %s: %w", queue, err)
		}
		c.deliveries[queue] = msgs
	}

	return c, nil
}

// Deliveries returns the delivery channels for all queues.
// The caller should multiplex these channels.
func (c *Consumer) Deliveries() map[string]<-chan amqp.Delivery {
	return c.deliveries
}

// ProcessFunc is the function signature for processing a build message.
// It receives the raw delivery for ack/nack control.
type ProcessFunc func(msg *BuildMessage, delivery amqp.Delivery)

// Listen multiplexes all queue deliveries into a single callback.
// It blocks until all delivery channels are closed (e.g. on connection drop),
// then returns so the caller can reconnect and call Listen again.
func (c *Consumer) Listen(fn ProcessFunc) {
	merged := make(chan amqp.Delivery)

	var wg sync.WaitGroup
	for queue, deliveries := range c.deliveries {
		wg.Add(1)
		go func(q string, d <-chan amqp.Delivery) {
			defer wg.Done()
			for msg := range d {
				merged <- msg
			}
			log.Printf("[mq] consumer: queue %s channel closed", q)
		}(queue, deliveries)
	}

	// Close merged once all delivery goroutines have exited so that the
	// range loop below terminates instead of blocking forever.
	go func() {
		wg.Wait()
		close(merged)
	}()

	for delivery := range merged {
		msg, err := UnmarshalBuildMessage(delivery.Body)
		if err != nil {
			log.Printf("[mq] consumer: unmarshal error: %v, acking bad message", err)
			delivery.Ack(false)
			continue
		}
		fn(msg, delivery)
	}
}

// Reconnect re-creates the AMQP channel and re-registers all queue consumers.
// Call this after the underlying connection has been re-established.
func (c *Consumer) Reconnect() error {
	// Best-effort close of the old channel (may already be closed).
	if c.ch != nil {
		_ = c.ch.Close()
	}

	ch, err := c.conn.Channel()
	if err != nil {
		return fmt.Errorf("create consumer channel: %w", err)
	}
	if err := ch.Qos(c.prefetch, 0, false); err != nil {
		ch.Close()
		return fmt.Errorf("set qos: %w", err)
	}

	c.ch = ch
	c.deliveries = make(map[string]<-chan amqp.Delivery)

	for _, queue := range []string{QueueHigh, QueueNormal, QueueLow} {
		msgs, err := ch.Consume(
			queue,
			fmt.Sprintf("builder-%s", queue),
			false, false, false, false, nil,
		)
		if err != nil {
			ch.Close()
			return fmt.Errorf("consume queue %s: %w", queue, err)
		}
		c.deliveries[queue] = msgs
	}

	return nil
}

// Close closes the consumer channel.
func (c *Consumer) Close() error {
	if c.ch != nil {
		return c.ch.Close()
	}
	return nil
}
