package bot

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/download"
	"xa4yy_vidsave/internal/link"
)

type stage10Telegram struct {
	stage8Telegram
	uploadMu   sync.Mutex
	uploadSize int64
	uploadHash string
}

func (m *stage10Telegram) Send(item tgbotapi.Chattable) (tgbotapi.Message, error) {
	if v, ok := item.(tgbotapi.VideoConfig); ok {
		if f, ok := v.File.(tgbotapi.FileBytes); ok {
			m.uploadMu.Lock()
			m.uploadSize = int64(len(f.Bytes))
			hash := sha256.Sum256(f.Bytes)
			m.uploadHash = hex.EncodeToString(hash[:])
			m.uploadMu.Unlock()
		}
	}
	return m.stage8Telegram.Send(item)
}

// A legal sparse MP4 free box enlarges the original without expensive
// generation or tens of megabytes of fixture data in the repository.
func padMP4(t *testing.T, path string, target int64) {
	t.Helper()
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		t.Fatal(e)
	}
	padding := target - info.Size()
	if padding < 8 || padding > 1<<32-1 {
		t.Fatal("bad fixture padding", padding)
	}
	header := make([]byte, 8)
	binary.BigEndian.PutUint32(header, uint32(padding))
	copy(header[4:], "free")
	if _, e = f.Write(header); e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(target); e != nil {
		t.Fatal(e)
	}
}
func TestSmartCompressionFanoutPostgres(t *testing.T) {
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
	src := filepath.Join(root, "fixture.mp4")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=480x854:rate=30", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000", "-t", "3", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "0", "-threads", "1", "-c:a", "aac", src)
	if data, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(data))
	}
	padMP4(t, src, 51*download.MiB)
	bin := t.TempDir()
	marker := filepath.Join(root, "calls")
	release := filepath.Join(root, "release")
	script := fmt.Sprintf(`#!/bin/sh
while [ "$#" -gt 0 ]; do if [ "$1" = "-o" ]; then shift; out="$1"; fi; shift; done
file=$(printf '%%s' "$out" | sed 's/%%(ext)s/mp4/g')
printf 'called\n' >> "%s"
while [ ! -f "%s" ]; do sleep 0.02; done
cp --sparse=always "%s" "$file"
printf '%%s\n' "$file"
`, marker, release, src)
	if e := os.WriteFile(filepath.Join(bin, "yt-dlp"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	cfg := &config.Config{SmartQueueEnabled: true, SmartCompressionEnabled: true, SmartQueueTimeout: 5 * time.Second, DownloadExecutionTimeout: 40 * time.Second, MaxDownloadBytes: 200 * download.MiB, DownloadSourceCooldown: time.Second}
	api := &stage10Telegram{}
	b := &Bot{cfg: cfg, store: store, log: zap.NewNop(), sender: &Sender{api: api, log: zap.NewNop(), sleep: func(time.Duration) {}}, downloadGate: newDownloadGate(cfg)}
	p := link.Parsed{Raw: "https://www.tiktok.com/@test/video/123", LinkType: link.TypeTikTok, VideoID: "123"}
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	run := func(chat int64, reply int) {
		wg.Add(1)
		go func() { defer wg.Done(); b.handleDownload(ctx, 42, "group", chat, reply, p) }()
	}
	run(-100, 101)
	eventuallyStage8(t, func() bool { _, e := os.Stat(marker); return e == nil })
	run(-200, 202)
	eventuallyStage8(t, func() bool {
		q := b.smart()
		q.mu.Lock()
		defer q.mu.Unlock()
		j := q.flights["tiktok:123"]
		return j != nil && j.joined == 1
	})
	if e := os.WriteFile(release, []byte("go"), 0600); e != nil {
		t.Fatal(e)
	}
	wg.Wait()
	calls, e := os.ReadFile(marker)
	if e != nil || string(calls) != "called\n" {
		t.Fatal("duplicate download", string(calls), e)
	}
	if len(api.media) != 2 || api.media[0] != (stage8Delivery{-100, 101, false}) || api.media[1] != (stage8Delivery{-200, 202, true}) {
		t.Fatal(api.media)
	}
	if api.uploadSize <= 0 || api.uploadSize > 50*download.MiB {
		t.Fatal("invalid compressed upload size", api.uploadSize)
	}
	row, e := store.Lookup("tiktok:123")
	if e != nil || row.SizeBytes != api.uploadSize || row.SHA256 != api.uploadHash {
		t.Fatal("cache does not reference compressed bytes", row, e)
	}
	report, e := store.Analytics(ctx)
	if e != nil || report.Requests != 2 || report.Success != 2 || report.SharedCache != 1 {
		t.Fatal(report, e)
	}
	metrics := b.ops.Snapshot()
	if metrics.CompressionAttempts != 1 || metrics.CompressionSuccess != 1 || metrics.CompressionFailure != 0 || metrics.CompressionActive != 0 || metrics.CompressionInputBytes != uint64(51*download.MiB) || metrics.CompressionOutputBytes != uint64(api.uploadSize) {
		t.Fatal(metrics)
	}
	if entries, e := os.ReadDir(temp); e != nil || len(entries) != 0 {
		t.Fatal("temporary files leaked", entries, e)
	}
	t.Logf("51 MiB source -> %d bytes; one extraction/encode/upload, two successful deliveries", api.uploadSize)
}
