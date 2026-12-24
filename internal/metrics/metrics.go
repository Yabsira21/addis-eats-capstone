// Package metrics tracks in-memory operational counters for GET /v1/metrics.
package metrics

import (
	"strconv"
	"sync"
	"sync/atomic"
)

// Snapshot is a JSON-serializable copy of current counters.
type Snapshot struct {
	RequestsTotal   map[string]int64 `json:"requests_total"`
	JobsQueued      int64            `json:"jobs_queued"`
	JobsFailed      int64            `json:"jobs_failed"`
	OpenConnections int64            `json:"open_connections"`
	AITokensTotal   int64            `json:"ai_tokens_total"`
}

// Collector stores concurrency-safe operational counters.
type Collector struct {
	mu              sync.Mutex
	requests        map[int]int64
	jobsQueued      atomic.Int64
	jobsFailed      atomic.Int64
	openConnections atomic.Int64
	aiTokens        atomic.Int64
}

// New returns an initialized Collector.
func New() *Collector {
	return &Collector{requests: make(map[int]int64)}
}

func (c *Collector) IncRequest(status int) {
	c.mu.Lock()
	c.requests[status]++
	c.mu.Unlock()
}

func (c *Collector) IncJobsQueued()      { c.jobsQueued.Add(1) }
func (c *Collector) DecJobsQueued()      { c.jobsQueued.Add(-1) }
func (c *Collector) IncJobsFailed()      { c.jobsFailed.Add(1) }
func (c *Collector) IncOpenConnections() { c.openConnections.Add(1) }
func (c *Collector) DecOpenConnections() { c.openConnections.Add(-1) }
func (c *Collector) AddAITokens(n int64) { c.aiTokens.Add(n) }

// Snapshot returns a point-in-time copy of all counters.
func (c *Collector) Snapshot() Snapshot {
	c.mu.Lock()
	reqs := make(map[string]int64, len(c.requests))
	for k, v := range c.requests {
		reqs[strconv.Itoa(k)] = v
	}
	c.mu.Unlock()

	return Snapshot{
		RequestsTotal:   reqs,
		JobsQueued:      c.jobsQueued.Load(),
		JobsFailed:      c.jobsFailed.Load(),
		OpenConnections: c.openConnections.Load(),
		AITokensTotal:   c.aiTokens.Load(),
	}
}
