package storage

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/adminapi"
)

func TestProfileBackfillAndSearch(t *testing.T) {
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
	const id int64 = 987654401
	defer s.db.Exec("DELETE FROM admin_user_refs WHERE telegram_user_id=?", id)
	defer s.db.Exec("DELETE FROM bot_users WHERE telegram_user_id=?", id)
	if e = s.TouchUser(ctx, id); e != nil {
		t.Fatal(e)
	}
	var before BotUser
	if e = s.db.First(&before, "telegram_user_id=?", id).Error; e != nil {
		t.Fatal(e)
	}
	if before.InterfaceLanguage != "ru" {
		t.Fatalf("language default: %q", before.InterfaceLanguage)
	}
	if e = s.CompleteUserBackfill(ctx, id, &UserProfile{Username: "synthetic_user", FirstName: "Тест", LastName: "Профиль"}); e != nil {
		t.Fatal(e)
	}
	var after BotUser
	if e = s.db.First(&after, "telegram_user_id=?", id).Error; e != nil {
		t.Fatal(e)
	}
	if after.Username != "synthetic_user" || after.ProfileUpdatedAt == nil || !after.LastSeenAt.Equal(before.LastSeenAt) || !after.FirstSeenAt.Equal(before.FirstSeenAt) {
		t.Fatal("backfill changed activity or lost profile")
	}
	if e = s.TouchUserProfile(ctx, id, UserProfile{FirstName: "Новое имя", TelegramLanguage: "en"}); e != nil {
		t.Fatal(e)
	}
	if e = s.CompleteUserBackfill(ctx, id, &UserProfile{Username: "stale"}); e != nil {
		t.Fatal(e)
	}
	if e = s.db.First(&after, "telegram_user_id=?", id).Error; e != nil {
		t.Fatal(e)
	}
	if after.Username != "" || after.FirstName != "Новое имя" || after.TelegramLanguage != "en" || after.InterfaceLanguage != "ru" {
		t.Fatal("live profile or preferred language overwritten")
	}
	if _, e = s.InitAdmin(ctx, adminapi.Settings{Version: 1, TikTok: true, Instagram: true, YouTube: true, BatchLimit: 3, UserLimit: 10}); e != nil {
		t.Fatal(e)
	}
	for _, query := range []string{"Новое", "987654401"} {
		result, e := s.AdminUsers(ctx, adminapi.UsersQuery{Search: query, Period: "all", Limit: 10})
		if e != nil {
			t.Fatal(e)
		}
		raw, e := json.Marshal(result)
		if e != nil {
			t.Fatal(e)
		}
		var page struct {
			Items []AdminUser `json:"items"`
		}
		if e = json.Unmarshal(raw, &page); e != nil {
			t.Fatal(e)
		}
		if len(page.Items) != 1 || page.Items[0].TelegramUserID != id || page.Items[0].InterfaceLanguage != "ru" {
			t.Fatalf("profile search mismatch for %q", query)
		}
	}
}
