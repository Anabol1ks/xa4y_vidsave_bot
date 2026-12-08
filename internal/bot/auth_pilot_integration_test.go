package bot

import (
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/link"
	"xa4yy_vidsave/internal/storage"
)

// Only synthetic media/credentials. Public success must not touch the session
// or public cache. Login-only failure attempts a missing session once.
func TestAuthPilotIsolationPostgres(t *testing.T) {
	store := stage8Storage(t)
	root := t.TempDir()
	src := filepath.Join(root, "fixture.jpg")
	f, e := os.Create(src)
	if e != nil {
		t.Fatal(e)
	}
	if e = jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 16, 24)), nil); e != nil {
		f.Close()
		t.Fatal(e)
	}
	f.Close()
	t.Setenv("FIXTURE", src)
	bin := t.TempDir()
	calls := filepath.Join(root, "calls")
	t.Setenv("CALLS", calls)
	script := `#!/bin/sh
echo call >> "$CALLS"
while [ "$#" -gt 0 ]; do
 case "$1" in
 --directory) shift;out="$1";;
 --cookies) echo 'unexpected auth invocation' >&2;exit 1;;
 esac
 shift
done
if [ "$MODE" = "login" ]; then echo '[instagram][error] HttpError: 401 Unauthorized' >&2;exit 1;fi
cp "$FIXTURE" "$out/01.jpg"
echo 'VIDSAVE_ITEM|1|1|jpg|ABC'
`
	if e = os.WriteFile(filepath.Join(bin, "gallery-dl"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	cfg := &config.Config{SmartQueueEnabled: true, AuthPilotEnabled: true, AuthPilotInstagram: true, AdminTelegramIDs: map[int64]struct{}{42: {}}, AuthPilotSources: map[string]struct{}{"instagram-p:ABC": {}}, SmartQueueTimeout: 5 * time.Second, DownloadExecutionTimeout: 20 * time.Second, DownloadSourceCooldown: time.Nanosecond, MaxDownloadBytes: 200 * 1024 * 1024}
	api := &instagramTelegram{}
	b := &Bot{cfg: cfg, store: store, log: zap.NewNop(), sender: &Sender{api: api, log: zap.NewNop(), sleep: func(time.Duration) {}}, downloadGate: newDownloadGate(cfg)}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, e := link.Parse("https://www.instagram.com/p/ABC/", nil)
	if e != nil {
		t.Fatal(e)
	}
	key, raw, _, ok := b.approvedPilotSource(42, 42, "private", p)
	if !ok {
		t.Fatal("pilot not authorized")
	}
	missing := filepath.Join(root, "missing.cookies")
	t.Setenv("MODE", "public")
	b.handleAuthPilot(ctx, 42, 42, 101, p, key, raw, missing)
	if len(api.deliveries) != 1 || api.deliveries[0].Chat != 42 || api.deliveries[0].Cached {
		t.Fatal(api.deliveries)
	}
	if b.ops.AuthPilotAttempts.Load() != 0 || b.ops.AuthPilotPublic.Load() != 1 {
		t.Fatal(b.ops.Snapshot())
	}
	if _, e = store.LookupInstagramPost("instagram-post:ABC"); e != storage.ErrNotFound {
		t.Fatal("public cache populated", e)
	}
	if _, e = store.Lookup("instagram:ABC"); e != storage.ErrNotFound {
		t.Fatal("video cache populated", e)
	}
	// Different queue namespace to avoid the public rate gate in this fixture.
	t.Setenv("MODE", "login")
	b.handleAuthPilot(ctx, 42, 42, 102, p, key+":second", raw, missing)
	if len(api.deliveries) != 1 || b.ops.AuthPilotAttempts.Load() != 1 || b.ops.AuthPilotFailures.Load() != 1 {
		t.Fatal(api.deliveries, b.ops.Snapshot())
	}
	if got, e := os.ReadFile(calls); e != nil || string(got) != "call\ncall\n" {
		t.Fatal("unexpected extractor calls", string(got), e)
	}
	if entries, e := os.ReadDir(temp); e != nil || len(entries) != 0 {
		t.Fatal("temp leak", entries, e)
	}
}
