package storage

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/adminapi"
)

func TestAdminPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("VIDSAVE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := context.Background()
	s, e := New(dsn, zap.NewNop())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	// Use dedicated admin tables; restore clean state for other integration tests.
	if e = s.db.Exec("DROP TABLE IF EXISTS admin_audit_rows,admin_config_rows,admin_user_refs,admin_runtime_starts").Error; e != nil {
		t.Fatal(e)
	}
	defer func() {
		s.db.Exec("DELETE FROM media_requests WHERE telegram_user_id IN (98765431,98765432)")
		s.db.Exec("DELETE FROM bot_users WHERE telegram_user_id IN (98765431,98765432)")
		s.db.Exec("DROP TABLE IF EXISTS admin_audit_rows,admin_config_rows,admin_user_refs,admin_runtime_starts")
	}()
	defaults := adminapi.Settings{Version: 1, TikTok: true, Instagram: true, YouTube: true, Batch: true, Photos: true, BatchLimit: 3, UserLimit: 10}
	if e = s.TouchUser(ctx, 98765431); e != nil {
		t.Fatal(e)
	}
	state, e := s.InitAdmin(ctx, defaults)
	if e != nil || state != defaults {
		t.Fatalf("init: %v %+v", e, state)
	}
	if e = s.TouchUser(ctx, 98765432); e != nil {
		t.Fatal(e)
	}
	for _, event := range []MediaRequest{
		{TelegramUserID: 98765431, Platform: "tiktok", ChatKind: "private", Status: "success", CacheKind: "source", DurationMS: 200},
		{TelegramUserID: 98765432, Platform: "tiktok", ChatKind: "private", Status: "internal_error", CacheKind: "none", DurationMS: 500},
	} {
		if e = s.RecordRequest(ctx, event); e != nil {
			t.Fatal(e)
		}
	}
	q := adminapi.Query{Period: "7d", Platform: "tiktok", Chat: "private"}
	a, e := s.AdminAnalytics(ctx, q)
	if e != nil {
		t.Fatal(e)
	}
	if a.Counts.Requests < 2 || a.Counts.Success < 1 || a.Latency.Samples < 1 || len(a.Timeline) != 7 {
		t.Fatalf("bad aggregate: %+v", a)
	}
	var requests int64
	for _, p := range a.Timeline {
		requests += p.Requests
	}
	if requests != a.Counts.Requests {
		t.Fatalf("timeline %d != total %d", requests, a.Counts.Requests)
	}
	if _, e = s.AdminOverview(ctx, q); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdminUsers(ctx, adminapi.UsersQuery{Limit: 10, Period: "7d"}); e != nil {
		t.Fatal(e)
	}
	limit := 2
	next, e := s.SaveAdminSettings(ctx, 42, adminapi.SettingsPatch{ExpectedVersion: 1, BatchLimit: &limit}, defaults)
	if e != nil || next.Version != 2 || next.BatchLimit != 2 {
		t.Fatalf("save: %+v %v", next, e)
	}
	if _, e = s.SaveAdminSettings(ctx, 42, adminapi.SettingsPatch{ExpectedVersion: 1, BatchLimit: &limit}, defaults); !errors.Is(e, adminapi.ErrConflict) {
		t.Fatalf("expected conflict: %v", e)
	}
	state, e = s.InitAdmin(ctx, defaults)
	if e != nil || state != next {
		t.Fatalf("not persistent: %+v %v", state, e)
	}
	if _, e = s.AdminAudit(ctx, 0, 10); e != nil {
		t.Fatal(e)
	}
	var auditCount int64
	if e = s.db.Model(&AdminAuditRow{}).Count(&auditCount).Error; e != nil || auditCount != 1 {
		t.Fatalf("audit count: %d %v", auditCount, e)
	}
	row := MediaCache{SourceKey: "tiktok:stage13-test-cache", TgFileID: "synthetic", SHA256: "synthetic", SizeBytes: 123}
	if e = s.Save(&row); e != nil {
		t.Fatal(e)
	}
	defer s.db.Unscoped().Delete(&MediaCache{}, "source_key = ?", row.SourceKey)
	if _, e = s.AdminCache(ctx, 0, 10, "tiktok"); e != nil {
		t.Fatal(e)
	}
	removed, e := s.InvalidateAdminCache(ctx, 42, int64(row.ID))
	if e != nil || !removed {
		t.Fatalf("invalidate: %v %t", e, removed)
	}
	removed, e = s.InvalidateAdminCache(ctx, 42, int64(row.ID))
	if e != nil || removed {
		t.Fatalf("repeat invalidation: %v %t", e, removed)
	}
	row.ID = 0
	if e = s.Save(&row); e != nil {
		t.Fatalf("rebuild after invalidation: %v", e)
	}
	if _, e = s.AdminAudit(ctx, 0, 10); e != nil {
		t.Fatal(e)
	}
	if e = s.RecordAdminRuntimeStart(ctx, "synthetic", time.Now()); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdminRuntimeHistory(ctx, 0, 10); e != nil {
		t.Fatal(e)
	}
}
