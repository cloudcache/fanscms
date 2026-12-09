// Package scheduler runs periodic background sweeps (plan expiry, subscription
// expiry/renewal, scheduled publishing, pending-order cleanup). It is the single
// cron foundation the platform previously lacked (report 12 §P0-1).
//
// Multi-instance safety: before each run a MySQL named lock (GET_LOCK) is taken,
// so when several API instances run the scheduler only one executes a given sweep.
// On non-MySQL (tests) the lock is best-effort and never blocks execution.
package scheduler

import (
	"context"
	"database/sql"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobFunc runs one sweep. It returns the number of affected rows (for logging)
// and an error.
type JobFunc func(ctx context.Context) (int, error)

// Job is a registered periodic sweep.
type Job struct {
	Name     string
	Interval time.Duration
	Run      JobFunc
}

// Scheduler orchestrates periodic jobs with a shared leader lock.
type Scheduler struct {
	db   *gorm.DB
	jobs []Job
}

// New creates a Scheduler.
func New(db *gorm.DB) *Scheduler { return &Scheduler{db: db} }

// Register adds a job. Call before Start.
func (s *Scheduler) Register(name string, interval time.Duration, run JobFunc) {
	s.jobs = append(s.jobs, Job{Name: name, Interval: interval, Run: run})
}

// Start launches one goroutine per job. Each fires once shortly after start, then
// on its interval, until ctx is cancelled. Safe to call once.
func (s *Scheduler) Start(ctx context.Context) {
	for _, job := range s.jobs {
		go s.runLoop(ctx, job)
	}
	log.Printf("[scheduler] started with %d jobs", len(s.jobs))
}

func (s *Scheduler) runLoop(ctx context.Context, job Job) {
	// Small initial delay so startup isn't contended; then fire on interval.
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.execute(ctx, job)
			timer.Reset(job.Interval)
		}
	}
}

// execute runs one job under the leader lock, with panic recovery.
func (s *Scheduler) execute(ctx context.Context, job Job) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[scheduler] job %q panicked: %v", job.Name, r)
		}
	}()
	locked, release := s.acquireLock(ctx, "cms_scheduler_"+job.Name)
	if !locked {
		return // another instance holds it
	}
	defer release()

	n, err := job.Run(ctx)
	if err != nil {
		log.Printf("[scheduler] job %q error: %v", job.Name, err)
		return
	}
	if n > 0 {
		log.Printf("[scheduler] job %q affected %d rows", job.Name, n)
	}
}

// acquireLock takes a MySQL named lock (non-blocking) on a single pinned
// connection. GET_LOCK is connection-scoped, so the lock must be acquired and
// released on the SAME connection; using the general pool would let the release
// land on a different connection (lock leak) and let the holder's connection be
// reused by an unrelated query. Returns (true, release) when held. On
// non-MySQL/errored lock it returns (true, noop) so single-instance and test runs
// still execute.
func (s *Scheduler) acquireLock(ctx context.Context, name string) (bool, func()) {
	noop := func() {}
	if s.db == nil {
		return true, noop
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return true, noop
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return true, noop // pool unavailable — run best-effort rather than skip
	}

	// GET_LOCK(name, 0): 1 = acquired, 0 = busy, NULL/err = not MySQL → best-effort.
	var status sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 0)", name).Scan(&status); err != nil {
		_ = conn.Close()
		return true, noop // not MySQL (e.g. sqlite tests) — run anyway
	}
	if !status.Valid || status.Int64 != 1 {
		_ = conn.Close()
		return false, noop // held by another instance
	}

	release := func() {
		// Use a fresh context so a cancelled job context still releases the lock,
		// then close the connection (closing alone would drop it, but releasing is
		// explicit and keeps the lock name free immediately).
		_ = conn.QueryRowContext(context.Background(), "SELECT RELEASE_LOCK(?)", name).Scan(&status)
		_ = conn.Close()
	}
	return true, release
}
