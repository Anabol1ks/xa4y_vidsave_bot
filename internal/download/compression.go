package download

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Deliberately conservative on a 1-vCPU host. Only oversized files use this.
const maxCompressionDuration = 180.0
const mediaFormats = "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,mpegts,avi,flv"

type probeStream struct {
	Type        string `json:"codec_type"`
	Codec       string `json:"codec_name"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	SAR         string `json:"sample_aspect_ratio"`
	Duration    string `json:"duration"`
	Disposition struct {
		AttachedPic int `json:"attached_pic"`
	} `json:"disposition"`
	SideData []struct {
		Rotation int `json:"rotation"`
	} `json:"side_data_list"`
}
type mediaProbe struct {
	Streams []probeStream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func number(s string) float64 {
	v, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	return v
}
func (p mediaProbe) video() (probeStream, bool) {
	for _, s := range p.Streams {
		if s.Type == "video" && s.Disposition.AttachedPic == 0 {
			return s, true
		}
	}
	return probeStream{}, false
}
func (p mediaProbe) audio() (probeStream, bool) {
	for _, s := range p.Streams {
		if s.Type == "audio" {
			return s, true
		}
	}
	return probeStream{}, false
}
func (s probeStream) aspect() float64 {
	if s.Width <= 0 || s.Height <= 0 {
		return 0
	}
	ratio := float64(s.Width) / float64(s.Height)
	if parts := strings.Split(s.SAR, ":"); len(parts) == 2 {
		a, b := number(parts[0]), number(parts[1])
		if a > 0 && b > 0 {
			ratio *= a / b
		}
	}
	for _, side := range s.SideData {
		if side.Rotation%180 != 0 {
			ratio = 1 / ratio
			break
		}
	}
	return ratio
}

type limitedProbeOutput struct{ buf bytes.Buffer }

func (w *limitedProbeOutput) Write(b []byte) (int, error) {
	if w.buf.Len()+len(b) > 64*1024 {
		return 0, ErrVideoCompression
	}
	return w.buf.Write(b)
}

func inspectVideo(ctx context.Context, path string) (mediaProbe, error) {
	var p mediaProbe
	probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", mediaFormats,
		"-show_entries", "format=duration:stream=codec_type,codec_name,width,height,sample_aspect_ratio,duration:stream_disposition=attached_pic:stream_side_data=rotation", "-of", "json", path)
	configureMediaCommand(cmd)
	var out limitedProbeOutput
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if e := cmd.Run(); e != nil {
		return p, ErrVideoCompression
	}
	if e := json.Unmarshal(out.buf.Bytes(), &p); e != nil || len(p.Streams) > 32 {
		return p, ErrVideoCompression
	}
	return p, nil
}
func closeDuration(a, b float64) bool {
	return a > 0 && b > 0 && math.Abs(a-b) <= math.Max(0.35, math.Min(1.0, a*0.015))
}
func validCompressed(input, output mediaProbe) bool {
	iv, iok := input.video()
	ov, ook := output.video()
	if !iok || !ook || ov.Codec != "h264" || ov.Width > 1280 || ov.Height > 1280 {
		return false
	}
	ia, hasAudio := input.audio()
	oa, outAudio := output.audio()
	if hasAudio != outAudio || (hasAudio && oa.Codec != "aac") {
		return false
	}
	if !closeDuration(number(input.Format.Duration), number(output.Format.Duration)) {
		return false
	}
	// MP4 output must contain an actual video track of the expected length.
	expected := number(iv.Duration)
	if expected == 0 {
		expected = number(input.Format.Duration)
	}
	if !closeDuration(expected, number(ov.Duration)) {
		return false
	}
	if hasAudio && number(ia.Duration) > 0 && !closeDuration(number(ia.Duration), number(oa.Duration)) {
		return false
	}
	a, b := iv.aspect(), ov.aspect()
	return a > 0 && b > 0 && math.Abs(a-b)/a < 0.025
}
func compressionBitrate(duration float64, maxSend int64, hasAudio bool) int64 {
	target := min(CompressionTarget, maxSend*92/100)
	if duration <= 0 || target <= 0 {
		return 0
	}
	audio := int64(0)
	if hasAudio {
		audio = 96000
	}
	return min(6000000, int64(float64(target)*8*0.94/duration)-audio)
}

// CompressVideo creates a distinct MP4 in the same private temp directory.
// It never replaces the source, never truncates to a byte target, and returns
// only after checking size, stream types, display aspect and duration.
func CompressVideo(ctx context.Context, path string, maxSend int64) (string, error) {
	size, e := regularSize(path)
	if e != nil {
		return "", ErrVideoCompression
	}
	if maxSend <= 0 || size > MaxCompressionSource {
		return "", ErrVideoTooLarge
	}
	if size <= maxSend {
		return path, nil
	}
	dir := filepath.Dir(path)
	if !sufficientDisk(dir) || !sufficientMemory() {
		return "", ErrVideoResources
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	input, e := inspectVideo(ctx, path)
	if e != nil {
		return "", e
	}
	video, ok := input.video()
	duration := number(input.Format.Duration)
	if !ok || duration <= 0 || duration > maxCompressionDuration || video.Width < 2 || video.Height < 2 ||
		video.Width > 2560 || video.Height > 2560 || int64(video.Width)*int64(video.Height) > 4000000 ||
		video.aspect() < 0.2 || video.aspect() > 5 {
		return "", ErrVideoCompression
	}
	_, hasAudio := input.audio()
	bitrate := compressionBitrate(duration, maxSend, hasAudio)
	if bitrate < 200000 {
		return "", ErrVideoCompression
	}
	output := filepath.Join(dir, "compressed-stage10.mp4")
	if _, e = os.Lstat(output); !os.IsNotExist(e) {
		return "", ErrVideoCompression
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(output)
		}
	}()
	// Respect rotation via FFmpeg autorotation; scale according to display aspect,
	// even dimensions, no upscale in width, cap either side at 1280 pixels.
	vf := "scale=w='max(2,trunc(min(min(iw,1280),1280*dar)/2)*2)':h='max(2,trunc(ow/dar/2)*2)',setsar=1"
	rate := strconv.FormatInt(bitrate, 10)
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-xerror", "-n", "-protocol_whitelist", "file,pipe", "-format_whitelist", mediaFormats,
		"-threads", "1", "-filter_threads", "1", "-filter_complex_threads", "1", "-i", path,
		"-map", "0:V:0", "-map", "0:a:0?", "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1",
		"-vf", vf, "-fpsmax", "30", "-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-maxrate", rate, "-bufsize", rate,
		"-threads", "1", "-x264-params", "threads=1:lookahead_threads=1", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "96k", "-movflags", "+faststart", output}
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	// Workdir includes the original. Output is bounded by the aggregate guard.
	if e = runBounded(ctx, cmd, dir, max(size, maxSend), size+maxSend); e != nil {
		return "", fmt.Errorf("%w: encode failed", ErrVideoCompression)
	}
	outSize, e := regularSize(output)
	if e != nil || outSize > maxSend {
		return "", ErrVideoCompression
	}
	result, e := inspectVideo(ctx, output)
	if e != nil || !validCompressed(input, result) {
		return "", ErrVideoCompression
	}
	keep = true
	return output, nil
}
