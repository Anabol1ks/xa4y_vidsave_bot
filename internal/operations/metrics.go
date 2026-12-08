// Package operations contains bounded, aggregate process-local telemetry.
package operations

import (
	"context"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type Distribution struct {
	Samples int64  `json:"samples"`
	P50MS   *int64 `json:"p50_ms"`
	P95MS   *int64 `json:"p95_ms"`
}

const windowSize = 256

type Window struct {
	mu     sync.Mutex
	values [windowSize]int64
	count  int64
}

func (w *Window) Observe(d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.values[w.count%windowSize] = max(0, d.Milliseconds())
	w.count++
}
func (w *Window) Snapshot() Distribution {
	w.mu.Lock()
	n := min(w.count, windowSize)
	values := append([]int64(nil), w.values[:n]...)
	w.mu.Unlock()
	if n == 0 {
		return Distribution{}
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	p50, p95 := values[(n*50+99)/100-1], values[(n*95+99)/100-1]
	return Distribution{Samples: n, P50MS: &p50, P95MS: &p95}
}

type Counters struct {
	AuthPilotPublic   atomic.Uint64
	AuthPilotAttempts atomic.Uint64
	AuthPilotSuccess  atomic.Uint64
	AuthPilotFailures atomic.Uint64
	extractorMu       sync.Mutex
	extractors        [5]ExtractorHealth

	QueueWait              Window
	FallbackEligible       atomic.Uint64
	FallbackSkipped        atomic.Uint64
	FallbackAttempts       atomic.Uint64
	FallbackSuccess        atomic.Uint64
	FallbackFailure        atomic.Uint64
	CacheSendFailures      atomic.Uint64
	StaleVideoIDs          atomic.Uint64
	CompressionActive      atomic.Int64
	CompressionAttempts    atomic.Uint64
	CompressionSuccess     atomic.Uint64
	CompressionFailure     atomic.Uint64
	CompressionInputBytes  atomic.Uint64
	CompressionOutputBytes atomic.Uint64
	CompressionTime        Window
}
type RuntimeCounters struct {
	AuthPilotPublic        uint64            `json:"auth_pilot_public"`
	AuthPilotAttempts      uint64            `json:"auth_pilot_attempts"`
	AuthPilotSuccess       uint64            `json:"auth_pilot_success"`
	AuthPilotFailures      uint64            `json:"auth_pilot_failures"`
	Extractors             []ExtractorHealth `json:"extractors"`
	QueueWait              Distribution      `json:"queue_wait_recent"`
	FallbackEligible       uint64            `json:"fallback_eligible"`
	FallbackSkipped        uint64            `json:"fallback_skipped"`
	FallbackAttempts       uint64            `json:"fallback_attempts"`
	FallbackSuccess        uint64            `json:"fallback_success"`
	FallbackFailure        uint64            `json:"fallback_failure"`
	CacheSendFailures      uint64            `json:"cache_send_failures"`
	StaleVideoIDs          uint64            `json:"stale_video_ids"`
	CompressionActive      int64             `json:"compression_active"`
	CompressionAttempts    uint64            `json:"compression_attempts"`
	CompressionSuccess     uint64            `json:"compression_success"`
	CompressionFailure     uint64            `json:"compression_failure"`
	CompressionInputBytes  uint64            `json:"compression_input_bytes"`
	CompressionOutputBytes uint64            `json:"compression_output_bytes"`
	CompressionTime        Distribution      `json:"compression_time_recent"`
}

func (c *Counters) Snapshot() RuntimeCounters {
	return RuntimeCounters{AuthPilotPublic: c.AuthPilotPublic.Load(), AuthPilotAttempts: c.AuthPilotAttempts.Load(), AuthPilotSuccess: c.AuthPilotSuccess.Load(), AuthPilotFailures: c.AuthPilotFailures.Load(), Extractors: c.extractorSnapshot(), QueueWait: c.QueueWait.Snapshot(), FallbackEligible: c.FallbackEligible.Load(), FallbackSkipped: c.FallbackSkipped.Load(), FallbackAttempts: c.FallbackAttempts.Load(), FallbackSuccess: c.FallbackSuccess.Load(), FallbackFailure: c.FallbackFailure.Load(), CacheSendFailures: c.CacheSendFailures.Load(), StaleVideoIDs: c.StaleVideoIDs.Load(), CompressionActive: c.CompressionActive.Load(), CompressionAttempts: c.CompressionAttempts.Load(), CompressionSuccess: c.CompressionSuccess.Load(), CompressionFailure: c.CompressionFailure.Load(), CompressionInputBytes: c.CompressionInputBytes.Load(), CompressionOutputBytes: c.CompressionOutputBytes.Load(), CompressionTime: c.CompressionTime.Snapshot()}
}

type key struct{}

func WithCounters(ctx context.Context, c *Counters) context.Context {
	return context.WithValue(ctx, key{}, c)
}
func FromContext(ctx context.Context) *Counters { c, _ := ctx.Value(key{}).(*Counters); return c }

type Queue struct {
	Enabled       bool   `json:"enabled"`
	Workers       int    `json:"workers"`
	Running       int    `json:"running"`
	Pending       int    `json:"pending"`
	PendingLimit  int    `json:"pending_limit"`
	Admitted      int    `json:"admitted"`
	JoinedTotal   uint64 `json:"joined_total"`
	RejectedTotal uint64 `json:"rejected_total"`
	TimedOutTotal uint64 `json:"timed_out_total"`
}

// Fixed-cardinality passive extractor telemetry. No synthetic traffic.
type ExtractorHealth struct {
	Name        string     `json:"name"`
	Platform    string     `json:"platform"`
	Attempts    uint64     `json:"attempts"`
	Success     uint64     `json:"success"`
	Failure     uint64     `json:"failure"`
	LastSuccess *time.Time `json:"last_success"`
	LastFailure *time.Time `json:"last_failure"`
}

func (c *Counters) ObserveExtractor(name, platform string, success bool) {
	index := -1
	switch {
	case name == "yt-dlp" && platform == "tiktok":
		index = 0
	case name == "yt-dlp" && platform == "instagram":
		index = 1
	case name == "yt-dlp" && platform == "youtube":
		index = 2
	case name == "gallery-dl-photo" && platform == "tiktok":
		index = 3
	case name == "gallery-dl-post" && platform == "instagram":
		index = 4
	}
	if index < 0 {
		return
	}
	c.extractorMu.Lock()
	defer c.extractorMu.Unlock()
	v := &c.extractors[index]
	v.Name = name
	v.Platform = platform
	v.Attempts++
	now := time.Now().UTC()
	if success {
		v.Success++
		v.LastSuccess = &now
	} else {
		v.Failure++
		v.LastFailure = &now
	}
}
func (c *Counters) extractorSnapshot() []ExtractorHealth {
	c.extractorMu.Lock()
	defer c.extractorMu.Unlock()
	a := make([]ExtractorHealth, 0, 5)
	for _, v := range c.extractors {
		if v.Attempts > 0 {
			a = append(a, v)
		}
	}
	return a
}
