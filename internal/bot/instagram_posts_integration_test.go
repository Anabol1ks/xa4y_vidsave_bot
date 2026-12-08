package bot

import (
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/link"
)

func TestInstagramPostFanoutPostgres(t *testing.T) {
	store := stage8Storage(t)
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(bin); e != nil {
			if os.Getenv("VIDSAVE_REQUIRE_FFMPEG") == "1" {
				t.Fatal(e)
			}
			t.Skip("requires FFmpeg")
		}
	}
	root := t.TempDir()
	photo := filepath.Join(root, "fixture.jpg")
	video := filepath.Join(root, "fixture.mp4")
	f, e := os.Create(photo)
	if e != nil {
		t.Fatal(e)
	}
	if e = jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 64, 96)), nil); e != nil {
		f.Close()
		t.Fatal(e)
	}
	f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=128x192:rate=15", "-t", "1", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-threads", "1", video)
	if data, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(data))
	}
	bin := t.TempDir()
	marker := filepath.Join(root, "calls")
	release := filepath.Join(root, "release")
	script := fmt.Sprintf(`#!/bin/sh
while [ "$#" -gt 0 ]; do if [ "$1" = "--directory" ]; then shift; out="$1"; fi; shift; done
printf 'called\n' >> "%s"
while [ ! -f "%s" ]; do sleep 0.02; done
cp "%s" "$out/01.jpg"
cp "%s" "$out/02.mp4"
cp "%s" "$out/03.jpg"
echo 'VIDSAVE_ITEM|1|3|jpg|ABC'
echo 'VIDSAVE_ITEM|2|3|mp4|ABC'
echo 'VIDSAVE_ITEM|3|3|jpg|ABC'
`, marker, release, photo, video, photo)
	if e = os.WriteFile(filepath.Join(bin, "gallery-dl"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	cfg := &config.Config{SmartQueueEnabled: true, InstagramPostsEnabled: true, SmartQueueTimeout: 5 * time.Second, DownloadExecutionTimeout: 30 * time.Second, MaxDownloadBytes: 200 * 1024 * 1024, DownloadSourceCooldown: time.Second}
	api := &instagramTelegram{}
	b := &Bot{cfg: cfg, store: store, log: zap.NewNop(), sender: &Sender{api: api, log: zap.NewNop(), sleep: func(time.Duration) {}}, downloadGate: newDownloadGate(cfg)}
	p, e := link.Parse("https://www.instagram.com/p/ABC/?img_index=2", nil)
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	run := func(chat int64, reply int) {
		wg.Add(1)
		go func() { defer wg.Done(); b.handleInstagramPost(ctx, 42, "group", chat, reply, p) }()
	}
	run(-100, 101)
	eventuallyStage8(t, func() bool { _, e := os.Stat(marker); return e == nil })
	run(-200, 202)
	eventuallyStage8(t, func() bool {
		q := b.smart()
		q.mu.Lock()
		defer q.mu.Unlock()
		j := q.flights["instagram-post:ABC"]
		return j != nil && j.joined == 1
	})
	if e = os.WriteFile(release, []byte("go"), 0600); e != nil {
		t.Fatal(e)
	}
	wg.Wait()
	calls, e := os.ReadFile(marker)
	if e != nil || string(calls) != "called\n" {
		t.Fatal("duplicate extraction", string(calls), e)
	}
	if len(api.deliveries) != 2 || api.deliveries[0].Chat != -100 || api.deliveries[0].Cached || api.deliveries[1].Chat != -200 || !api.deliveries[1].Cached {
		t.Fatal(api.deliveries)
	}
	for _, d := range api.deliveries {
		if fmt.Sprint(d.Kinds) != "[photo video photo]" {
			t.Fatal(d)
		}
	}
	ids, e := store.LookupInstagramPost("instagram-post:ABC")
	if e != nil || len(ids) != 3 || ids[1].Kind != "video" {
		t.Fatal(ids, e)
	}
	run(-300, 303)
	wg.Wait()
	if len(api.deliveries) != 3 || !api.deliveries[2].Cached || api.statuses != 2 || api.deletes != 2 {
		t.Fatal(api.deliveries, api.statuses, api.deletes)
	}
	report, e := store.Analytics(ctx)
	if e != nil || report.Requests != 3 || report.Success != 3 || report.SharedCache != 1 {
		t.Fatal(report, e)
	}
	history, e := store.OperationalHistory(ctx)
	if e != nil || history.InstagramPostCacheRows != 1 || history.VideoCacheRows != 0 || history.PhotoCacheRows != 0 {
		t.Fatal(history, e)
	}
	if entries, e := os.ReadDir(temp); e != nil || len(entries) != 0 {
		t.Fatal("temporary files leaked", entries, e)
	}
}
