package download

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xa4yy_vidsave/internal/link"
)

var ErrLoginRequired = errors.New("explicit login required")
var ErrSessionUnavailable = errors.New("approved session unavailable")

// LoginRequired is a subset of auth errors. Challenges, restrictions,
// throttling and generic cookie suggestions are deliberately not eligible.
func explicitLoginRequired(s string) bool {
	s = strings.ToLower(s)
	for _, x := range []string{"private", "restricted", "certain audiences", "some audiences", "age-restrict", "region", "country", "blocked", "access denied", "403 forbidden", "http error 403", "429", "rate limit", "rate-limit", "too many requests", "not a bot", "sign in to confirm", "verification required", "verify you are", "captcha", "challenge", "checkpoint", "unusual activity", "timed out", "connection reset", "network failure", "not available", "unavailable"} {
		if strings.Contains(s, x) {
			return false
		}
	}
	for _, x := range []string{"login required", "log in for access", "sign in to view", "authentication required", "redirect to login", "401 unauthorized", "http error 401"} {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// A session is only selected inside the owner-only pilot and for one exact
// approved source. The runtime never accesses a browser profile or logs it.
type approvedSession struct {
	platform link.Type
	path     string
}
type approvedSessionKey struct{}
type anonymousPilotKey struct{}

func WithAnonymousPilot(ctx context.Context) context.Context {
	return context.WithValue(ctx, anonymousPilotKey{}, true)
}
func anonymousPilot(ctx context.Context) bool {
	v, _ := ctx.Value(anonymousPilotKey{}).(bool)
	return v
}

func WithApprovedSession(ctx context.Context, platform link.Type, path string) context.Context {
	return context.WithValue(ctx, approvedSessionKey{}, approvedSession{platform, path})
}
func approvedSessionFrom(ctx context.Context, platform link.Type) (string, bool) {
	s, ok := ctx.Value(approvedSessionKey{}).(approvedSession)
	return s.path, ok && s.platform == platform && s.path != ""
}
func SessionFileReady(path string) bool {
	if path == "" || !filepath.IsAbs(path) {
		return false
	}
	st, e := os.Lstat(path)
	return e == nil && st.Mode().IsRegular() && st.Mode().Perm() == 0600 && st.Size() > 0 && st.Size() <= 256*1024
}

// yt-dlp can write its cookie jar; use a private, per-attempt disposable copy,
// separate from media directories. Never change the mounted source.
func copyApprovedSession(path string, platform link.Type) (string, func(), error) {
	return copySessionInto(path, platform, "/run/xa4y-auth-tmp")
}
func copySessionInto(path string, platform link.Type, tmpRoot string) (string, func(), error) {
	if !SessionFileReady(path) {
		return "", nil, ErrSessionUnavailable
	}
	src, e := os.Open(path)
	if e != nil {
		return "", nil, ErrSessionUnavailable
	}
	defer src.Close()
	actual, e := src.Stat()
	initial, le := os.Lstat(path)
	if e != nil || le != nil || !os.SameFile(actual, initial) || !actual.Mode().IsRegular() || actual.Mode().Perm() != 0600 || actual.Size() <= 0 || actual.Size() > 256*1024 {
		return "", nil, ErrSessionUnavailable
	}
	// Fail closed if a jar includes a cookie for another platform or site.
	// Never log cookie values. Reject unrelated cookies instead of copying them.
	domain := ""
	switch platform {
	case link.TypeInstagram:
		domain = "instagram.com"
	case link.TypeTikTok:
		domain = "tiktok.com"
	default:
		return "", nil, ErrSessionUnavailable
	}
	scan := bufio.NewScanner(io.LimitReader(src, 256*1024+1))
	scan.Buffer(make([]byte, 4096), 256*1024+1)
	count := 0
	for scan.Scan() {
		line := strings.TrimSuffix(scan.Text(), "\r")
		if strings.HasPrefix(line, "#HttpOnly_") {
			line = strings.TrimPrefix(line, "#HttpOnly_")
		} else if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 7 {
			return "", nil, ErrSessionUnavailable
		}
		host := strings.ToLower(strings.TrimPrefix(fields[0], "."))
		if host != domain && !strings.HasSuffix(host, "."+domain) {
			return "", nil, ErrSessionUnavailable
		}
		count++
	}
	if scan.Err() != nil || count == 0 {
		return "", nil, ErrSessionUnavailable
	}
	if _, e = src.Seek(0, 0); e != nil {
		return "", nil, ErrSessionUnavailable
	}
	root, e := os.Lstat(tmpRoot)
	if e != nil || !root.IsDir() || root.Mode().Perm() != 0700 {
		return "", nil, ErrSessionUnavailable
	}
	dir, e := os.MkdirTemp(tmpRoot, "session-")
	if e != nil {
		return "", nil, ErrSessionUnavailable
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	dst := filepath.Join(dir, "session.txt")
	f, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		cleanup()
		return "", nil, ErrSessionUnavailable
	}
	n, ce := io.Copy(f, io.LimitReader(src, 256*1024+1))
	closeErr := f.Close()
	if ce != nil || closeErr != nil || n != actual.Size() {
		cleanup()
		return "", nil, ErrSessionUnavailable
	}
	return dst, cleanup, nil
}

// No automatic retries other than one explicit login fallback, within the
// caller's original deadline. Caller establishes eligibility independently.
func RunApprovedFallback[T any](ctx context.Context, public func(context.Context) (T, error), authenticated func(context.Context) (T, error)) (T, bool, error) {
	result, e := public(ctx)
	if e == nil || !errors.Is(e, ErrLoginRequired) || ctx.Err() != nil || errors.Is(e, ErrYtDlpPrivate) || errors.Is(e, ErrYtDlpRestricted) || errors.Is(e, ErrYtDlpRateLimited) || errors.Is(e, ErrYtDlpNetwork) || errors.Is(e, ErrVideoTooLarge) {
		return result, false, e
	}
	retry, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	result, e = authenticated(retry)
	return result, true, e
}
