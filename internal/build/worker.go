package build

import (
	"cms/pkg/mq"
	"context"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
)

// WorkerPool manages a pool of build workers consuming from AMQP.
type WorkerPool struct {
	executor *Executor
	consumer *mq.Consumer
	db       *gorm.DB
	size     int
	sem      chan struct{}
	wg       sync.WaitGroup
}

// WorkerPoolConfig holds configuration for the WorkerPool.
type WorkerPoolConfig struct {
	Executor *Executor
	Consumer *mq.Consumer
	DB       *gorm.DB
	Size     int
}

// NewWorkerPool creates a new WorkerPool.
func NewWorkerPool(cfg WorkerPoolConfig) *WorkerPool {
	return &WorkerPool{
		executor: cfg.Executor,
		consumer: cfg.Consumer,
		db:       cfg.DB,
		size:     cfg.Size,
		sem:      make(chan struct{}, cfg.Size),
	}
}

// Start begins consuming and processing build messages.
// Blocks until ctx is cancelled. Automatically reconnects if the AMQP
// channel is closed (e.g. after a RabbitMQ restart or network blip).
func (p *WorkerPool) Start(ctx context.Context) {
	log.Printf("[build] worker pool starting with %d workers", p.size)

	handler := func(msg *mq.BuildMessage, delivery amqp.Delivery) {
		msg.RetryCount = retryCount(delivery)

		// Check if this job is superseded
		if p.isSuperseded(msg) {
			delivery.Ack(false)
			log.Printf("[build] job %d superseded, skipping", msg.BuildJobID)
			return
		}

		// Acquire semaphore slot
		select {
		case p.sem <- struct{}{}:
		case <-ctx.Done():
			delivery.Nack(false, true) // requeue on shutdown
			return
		}

		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			defer func() { <-p.sem }()

			err := p.executor.Execute(ctx, *msg)
			if err != nil {
				if msg.RetryCount < msg.MaxRetry {
					log.Printf("[build] job %d failed (retry %d/%d), nacking", msg.BuildJobID, msg.RetryCount, msg.MaxRetry)
					delivery.Nack(false, false) // → DLX → retry
				} else {
					log.Printf("[build] job %d failed after %d retries, giving up", msg.BuildJobID, msg.MaxRetry)
					delivery.Ack(false) // ack to remove from queue
				}
			} else {
				delivery.Ack(false)
			}
		}()
	}

	for {
		// Listen blocks until the AMQP channel is closed.
		p.consumer.Listen(handler)

		// Listen returned — channel was closed (connection drop / RabbitMQ restart).
		select {
		case <-ctx.Done():
			return // graceful shutdown, don't reconnect
		default:
		}

		log.Printf("[build] consumer channel closed, reconnecting...")

		// Retry reconnect with backoff until success or shutdown.
		for attempt := 1; ; attempt++ {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(min(attempt, 10)) * 2 * time.Second):
			}

			if err := p.consumer.Reconnect(); err != nil {
				log.Printf("[build] reconnect attempt %d failed: %v", attempt, err)
				continue
			}
			log.Printf("[build] consumer reconnected (attempt %d)", attempt)
			break
		}
	}
}

// Shutdown waits for all in-flight builds to complete.
func (p *WorkerPool) Shutdown() {
	log.Printf("[build] shutting down worker pool, waiting for in-flight builds...")
	p.wg.Wait()
	log.Printf("[build] worker pool shut down")
}

// isSuperseded checks if the build job has been cancelled, already completed at
// this generation, or superseded by a newer enqueue (higher generation).
// This guards against re-processing duplicate MQ messages that arise when the
// publisher dedup merges two queued jobs and re-publishes the same job ID.
func (p *WorkerPool) isSuperseded(msg *mq.BuildMessage) bool {
	var job struct {
		Status     string `gorm:"column:status"`
		Generation uint64 `gorm:"column:generation"`
	}
	err := p.db.Table("build_jobs").
		Select("status, generation").
		Where("id = ?", msg.BuildJobID).
		Scan(&job).Error
	if err != nil {
		return false // can't determine, don't skip
	}
	// A newer enqueue has been merged into this job: this message's payload is
	// stale and must not overwrite the newer build.
	if msg.Generation > 0 && job.Generation > msg.Generation {
		log.Printf("[build] job %d message generation %d superseded by generation %d, skipping",
			msg.BuildJobID, msg.Generation, job.Generation)
		return true
	}
	switch job.Status {
	case StatusCancelled:
		log.Printf("[build] job %d is cancelled, skipping", msg.BuildJobID)
		return true
	case StatusSuccess:
		// Same (or unknown) generation already succeeded → duplicate delivery.
		log.Printf("[build] job %d already succeeded, skipping duplicate delivery", msg.BuildJobID)
		return true
	case StatusFailed:
		// A previously failed job delivered again (DLX retry exhausted).
		// Let it through so it can retry up to MaxRetry.
		return false
	default:
		return false
	}
}

func retryCount(delivery amqp.Delivery) int {
	if delivery.Headers != nil {
		if deaths, ok := delivery.Headers["x-death"].([]interface{}); ok {
			for _, d := range deaths {
				if table, ok := d.(amqp.Table); ok {
					switch v := table["count"].(type) {
					case int64:
						return int(v)
					case int32:
						return int(v)
					case int:
						return v
					}
				}
			}
		}
	}
	if delivery.Redelivered {
		return 1
	}
	return 0
}
