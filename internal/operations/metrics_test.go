package operations

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestWindowBoundAndPercentiles(t *testing.T) {
	var w Window
	if s := w.Snapshot(); s.Samples != 0 || s.P50MS != nil || s.P95MS != nil {
		t.Fatal(s)
	}
	for i := 1; i <= 300; i++ {
		w.Observe(time.Duration(i) * time.Millisecond)
	}
	s := w.Snapshot()
	if s.Samples != 256 || *s.P50MS != 172 || *s.P95MS != 288 {
		t.Fatalf("bad bounded window: %+v", s)
	}
}
func TestCountersConcurrent(t *testing.T) {
	c := &Counters{}
	ctx := WithCounters(context.Background(), c)
	if FromContext(ctx) != c || FromContext(context.Background()) != nil {
		t.Fatal("context counter mismatch")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				c.QueueWait.Observe(time.Millisecond)
				c.FallbackAttempts.Add(1)
				_ = c.Snapshot()
			}
		}()
	}
	wg.Wait()
	s := c.Snapshot()
	if s.FallbackAttempts != 2000 || s.QueueWait.Samples != 256 || *s.QueueWait.P95MS != 1 {
		t.Fatal(s)
	}
}

func TestExtractorHealthFixedCardinality(t *testing.T) {
	c := &Counters{}
	c.ObserveExtractor("yt-dlp", "tiktok", true)
	c.ObserveExtractor("yt-dlp", "tiktok", false)
	c.ObserveExtractor("arbitrary", "secret", false)
	s := c.Snapshot()
	if len(s.Extractors) != 1 || s.Extractors[0].Attempts != 2 || s.Extractors[0].Success != 1 || s.Extractors[0].Failure != 1 || s.Extractors[0].LastSuccess == nil || s.Extractors[0].LastFailure == nil {
		t.Fatal(s.Extractors)
	}
}
