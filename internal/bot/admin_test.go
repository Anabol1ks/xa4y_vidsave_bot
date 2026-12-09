package bot

import (
	"context"
	"errors"
	"testing"
	"xa4yy_vidsave/internal/adminapi"
	"xa4yy_vidsave/internal/config"
)

func TestAdminRuntimeSnapshotAndCeilings(t *testing.T) {
	b := &Bot{cfg: &config.Config{SmartQueueEnabled: true, BatchLinksEnabled: true, TikTokVideoFallbackEnabled: true}}
	initial := b.adminDefaults()
	if !initial.Batch || !initial.Fallback || initial.Compression {
		t.Fatal("unexpected defaults")
	}
	ctx := b.withRequestSettings(context.Background())
	next := initial
	next.Maintenance = true
	next.Compression = true
	next.BatchLimit = 1
	b.adminSettings.Store(&next)
	if b.currentAdminSettings().Allows("tiktok") || b.currentAdminSettings().Compression {
		t.Fatal("maintenance or ceiling ignored")
	}
	if !b.requestSettings(ctx).Allows("tiktok") || b.requestSettings(ctx).BatchLimit != 3 {
		t.Fatal("in-flight snapshot changed")
	}
}
func TestAdminUserLimitPreservesHardCeiling(t *testing.T) {
	q := newSmartTestBot().smart()
	release, e := q.admitWithLimit(42, 42, "tiktok:1", false, 1)
	if e != nil {
		t.Fatal(e)
	}
	release()
	if _, e = q.admitWithLimit(42, 42, "tiktok:2", false, 1); !errors.Is(e, ErrDownloadBusy) {
		t.Fatal("custom limit ignored")
	}
	s := adminapi.Settings{Version: 1, BatchLimit: 4, UserLimit: 10}
	if s.Valid() {
		t.Fatal("unsafe batch limit")
	}
}
