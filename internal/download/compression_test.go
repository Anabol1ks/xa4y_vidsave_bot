package download

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/link"
)

func TestSmartVideoSelection(t *testing.T) {
	for _, platform := range []link.Type{link.TypeTikTok, link.TypeInstagram, link.TypeYouTube} {
		legacy := ytDlpArgs("https://example.com", "/tmp/video.%(ext)s", "", platform)
		smart := smartYtDlpArgs(legacy, videoPolicy{maxInput: 200 * MiB, maxSend: 50 * MiB}, platform)
		if !hasArgPair(smart, "--max-filesize", "209715200") || !hasArgPair(legacy, "--max-filesize", "50M") {
			t.Fatal(smart, legacy)
		}
		var old, selected string
		for i, v := range legacy {
			if v == "-f" {
				old = legacy[i+1]
			}
		}
		for i, v := range smart {
			if v == "-f" {
				selected = smart[i+1]
			}
		}
		if !strings.HasSuffix(selected, "/"+old) || !strings.Contains(selected, "[filesize<=") || !strings.Contains(selected, "[filesize_approx<=") {
			t.Fatal(selected)
		}
		if platform == link.TypeYouTube && !hasArgPair(smart, "--match-filter", "duration <= 180 & !is_live") {
			t.Fatal(smart)
		}
	}
}
func TestSmartExtractionRejectsPartialAndOversize(t *testing.T) {
	if !sufficientDisk(os.TempDir()) {
		t.Skip("requires Linux and 2 GiB free")
	}
	for _, test := range []struct {
		name, body string
		want       error
	}{
		{"partial", "printf partial > \"$file.part\"; printf '%s\\n' \"$file.part\"", ErrVideoNotFound},
		{"unreported", "printf data > \"$file\"", ErrVideoNotFound},
		{"oversize", "truncate -s 2097152 \"$file\"; printf '%s\\n' \"$file\"", ErrVideoTooLarge},
		{"ok", "printf media > \"$file\"; printf '%s\\n' \"$file\"", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			bin := t.TempDir()
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			script := "#!/bin/sh\nwhile [ \"$#\" -gt 0 ]; do if [ \"$1\" = \"-o\" ]; then shift; out=\"$1\"; fi; shift; done\nfile=$(printf '%s' \"$out\" | sed 's/%(ext)s/mp4/g')\n" + test.body + "\n"
			if e := os.WriteFile(filepath.Join(bin, "yt-dlp"), []byte(script), 0700); e != nil {
				t.Fatal(e)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			ctx := WithVideoPolicy(context.Background(), MiB, MiB)
			r, e := DownloadVideoWithProgress(ctx, "https://www.tiktok.com/@test/video/123", "", link.TypeTikTok, zap.NewNop(), nil)
			if !errors.Is(e, test.want) {
				t.Fatalf("err=%v want=%v", e, test.want)
			}
			if e == nil {
				if r == nil {
					t.Fatal("missing result")
				}
				os.RemoveAll(filepath.Dir(r.FilePath))
			}
			if entries, e := os.ReadDir(tmp); e != nil || len(entries) != 0 {
				t.Fatal("temporary directory leak", entries, e)
			}
		})
	}
}
func TestBoundedCommandCancellation(t *testing.T) {
	if _, e := exec.LookPath("sh"); e != nil {
		t.Skip("requires shell")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", "sleep 30")
	before := time.Now()
	if e := runBounded(ctx, cmd, dir, MiB, MiB); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
	if time.Since(before) > 4*time.Second {
		t.Fatal("process did not stop promptly")
	}
}
func requireRealFFmpeg(t *testing.T) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(bin); e != nil {
			if os.Getenv("VIDSAVE_REQUIRE_FFMPEG") == "1" {
				t.Fatal(e)
			}
			t.Skip("requires real FFmpeg and ffprobe")
		}
	}
	if !sufficientDisk(os.TempDir()) || !sufficientMemory() {
		if os.Getenv("VIDSAVE_REQUIRE_FFMPEG") == "1" {
			t.Fatal("insufficient test resources")
		}
		t.Skip("requires Linux resource accounting")
	}
}
func TestRealVideoCompression(t *testing.T) {
	requireRealFFmpeg(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "video.mp4")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=480x854:rate=30", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000", "-t", "6", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "0", "-threads", "1", "-c:a", "aac", src)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	initial, e := regularSize(src)
	if e != nil || initial <= 2*MiB {
		t.Fatal("fixture too small", initial, e)
	}
	same, e := CompressVideo(ctx, src, 50*MiB)
	if e != nil || same != src {
		t.Fatal("small video must be untouched", same, e)
	}
	out, e := CompressVideo(ctx, src, 2*MiB)
	if e != nil {
		t.Fatal(e)
	}
	final, e := regularSize(out)
	if e != nil || final > 2*MiB || out == src {
		t.Fatal(final, out, e)
	}
	if size, e := regularSize(src); e != nil || size != initial {
		t.Fatal("original changed")
	}
	p, e := inspectVideo(ctx, out)
	if e != nil {
		t.Fatal(e)
	}
	v, ok := p.video()
	a, aok := p.audio()
	if !ok || !aok || v.Codec != "h264" || a.Codec != "aac" || v.Height <= v.Width || !closeDuration(6, number(p.Format.Duration)) {
		t.Fatal(p)
	}
	// Decode all frames, not just container metadata.
	if data, e := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-xerror", "-threads", "1", "-i", out, "-f", "null", "-").CombinedOutput(); e != nil {
		t.Fatal(e, string(data))
	}
	t.Logf("real compressed %d -> %d bytes; duration %s", initial, final, p.Format.Duration)
}
func TestCompressionRejectsTruncationAndMissingAudio(t *testing.T) {
	v := probeStream{Type: "video", Codec: "h264", Width: 720, Height: 1280, SAR: "1:1", Duration: "20"}
	a := probeStream{Type: "audio", Codec: "aac", Duration: "20"}
	src := mediaProbe{Streams: []probeStream{v, a}}
	src.Format.Duration = "20"
	out := src
	if !validCompressed(src, out) {
		t.Fatal("valid output rejected")
	}
	out.Streams = []probeStream{v}
	if validCompressed(src, out) {
		t.Fatal("missing audio accepted")
	}
	out.Streams = []probeStream{v, a}
	out.Streams[0].Duration = "10"
	if validCompressed(src, out) {
		t.Fatal("truncated video accepted")
	}
	out.Streams = []probeStream{v, a}
	out.Streams[0].Width = 1280
	out.Streams[0].Height = 720
	if validCompressed(src, out) {
		t.Fatal("wrong aspect accepted")
	}
}
