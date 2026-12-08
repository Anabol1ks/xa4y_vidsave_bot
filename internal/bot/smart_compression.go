package bot

import (
	"context"
	"os"
	"time"

	"xa4yy_vidsave/internal/download"
)

func (b *Bot) compressionEnabled() bool {
	return b.cfg != nil && b.cfg.SmartQueueEnabled && b.cfg.SmartCompressionEnabled
}
func (b *Bot) videoSendLimit() int64 {
	return min(b.cfg.MaxDownloadBytes, int64(telegramMaxFileSize))
}
func (b *Bot) acquireCompression(ctx context.Context) (func(), error) {
	b.compressionOnce.Do(func() { b.compressionSlot = make(chan struct{}, 1) })
	select {
	case <-ctx.Done():
		return nil, download.ErrVideoCompression
	case b.compressionSlot <- struct{}{}:
		if ctx.Err() != nil {
			<-b.compressionSlot
			return nil, download.ErrVideoCompression
		}
		b.ops.CompressionActive.Add(1)
		return func() { b.ops.CompressionActive.Add(-1); <-b.compressionSlot }, nil
	}
}

// Only called by a smart-queue leader while holding a global media slot.
// Failed preparation owns cleanup; successful preparation leaves one directory
// for the existing handler defer, hashing and Telegram file-ID publication.
func (b *Bot) prepareSmartVideo(ctx context.Context, r *download.VideoResult) (*download.VideoResult, error) {
	if r == nil || r.FilePath == "" {
		return nil, download.ErrVideoNotFound
	}
	keep := false
	defer func() {
		if !keep {
			cleanup(r.FilePath, b.log)
		}
	}()
	info, e := os.Stat(r.FilePath)
	if e != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, download.ErrVideoCompression
	}
	if info.Size() > min(b.cfg.MaxDownloadBytes, download.MaxCompressionSource) {
		return nil, download.ErrVideoTooLarge
	}
	if info.Size() <= b.videoSendLimit() {
		keep = true
		return r, nil
	}
	// Count eligible compression requests even if they time out waiting.
	b.ops.CompressionAttempts.Add(1)
	success := false
	defer func() {
		if !success {
			b.ops.CompressionFailure.Add(1)
		}
	}()
	wait, cancel := context.WithTimeout(ctx, 45*time.Second)
	release, e := b.acquireCompression(wait)
	cancel()
	if e != nil {
		return nil, e
	}
	defer release()
	started := time.Now()
	out, e := download.CompressVideo(ctx, r.FilePath, b.videoSendLimit())
	b.ops.CompressionTime.Observe(time.Since(started))
	if e != nil {
		return nil, e
	}
	stat, e := os.Stat(out)
	if e != nil || stat.Size() <= 0 || stat.Size() > b.videoSendLimit() {
		return nil, download.ErrVideoCompression
	}
	b.ops.CompressionInputBytes.Add(uint64(info.Size()))
	b.ops.CompressionOutputBytes.Add(uint64(stat.Size()))
	b.ops.CompressionSuccess.Add(1)
	success = true
	keep = true
	return &download.VideoResult{FilePath: out}, nil
}
