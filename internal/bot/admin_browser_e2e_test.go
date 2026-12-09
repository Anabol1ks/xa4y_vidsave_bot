package bot

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
	"xa4yy_vidsave/internal/adminapi"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/storage"
)

// Test-only end-to-end harness: real Go handler, disposable PostgreSQL schema,
// static Vite build and a real browser. Never connects to Telegram or production.
func TestAdminBrowserE2E(t *testing.T) {
	if os.Getenv("VIDSAVE_ADMIN_BROWSER_E2E") != "1" {
		t.Skip("browser smoke runs in frontend CI")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dsn := os.Getenv("VIDSAVE_TEST_DATABASE_URL")
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/vidsave_test" {
		t.Fatal("requires local disposable vidsave_test database")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("admin_e2e_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{schema}.Sanitize()
	defer func() {
		c, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if _, e := conn.Exec(c, "DROP SCHEMA IF EXISTS "+identifier+" CASCADE"); e != nil {
			t.Error(e)
		}
		_ = conn.Close(c)
	}()
	if _, err = conn.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	store, err := storage.New(u.String(), zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	const owner int64 = 987654321
	const token = "12345:synthetic-browser-test-token"
	cfg := &config.Config{
		SmartQueueEnabled: true, BatchLinksEnabled: true,
		TikTokPhotosEnabled: true,
		AdminTelegramIDs: map[int64]struct{}{owner: {}},
	}
	b := &Bot{cfg: cfg, log: zap.NewNop(), store: store, startedAt: time.Now()}
	provider, err := b.InitAdmin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.TouchUser(ctx, owner); err != nil {
		t.Fatal(err)
	}
	for _, event := range []storage.MediaRequest{
		{TelegramUserID: owner, Platform: "tiktok", ChatKind: "private", Status: "success", CacheKind: "source", DurationMS: 200},
		{TelegramUserID: owner, Platform: "instagram", ChatKind: "private", Status: "internal_error", CacheKind: "none", DurationMS: 500},
	} {
		if err = store.RecordRequest(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	row := storage.MediaCache{SourceKey: "tiktok:stage13-browser-fixture", TgFileID: "synthetic-only", SHA256: "synthetic-only", SizeBytes: 123}
	if err = store.Save(&row); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs("../../frontend")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, "dist", "index.html")); err != nil {
		t.Fatal("build frontend first:", err)
	}

	mux := http.NewServeMux()
	srv := httptest.NewUnstartedServer(mux)
	origin := "https://" + srv.Listener.Addr().String()
	api, err := adminapi.New(adminapi.Options{BotToken: token, Origin: origin, Owners: cfg.AdminTelegramIDs, Provider: provider})
	if err != nil {
		srv.Close()
		t.Fatal(err)
	}
	mux.Handle(adminapi.Prefix+"/", api)
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join(root, "dist"))))
	srv.StartTLS()
	defer srv.Close()

	cmd := exec.CommandContext(ctx, "node", "node_modules/@playwright/test/cli.js", "test", "--config=playwright.e2e.config.ts")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"XA4Y_E2E_ORIGIN="+origin,
		"XA4Y_E2E_INIT_DATA="+browserTestInitData(owner, token),
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("browser smoke failed: %v\n%s", err, output)
	}
	t.Log(string(output))
	// Independently confirm persisted state and cache mutation after browser
	// operations, not just a successful UI notification.
	state, err := store.InitAdmin(ctx, b.adminDefaults())
	if err != nil || !state.Maintenance || state.Version != 2 || !b.currentAdminSettings().Maintenance {
		t.Fatalf("settings were not persisted and published: %+v %v", state, err)
	}
	if _, err = store.Lookup(row.SourceKey); err != storage.ErrNotFound {
		t.Fatalf("cache row must be absent: %v", err)
	}
}

func browserTestInitData(owner int64, token string) string {
	v := url.Values{
		"auth_date": {fmt.Sprint(time.Now().Unix())},
		"user": {fmt.Sprintf("{\"id\":%d}", owner)},
		"query_id": {"browser-smoke-fixture"},
	}
	parts := make([]string, 0, len(v))
	for key, values := range v {
		parts = append(parts, key+"="+values[0])
	}
	sort.Strings(parts)
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(token))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	mac.Write([]byte(strings.Join(parts, "\n")))
	v.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	return v.Encode()
}
