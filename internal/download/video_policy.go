package download

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"xa4yy_vidsave/internal/link"
)

const MiB int64 = 1024 * 1024
const MaxCompressionSource int64 = 200 * MiB
const CompressionTarget int64 = 46 * MiB

var (
	ErrVideoTooLarge    = errors.New("video exceeds size limit")
	ErrVideoResources   = errors.New("insufficient media processing resources")
	ErrVideoCompression = errors.New("video compression unsuccessful")
)

type videoPolicy struct{ maxInput, maxSend int64 }
type videoPolicyKey struct{}

// The caller must hold a smart-queue media slot for the entire pipeline.
func WithVideoPolicy(ctx context.Context, maxInput, maxSend int64) context.Context {
	return context.WithValue(ctx, videoPolicyKey{}, videoPolicy{min(maxInput, MaxCompressionSource), min(maxSend, 50*MiB)})
}
func policyFrom(ctx context.Context) (videoPolicy, bool) {
	p, ok := ctx.Value(videoPolicyKey{}).(videoPolicy)
	return p, ok && p.maxInput > 0 && p.maxSend > 0
}

// Prefer a format with a known/estimated size that fits the delivery budget.
// Unknown sizes are NOT treated as small. Preserve existing selectors as last
// resort. For YouTube, reserve space for the separate audio and MP4 muxing.
func smartYtDlpArgs(args []string, p videoPolicy, platform link.Type) []string {
	out := append([]string(nil), args...)
	budget := min(p.maxSend, CompressionTarget)
	videoBudget := budget * 90 / 100
	audioBudget := budget * 7 / 100
	fit := func(base string, n int64, field string) string { return fmt.Sprintf("%s[%s<=%d]", base, field, n) }
	for i := 0; i+1 < len(out); i++ {
		switch out[i] {
		case "--max-filesize":
			out[i+1] = strconv.FormatInt(p.maxInput, 10)
		case "-f":
			old := out[i+1]
			var picks []string
			for _, field := range []string{"filesize", "filesize_approx"} {
				if platform == link.TypeYouTube {
					picks = append(picks, fit("bv[ext=mp4][vcodec^=avc1][width<=1080]", videoBudget, field)+"+"+fit("ba[ext=m4a]", audioBudget, field), fit("b[ext=mp4][vcodec^=avc1]", budget, field))
				} else {
					picks = append(picks, fit("b[ext=mp4]", budget, field), fit("b", budget, field))
				}
			}
			out[i+1] = strings.Join(append(picks, old), "/")
		}
	}
	return out
}

func regularSize(path string) (int64, error) {
	info, e := os.Lstat(path)
	if e != nil {
		return 0, e
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return 0, ErrVideoCompression
	}
	return info.Size(), nil
}

// Bound each file and combined working set. During a mux the source streams
// and final file coexist. No recursive traversal or following symlinks.
func dirWithinBudget(dir string, perFile, total int64) bool {
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) > 32 {
		return false
	}
	var n int64
	for _, entry := range entries {
		info, e := entry.Info()
		if e != nil || !info.Mode().IsRegular() || info.Size() > perFile {
			return false
		}
		n += info.Size()
		if n > total {
			return false
		}
	}
	return true
}

// Polling is a resource guard, not a byte-perfect kernel quota. Exact size is
// checked again after the process exits. Kill the isolated process group on
// timeout/budget breach (including yt-dlp's ffmpeg child).
func runBounded(ctx context.Context, cmd *exec.Cmd, dir string, perFile, total int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	configureMediaCommand(cmd)
	if e := cmd.Start(); e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case e := <-done:
			if !dirWithinBudget(dir, perFile, total) {
				return ErrVideoTooLarge
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return e
		case <-ctx.Done():
			// CommandContext also cancels; wait until pipes and process are reaped.
			_ = cmd.Cancel()
			<-done
			return ctx.Err()
		case <-tick.C:
			if !dirWithinBudget(dir, perFile, total) {
				_ = cmd.Cancel()
				<-done
				return ErrVideoTooLarge
			}
		}
	}
}

func safeFinalVideo(stdout, dir string) (string, error) {
	path := finalFilePath(stdout, dir)
	if path == "" || filepath.Dir(path) != dir {
		return "", ErrVideoNotFound
	}
	name := filepath.Base(path)
	if !strings.HasPrefix(name, "video.") || strings.Contains(name, ".part") || strings.HasSuffix(name, ".ytdl") {
		return "", ErrVideoNotFound
	}
	if _, e := regularSize(path); e != nil {
		return "", e
	}
	return path, nil
}
