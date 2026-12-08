package bot

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/download"
)

func TestCompressionGate(t *testing.T) {
	b := &Bot{cfg: &config.Config{SmartCompressionEnabled: true, MaxDownloadBytes: 200 * download.MiB}, log: zap.NewNop()}
	if b.compressionEnabled() {
		t.Fatal("must require smart queue")
	}
	b.cfg.SmartQueueEnabled = true
	if !b.compressionEnabled() {
		t.Fatal("enabled flag ignored")
	}
	free, e := b.acquireCompression(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if release, e := b.acquireCompression(ctx); e == nil {
		release()
		t.Fatal("two encoders acquired")
	}
	if b.ops.CompressionActive.Load() != 1 {
		t.Fatal("active count")
	}
	free()
	release, e := b.acquireCompression(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	release()
	if b.ops.CompressionActive.Load() != 0 {
		t.Fatal("slot leak")
	}
}
func TestSmallVideoPreparationNoEncode(t *testing.T) {
	b := &Bot{cfg: &config.Config{SmartQueueEnabled: true, SmartCompressionEnabled: true, MaxDownloadBytes: 200 * download.MiB}, log: zap.NewNop()}
	path := filepath.Join(t.TempDir(), "video.mp4")
	if e := os.WriteFile(path, []byte("small fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	r := &download.VideoResult{FilePath: path}
	got, e := b.prepareSmartVideo(context.Background(), r)
	if e != nil || got != r || b.ops.CompressionAttempts.Load() != 0 {
		t.Fatal(got, e)
	}
	if _, e = os.Stat(path); e != nil {
		t.Fatal("input deleted", e)
	}
}
func TestCompressionFailureCleansDirectory(t *testing.T) {
	b := &Bot{cfg: &config.Config{SmartQueueEnabled: true, SmartCompressionEnabled: true, MaxDownloadBytes: 200 * download.MiB}, log: zap.NewNop()}
	root := t.TempDir()
	dir := filepath.Join(root, "job")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "video.mp4")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(51 * download.MiB); e != nil {
		t.Fatal(e)
	}
	f.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, e := b.prepareSmartVideo(ctx, &download.VideoResult{FilePath: path})
	if got != nil || e == nil {
		t.Fatal("canceled job accepted")
	}
	if _, e = os.Stat(dir); !os.IsNotExist(e) {
		t.Fatal("directory not cleaned", e)
	}
	if b.ops.CompressionAttempts.Load() != 1 || b.ops.CompressionFailure.Load() != 1 || b.ops.CompressionActive.Load() != 0 {
		t.Fatal(b.ops.Snapshot())
	}
}
