package bot

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/link"
	"xa4yy_vidsave/internal/storage"
)

const smartWorkers = 3
const smartMaxRequests = 48
const smartPerUser = 3
const smartPerUserMinute = 10

type sharedResult struct {
	status         string
	videoID        string
	photoIDs       []string
	instagramItems []storage.InstagramFile
	code           string
	text           string
}

type smartJob struct {
	key     string
	ready   chan struct{}
	done    chan struct{}
	running bool
	joined  int
	result  sharedResult
	created time.Time
}

// All state is process-local and guarded by one mutex. The queue contains only
// unique jobs. Waiters hold admission capacity but never a media worker slot.
type smartQueue struct {
	mu                                        sync.Mutex
	flights                                   map[string]*smartJob
	pending                                   []*smartJob
	running                                   int
	joinedTotal, rejectedTotal, timedOutTotal uint64
	waitingLimit                              int
	requests                                  int
	users                                     map[int64]int
	active                                    map[string]bool
	recent                                    map[string]time.Time
	userTimes                                 map[int64][]time.Time
	groupTimes                                map[int64][]time.Time
	sourceCooldown                            time.Duration
	groupLimit                                int
	normalization                             chan struct{}
	normalizationWait                         chan struct{}
}

func (b *Bot) smart() *smartQueue {
	b.smartOnce.Do(func() {
		wait := b.cfg.MaxWaitingDownloads
		if wait <= 0 {
			wait = 6
		}
		// Bound memory even with accidental huge configuration values.
		wait = min(wait, 24)
		cooldown := b.cfg.DownloadSourceCooldown
		if cooldown <= 0 {
			cooldown = 30 * time.Second
		}
		groupLimit := b.cfg.DownloadGroupPerMinute
		if groupLimit <= 0 {
			groupLimit = 20
		}
		b.smartQueue = &smartQueue{flights: make(map[string]*smartJob), waitingLimit: wait,
			users: make(map[int64]int), active: make(map[string]bool), recent: make(map[string]time.Time),
			userTimes: make(map[int64][]time.Time), groupTimes: make(map[int64][]time.Time),
			sourceCooldown: cooldown, groupLimit: groupLimit, normalization: make(chan struct{}, smartWorkers), normalizationWait: make(chan struct{}, smartMaxRequests)}
	})
	return b.smartQueue
}

func recentTimes(times []time.Time, now time.Time) []time.Time {
	valid := times[:0]
	for _, t := range times {
		if now.Sub(t) < time.Minute {
			valid = append(valid, t)
		}
	}
	return valid
}

func (q *smartQueue) admit(user, chat int64, source string, group bool) (func(), error) {
	return q.admitWithLimit(user, chat, source, group, smartPerUserMinute)
}

func (q *smartQueue) admitWithLimit(user, chat int64, source string, group bool, limit int) (func(), error) {
	limit = max(1, min(limit, smartPerUserMinute))
	if user <= 0 {
		user = chat
	}
	key := fmt.Sprintf("%d:%d:%s", user, chat, source)
	now := time.Now()
	q.mu.Lock()
	defer q.mu.Unlock()
	// Expired counters are removed even under rejected traffic; bounded maps
	// fail closed during a high-cardinality burst rather than grow forever.
	for k, t := range q.recent {
		if now.Sub(t) >= q.sourceCooldown {
			delete(q.recent, k)
		}
	}
	for k, ts := range q.userTimes {
		if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= time.Minute {
			delete(q.userTimes, k)
		}
	}
	for k, ts := range q.groupTimes {
		if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= time.Minute {
			delete(q.groupTimes, k)
		}
	}
	if q.requests >= smartMaxRequests || q.users[user] >= smartPerUser || q.active[key] || !q.recent[key].IsZero() || len(q.recent) >= 10000 || len(q.userTimes) >= 10000 || len(q.groupTimes) >= 10000 {
		q.rejectedTotal++
		return nil, ErrDownloadBusy
	}
	ut := recentTimes(q.userTimes[user], now)
	if len(ut) >= limit {
		q.userTimes[user] = ut
		q.rejectedTotal++
		return nil, ErrDownloadBusy
	}
	if group {
		gt := recentTimes(q.groupTimes[chat], now)
		if len(gt) >= q.groupLimit {
			q.groupTimes[chat] = gt
			q.rejectedTotal++
			return nil, ErrDownloadBusy
		}
		q.groupTimes[chat] = append(gt, now)
	}
	q.userTimes[user] = append(ut, now)
	q.requests++
	q.users[user]++
	q.active[key] = true
	var once sync.Once
	return func() {
		once.Do(func() {
			q.mu.Lock()
			defer q.mu.Unlock()
			q.requests--
			q.users[user]--
			if q.users[user] == 0 {
				delete(q.users, user)
			}
			delete(q.active, key)
			q.recent[key] = time.Now()
		})
	}, nil
}

// join atomically finds an active job or enqueues a new unique job.
func (q *smartQueue) join(key string) (*smartJob, bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j := q.flights[key]; j != nil {
		j.joined++
		q.joinedTotal++
		return j, false, nil
	}
	if q.running >= smartWorkers && len(q.pending) >= q.waitingLimit {
		q.rejectedTotal++
		return nil, false, ErrDownloadBusy
	}
	j := &smartJob{key: key, ready: make(chan struct{}), done: make(chan struct{}), created: time.Now()}
	q.flights[key] = j
	q.pending = append(q.pending, j)
	q.schedule()
	return j, true, nil
}

// schedule is called with q.mu held. FIFO, no goroutine per queued job.
func (q *smartQueue) schedule() {
	for q.running < smartWorkers && len(q.pending) > 0 {
		j := q.pending[0]
		q.pending[0] = nil
		q.pending = q.pending[1:]
		j.running = true
		q.running++
		close(j.ready)
	}
}

func (q *smartQueue) finish(j *smartJob, r sharedResult) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.flights[j.key] != j {
		return
	}
	delete(q.flights, j.key)
	if j.running {
		q.running--
	} else {
		for i, p := range q.pending {
			if p == j {
				q.pending = append(q.pending[:i], q.pending[i+1:]...)
				break
			}
		}
	}
	j.result = r
	close(j.done)
	q.schedule()
}

func (b *Bot) queueTimeout() time.Duration {
	if b.cfg.SmartQueueTimeout > 0 {
		return b.cfg.SmartQueueTimeout
	}
	return 120 * time.Second
}

func (b *Bot) waitSmartSlot(ctx context.Context, j *smartJob) error {
	wait, cancel := context.WithDeadline(ctx, j.created.Add(b.queueTimeout()))
	defer cancel()
	select {
	case <-wait.Done():
		b.recordQueueTimeout()
		return fmt.Errorf("%w: queue wait exceeded", ErrDownloadBusy)
	case <-j.ready:
		if err := wait.Err(); err != nil {
			b.recordQueueTimeout()
			return fmt.Errorf("%w: queue wait exceeded", ErrDownloadBusy)
		}
		q := b.smart()
		q.mu.Lock()
		waiting, running := len(q.pending), q.running
		q.mu.Unlock()
		b.ops.QueueWait.Observe(time.Since(j.created))
		b.log.Info("smart queue job started", zap.Duration("queue_wait", time.Since(j.created)), zap.Int("running", running), zap.Int("waiting", waiting))
		return nil
	}
}

func (b *Bot) waitShared(ctx context.Context, j *smartJob) (sharedResult, error) {
	// Queue + extraction + first upload allowance; parent shutdown cancels.
	timeout := b.cfg.DownloadExecutionTimeout
	if timeout <= 0 {
		timeout = 240 * time.Second
	}
	wait, cancel := context.WithTimeout(ctx, b.queueTimeout()+timeout+90*time.Second)
	defer cancel()
	select {
	case <-wait.Done():
		return sharedResult{}, wait.Err()
	case <-j.done:
		return j.result, nil
	}
}

func (b *Bot) admitMedia(user, chat int64, source string, group bool, legacy bool) (func(), error) {
	return b.admitMediaWithLimit(user, chat, source, group, legacy, smartPerUserMinute)
}

func (b *Bot) admitMediaWithLimit(user, chat int64, source string, group bool, legacy bool, limit int) (func(), error) {
	if b.cfg.SmartQueueEnabled {
		return b.smart().admitWithLimit(user, chat, source, group, limit)
	}
	if legacy {
		return b.downloadGate.begin(user, chat, source, group)
	}
	return func() {}, nil
}

func (b *Bot) mediaTimeout() time.Duration {
	if b.cfg.DownloadExecutionTimeout > 0 {
		return b.cfg.DownloadExecutionTimeout
	}
	return 240 * time.Second
}

// Short-link resolution is bounded separately from media workers; a small
// burst waits for a resolver instead of being immediately rejected.
func (b *Bot) normalizeShare(ctx context.Context, q *smartQueue, p link.Parsed) (link.Parsed, bool) {
	select {
	case q.normalizationWait <- struct{}{}:
		defer func() { <-q.normalizationWait }()
	default:
		return p, false
	}
	wait, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	select {
	case <-wait.Done():
		return p, false
	case q.normalization <- struct{}{}:
		defer func() { <-q.normalization }()
	}
	if wait.Err() != nil {
		return p, false
	}
	return link.NormalizeTikTok(wait, p, nil), true
}

func (b *Bot) recordQueueTimeout() { q := b.smart(); q.mu.Lock(); q.timedOutTotal++; q.mu.Unlock() }
