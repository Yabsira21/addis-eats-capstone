// Package jobs provides a bounded background worker pool and jittered periodic scheduler.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/addis-eats/addis-eats-capstone/internal/metrics"
)

// ErrQueueFull is returned when the bounded job queue is at capacity.
var ErrQueueFull = errors.New("jobs: queue is full")

// Job is a single unit of background work.
type Job struct {
	Name      string
	RequestID string
	Run       func(ctx context.Context) error
}

// Pool executes Jobs across a fixed number of workers with panic recovery.
type Pool struct {
	queue   chan Job
	logger  *slog.Logger
	metrics *metrics.Collector
	wg      sync.WaitGroup
	mu      sync.Mutex
	closed  bool
}

// NewPool starts workers goroutines reading from a queue of size queueSize.
func NewPool(workers, queueSize int, logger *slog.Logger, m *metrics.Collector) *Pool {
	p := &Pool{
		queue:   make(chan Job, queueSize),
		logger:  logger,
		metrics: m,
	}
	for i := 0; i < workers; i++ {
		p.wg.Add(1)
		go p.worker()
	}
	return p
}

// Submit enqueues j without blocking. Returns ErrQueueFull if full or closed.
func (p *Pool) Submit(j Job) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrQueueFull
	}
	select {
	case p.queue <- j:
		if p.metrics != nil {
			p.metrics.IncJobsQueued()
		}
		return nil
	default:
		return ErrQueueFull
	}
}

// Shutdown closes the queue and waits for queued jobs until ctx expires.
func (p *Pool) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.queue)
	}
	p.mu.Unlock()

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Pool) worker() {
	defer p.wg.Done()
	for j := range p.queue {
		p.exec(j)
		if p.metrics != nil {
			p.metrics.DecJobsQueued()
		}
	}
}

func (p *Pool) exec(j Job) {
	defer func() {
		if rec := recover(); rec != nil {
			if p.metrics != nil {
				p.metrics.IncJobsFailed()
			}
			p.logger.Error("background job panicked", "job", j.Name, "request_id", j.RequestID, "panic", rec)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := j.Run(ctx); err != nil {
		if p.metrics != nil {
			p.metrics.IncJobsFailed()
		}
		p.logger.Error("background job failed", "job", j.Name, "request_id", j.RequestID, "error", err)
	}
}

// StartSweep runs fn on a jittered interval until ctx is cancelled.
func StartSweep(ctx context.Context, interval time.Duration, fn func(context.Context)) {
	go func() {
		for {
			jitter := time.Duration(rand.Int64N(int64(interval/5 + 1)))
			timer := time.NewTimer(interval + jitter)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				fn(ctx)
			}
		}
	}()
}
