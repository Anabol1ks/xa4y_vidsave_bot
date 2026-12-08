package download

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"xa4yy_vidsave/internal/link"
	"xa4yy_vidsave/internal/operations"
)

const MaxInstagramItems = 20
const maxInstagramBytes int64 = 80 * MiB

var ErrInstagramIncomplete = errors.New("Instagram post incomplete or unsupported")
var ErrInstagramTooMany = errors.New("Instagram post exceeds item limit")

type InstagramItem struct {
	Kind string
	Path string
}
type InstagramResult struct {
	Dir   string
	Items []InstagramItem
}

func (r *InstagramResult) Cleanup() {
	if r != nil && r.Dir != "" {
		_ = os.RemoveAll(r.Dir)
	}
}

var igFile = regexp.MustCompile(`^([0-9]{2})\.(jpg|jpeg|png|mp4)$`)

// A single extraction/download invocation prints expected item metadata,
// and all files must match it. Fail closed if count/order are inconsistent.
func DownloadInstagramPost(ctx context.Context, raw, proxy string) (result *InstagramResult, err error) {
	p, e := link.Parse(raw, nil)
	if e != nil || !p.IsInstagramPost {
		return nil, ErrInstagramIncomplete
	}
	if c := operations.FromContext(ctx); c != nil {
		defer func() { c.ObserveExtractor("gallery-dl-post", "instagram", err == nil && result != nil) }()
	}
	if !sufficientDisk(os.TempDir()) || !sufficientMemory() {
		return nil, ErrVideoResources
	}
	dir, e := os.MkdirTemp("", "vidsave_instagram_*")
	if e != nil {
		return nil, e
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dir)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	args := []string{"--config-ignore", "--no-input", "--no-colors", "--no-mtime", "--retries", "0", "--http-timeout", "10",
		"--directory", dir, "--filename", "{num:02}.{extension}", "--range", "1-21", "--filesize-max", "52428800",
		"--Print", "prepare:VIDSAVE_ITEM|{num}|{count}|{extension}|{post_shortcode}",
		"-o", "extractor.instagram.videos=merged", "-o", "extractor.instagram.audio=false", "-o", "extractor.instagram.previews=false", "-o", "extractor.instagram.order-files=asc"}
	if proxy != "" {
		args = append(args, "--proxy", proxy)
	}
	args = append(args, "https://www.instagram.com/p/"+p.VideoID+"/")
	if session, ok := approvedSessionFrom(ctx, link.TypeInstagram); ok {
		jar, clean, e := copyApprovedSession(session, link.TypeInstagram)
		if e != nil {
			return nil, e
		}
		defer clean()
		args = append(args[:len(args)-1], append([]string{"--cookies", jar}, args[len(args)-1])...)
	}
	cmd := exec.CommandContext(ctx, "gallery-dl", args...)
	var stdout, stderr progressWriter
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	e = runBounded(ctx, cmd, dir, 50*MiB, maxInstagramBytes)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(e, ErrVideoTooLarge) {
		return nil, e
	}
	diagnostics := strings.ToLower(stderr.diagnostic() + " " + stdout.diagnostic())
	if strings.Contains(diagnostics, "certain audiences") || strings.Contains(diagnostics, "age-restricted") || strings.Contains(diagnostics, "region locked") || strings.Contains(diagnostics, "blocked from accessing") {
		return nil, ErrYtDlpRestricted
	}
	if explicitLoginRequired(stderr.diagnostic()) {
		return nil, errors.Join(ErrYtDlpAuth, ErrLoginRequired)
	}
	switch {
	case strings.Contains(diagnostics, "401 unauthorized"), strings.Contains(diagnostics, "redirect to login"), strings.Contains(diagnostics, "login required"), strings.Contains(diagnostics, "authentication required"):
		return nil, ErrYtDlpAuth
	case strings.Contains(diagnostics, "private account"), strings.Contains(diagnostics, "private post"):
		return nil, ErrYtDlpPrivate
	case strings.Contains(diagnostics, "429 too many requests"), strings.Contains(diagnostics, "http error 429"), strings.Contains(diagnostics, "rate limit"):
		return nil, ErrYtDlpRateLimited
	}
	if e != nil {
		return nil, e
	}
	if strings.Contains(diagnostics, "missing media") || strings.Contains(diagnostics, "[error]") || strings.Contains(diagnostics, "failed to download") {
		return nil, ErrInstagramIncomplete
	}
	items, e := instagramManifest(stdout.diagnostic(), dir, p.VideoID)
	if e != nil {
		return nil, e
	}
	for _, item := range items {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if e = validateInstagramItem(ctx, item); e != nil {
			return nil, e
		}
	}
	keep = true
	return &InstagramResult{Dir: dir, Items: items}, nil
}

func instagramManifest(output, dir, shortcode string) ([]InstagramItem, error) {
	expected := 0
	files := map[int]InstagramItem{}
	for _, line := range strings.Split(output, "\n") {
		if !strings.HasPrefix(line, "VIDSAVE_ITEM|") {
			continue
		}
		parts := strings.Split(strings.TrimSpace(line), "|")
		if len(parts) != 5 || parts[4] != shortcode {
			return nil, ErrInstagramIncomplete
		}
		num, e := strconv.Atoi(parts[1])
		count, ce := strconv.Atoi(parts[2])
		if e != nil || ce != nil || num < 1 || count < 1 || num > count {
			return nil, ErrInstagramIncomplete
		}
		if count > MaxInstagramItems {
			return nil, ErrInstagramTooMany
		}
		if expected != 0 && expected != count {
			return nil, ErrInstagramIncomplete
		}
		expected = count
		if _, ok := files[num]; ok {
			return nil, ErrInstagramIncomplete
		}
		name := fmt.Sprintf("%02d.%s", num, parts[3])
		if !igFile.MatchString(name) {
			return nil, ErrInstagramIncomplete
		}
		kind := "photo"
		if parts[3] == "mp4" {
			kind = "video"
		}
		files[num] = InstagramItem{Kind: kind, Path: filepath.Join(dir, name)}
	}
	if expected == 0 || len(files) != expected {
		return nil, ErrInstagramIncomplete
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != expected {
		return nil, ErrInstagramIncomplete
	}
	result := make([]InstagramItem, 0, expected)
	var total int64
	for i := 1; i <= expected; i++ {
		item, ok := files[i]
		if !ok {
			return nil, ErrInstagramIncomplete
		}
		size, e := regularSize(item.Path)
		if e != nil {
			return nil, ErrInstagramIncomplete
		}
		if size > 50*MiB || (item.Kind == "photo" && size > 10*MiB) {
			return nil, ErrVideoTooLarge
		}
		total += size
		if total > maxInstagramBytes {
			return nil, ErrVideoTooLarge
		}
		result = append(result, item)
	}
	return result, nil
}

func validateInstagramItem(ctx context.Context, item InstagramItem) error {
	if item.Kind == "photo" {
		f, e := os.Open(item.Path)
		if e != nil {
			return ErrInstagramIncomplete
		}
		defer f.Close()
		conf, format, e := image.DecodeConfig(io.LimitReader(f, 10*MiB))
		if e != nil || (format != "jpeg" && format != "png") || conf.Width < 1 || conf.Height < 1 ||
			int64(conf.Width)+int64(conf.Height) > 10000 || conf.Width > 20*conf.Height || conf.Height > 20*conf.Width ||
			int64(conf.Width)*int64(conf.Height) > 8000000 {
			return ErrInstagramIncomplete
		}
		// Decode the entire bounded image; header alone cannot establish integrity.
		if _, e = f.Seek(0, 0); e != nil {
			return ErrInstagramIncomplete
		}
		if _, _, e = image.Decode(io.LimitReader(f, 10*MiB)); e != nil {
			return ErrInstagramIncomplete
		}
		return nil
	}
	f, e := os.Open(item.Path)
	if e != nil {
		return ErrInstagramIncomplete
	}
	header := make([]byte, 12)
	_, e = io.ReadFull(f, header)
	f.Close()
	if e != nil || string(header[4:8]) != "ftyp" {
		return ErrInstagramIncomplete
	}
	probe, e := inspectVideo(ctx, item.Path)
	if e != nil {
		return ErrInstagramIncomplete
	}
	v, ok := probe.video()
	if !ok || v.Codec != "h264" || number(probe.Format.Duration) <= 0 {
		return ErrInstagramIncomplete
	}
	if a, ok := probe.audio(); ok && a.Codec != "aac" {
		return ErrInstagramIncomplete
	}
	return nil
}
