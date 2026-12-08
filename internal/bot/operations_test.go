package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/storage"
)

func TestStaleVideoDetection(t *testing.T) {
	b := &Bot{}
	for _, tc := range []struct {
		err   error
		stale bool
	}{
		{&tgbotapi.Error{Code: 400, Message: "Bad Request: wrong file identifier/HTTP URL specified"}, true},
		{fmt.Errorf("wrapped: %w", &tgbotapi.Error{Code: 400, Message: "file reference expired"}), true},
		{&tgbotapi.Error{Code: 403, Message: "wrong file identifier"}, false},
		{&tgbotapi.Error{Code: 400, Message: "chat not found"}, false},
		{errors.New("invalid file_id"), false},
	} {
		if isInvalidVideoFileID(tc.err) != tc.stale {
			t.Fatal(tc)
		}
		b.recordCacheSendFailure(tc.err, true)
	}
	b.recordCacheSendFailure(&tgbotapi.Error{Code: 400, Message: "wrong file identifier"}, false)
	s := b.ops.Snapshot()
	if s.CacheSendFailures != 6 || s.StaleVideoIDs != 2 {
		t.Fatal(s)
	}
}
func TestOperationsPostgres(t *testing.T) {
	st := stage8Storage(t)
	ctx := context.Background()
	for _, event := range []storage.MediaRequest{
		{TelegramUserID: 1, Platform: "tiktok", Status: "success", CacheKind: "none", DurationMS: 100},
		{TelegramUserID: 1, Platform: "tiktok", Status: "success", CacheKind: "none", DurationMS: 500},
		{TelegramUserID: 2, Platform: "tiktok", Status: "success", CacheKind: "shared", DurationMS: 1000},
		{TelegramUserID: 3, Platform: "youtube", Status: "busy", CacheKind: "none", DurationMS: 50},
	} {
		if e := st.RecordRequest(ctx, event); e != nil {
			t.Fatal(e)
		}
	}
	if e := st.SavePhotoAlbum("tiktok-photo:1", []string{"fixture"}); e != nil {
		t.Fatal(e)
	}
	if e := st.Save(&storage.MediaCache{SourceKey: "tiktok:1", TgFileID: "fixture", TgFileUniqueID: "fixture", SizeBytes: 123}); e != nil {
		t.Fatal(e)
	}
	b := &Bot{cfg: &config.Config{SmartQueueEnabled: true}, store: st, log: zap.NewNop(), startedAt: time.Now()}
	q := b.smart()
	j, _, e := q.join("fixture")
	if e != nil {
		t.Fatal(e)
	}
	q.join("fixture")
	if e = b.waitSmartSlot(ctx, j); e != nil {
		t.Fatal(e)
	}
	a, e := b.Operations(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if a.Queue.Running != 1 || a.Queue.Workers != 3 || a.Queue.JoinedTotal != 1 || a.Runtime.QueueWait.Samples != 1 {
		t.Fatal(a.Queue, a.Runtime)
	}
	if a.History.SuccessfulUsers != 2 || a.History.VideoCacheRows != 1 || a.History.PhotoCacheRows != 1 || a.History.CachePhysicalBytes <= 0 {
		t.Fatal(a.History)
	}
	if len(a.History.Latency) != 2 || a.History.Latency[0].Delivery != "fresh" || a.History.Latency[0].P50MS != 100 || a.History.Latency[0].P95MS != 500 || a.History.Latency[0].Samples != 2 {
		t.Fatal(a.History.Latency)
	}
	if len(a.History.Errors) != 1 || a.History.Errors[0].Status != "busy" {
		t.Fatal(a.History.Errors)
	}
	if e = st.Ready(ctx); e != nil {
		t.Fatal(e)
	}
	if got := formatOperations(a); !strings.Contains(got, "Очередь: 1/3") {
		t.Fatal(got)
	}
	q.finish(j, sharedResult{status: "success"})
}
