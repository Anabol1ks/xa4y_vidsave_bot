package bot

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/config"
)

func newSmartTestBot() *Bot {
	return &Bot{cfg: &config.Config{SmartQueueEnabled: true, MaxWaitingDownloads: 6, SmartQueueTimeout: time.Second, DownloadSourceCooldown: time.Second}, log: zap.NewNop()}
}

func TestSmartAdmissionAcrossChats(t *testing.T) {
	b := newSmartTestBot()
	q := b.smart()
	release1, e := q.admit(42, -1, "tiktok:123", true)
	if e != nil {
		t.Fatal(e)
	}
	defer release1()
	release2, e := q.admit(42, -2, "tiktok:123", true)
	if e != nil {
		t.Fatal("same source other chat:", e)
	}
	defer release2()
	release3, e := q.admit(42, -1, "instagram:456", true)
	if e != nil {
		t.Fatal("different source same chat:", e)
	}
	defer release3()
	if _, e = q.admit(42, -3, "youtube:789", true); !errors.Is(e, ErrDownloadBusy) {
		t.Fatal("per-user limit not enforced")
	}
	release3()
	if _, e = q.admit(42, -1, "tiktok:123", true); !errors.Is(e, ErrDownloadBusy) {
		t.Fatal("same chat duplicate not suppressed")
	}
	release1()
	if _, e = q.admit(42, -1, "tiktok:123", true); !errors.Is(e, ErrDownloadBusy) {
		t.Fatal("cooldown not enforced")
	}
	release2()
	if q.requests != 0 || len(q.active) != 0 || len(q.users) != 0 {
		t.Fatal("admission leak")
	}
}

func TestSmartQueueFIFOAndJoinAtCapacity(t *testing.T) {
	b := newSmartTestBot()
	q := b.smart()
	var jobs []*smartJob
	for i := 0; i < 9; i++ {
		j, leader, e := q.join(fmt.Sprint(i))
		if e != nil || !leader {
			t.Fatal(i, e)
		}
		jobs = append(jobs, j)
	}
	if q.running != 3 || len(q.pending) != 6 {
		t.Fatal("invalid capacity")
	}
	for i, j := range jobs {
		select {
		case <-j.ready:
			if i >= 3 {
				t.Fatal("fourth worker started")
			}
		default:
			if i < 3 {
				t.Fatal("worker not started")
			}
		}
	}
	if _, _, e := q.join("overflow"); !errors.Is(e, ErrDownloadBusy) {
		t.Fatal("unbounded queue")
	}
	same, leader, e := q.join("8")
	if e != nil || leader || same != jobs[8] {
		t.Fatal("duplicate consumed slot")
	}
	q.finish(jobs[1], sharedResult{status: "success", videoID: "file-id"})
	select {
	case <-jobs[3].ready:
	default:
		t.Fatal("FIFO not released")
	}
	select {
	case <-jobs[4].ready:
		t.Fatal("FIFO violated")
	default:
	}
	r, e := b.waitShared(context.Background(), jobs[1])
	if e != nil || r.videoID != "file-id" {
		t.Fatal("missing shared result")
	}
	// Cancel queued job before start, then ensure it never starts.
	q.finish(jobs[4], sharedResult{status: "busy"})
	for _, j := range jobs {
		q.finish(j, sharedResult{status: "success"})
	}
	if q.running != 0 || len(q.pending) != 0 || len(q.flights) != 0 {
		t.Fatal("worker/flight leak")
	}
	select {
	case <-jobs[4].ready:
		t.Fatal("cancelled job started")
	default:
	}
}

func TestSmartQueueConcurrentThreeWorkerLoad(t *testing.T) {
	q := newSmartTestBot().smart()
	var jobs []*smartJob
	for i := 0; i < 9; i++ {
		j, _, e := q.join(fmt.Sprint(i))
		if e != nil {
			t.Fatal(e)
		}
		jobs = append(jobs, j)
	}
	var active, peak atomic.Int32
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		go func(j *smartJob) {
			defer wg.Done()
			<-j.ready
			n := active.Add(1)
			for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
			}
			time.Sleep(15 * time.Millisecond)
			active.Add(-1)
			q.finish(j, sharedResult{status: "success", videoID: "id"})
		}(j)
	}
	wg.Wait()
	if peak.Load() != 3 || q.running != 0 || len(q.pending) != 0 {
		t.Fatalf("peak=%d running=%d", peak.Load(), q.running)
	}
}

func TestSmartWaitCancellationAndFailure(t *testing.T) {
	b := newSmartTestBot()
	q := b.smart()
	for i := 0; i < 3; i++ {
		if _, _, e := q.join(fmt.Sprint(i)); e != nil {
			t.Fatal(e)
		}
	}
	j, _, e := q.join("waiting")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e = b.waitSmartSlot(ctx, j); !errors.Is(e, ErrDownloadBusy) {
		t.Fatal(e)
	}
	q.finish(j, sharedResult{status: "busy", code: "busy", text: "queue timeout"})
	r, e := b.waitShared(context.Background(), j)
	if e != nil || r.status != "busy" || r.code != "busy" {
		t.Fatal(r, e)
	}
	if len(q.pending) != 0 || q.running != 3 {
		t.Fatal("cancelled queued job leaked")
	}
}
