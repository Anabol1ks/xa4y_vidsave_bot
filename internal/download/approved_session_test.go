package download

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"xa4yy_vidsave/internal/link"
)

func TestExplicitLoginOnly(t *testing.T) {
	for _, c := range []struct {
		s   string
		yes bool
	}{
		{"HTTP Error 401: Unauthorized", true},
		{"login required", true},
		{"authentication required", true},
		{"login required, account private", false},
		{"login required, restricted to certain audiences", false},
		{"log in for access, this post may not be comfortable for some audiences", false},
		{"login required or rate-limit reached", false},
		{"HTTP error 429; login required", false},
		{"login required; sign in to confirm you're not a bot", false},
		{"login required; checkpoint", false},
		{"login required; HTTP Error 403", false},
		{"login required; age-restricted", false},
		{"login required; unavailable in your country", false},
		{"try cookies", false},
	} {
		if explicitLoginRequired(c.s) != c.yes {
			t.Fatal(c)
		}
	}
}
func TestApprovedFallbackOnlyOnce(t *testing.T) {
	for _, c := range []struct {
		err   error
		retry bool
	}{
		{nil, false}, {ErrLoginRequired, true}, {errors.Join(ErrYtDlpAuth, ErrLoginRequired), true},
		{ErrYtDlpAuth, false}, {ErrYtDlpPrivate, false}, {ErrYtDlpRestricted, false},
		{ErrYtDlpRateLimited, false}, {ErrYtDlpNetwork, false}, {ErrVideoTooLarge, false},
		{errors.Join(ErrLoginRequired, ErrYtDlpPrivate), false},
	} {
		n := 0
		r, used, e := RunApprovedFallback(context.Background(), func(context.Context) (int, error) { return 1, c.err }, func(context.Context) (int, error) { n++; return 2, ErrLoginRequired })
		if used != c.retry || n > 1 || (used && (r != 2 || n != 1 || !errors.Is(e, ErrLoginRequired))) || (!used && (r != 1 || n != 0)) {
			t.Fatal(c, r, used, n, e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, used, _ := RunApprovedFallback(ctx, func(context.Context) (int, error) { return 0, ErrLoginRequired }, func(context.Context) (int, error) { t.Fatal("canceled retry"); return 0, nil })
	if used {
		t.Fatal("canceled fallback")
	}
}
func TestSessionCopyIsolation(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	src := filepath.Join(dir, "fixture.cookies")
	data := []byte("# Netscape HTTP Cookie File\n.instagram.com\tTRUE\t/\tTRUE\t9999999999\tfixture\tnot-a-real-secret\n")
	if e := os.WriteFile(src, data, 0600); e != nil {
		t.Fatal(e)
	}
	if !SessionFileReady(src) {
		t.Fatal("valid fixture rejected")
	}
	path, clean, e := copySessionInto(src, link.TypeInstagram, dir)
	if e != nil {
		t.Fatal(e)
	}
	if path == src {
		t.Fatal("source reused")
	}
	if st, e := os.Stat(path); e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("bad copy mode", e)
	}
	if e = os.WriteFile(path, []byte("modified"), 0600); e != nil {
		t.Fatal(e)
	}
	clean()
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("copy leaked", e)
	}
	if b, e := os.ReadFile(src); e != nil || string(b) != string(data) {
		t.Fatal("source changed", e)
	}
	if _, _, e = copySessionInto(src, link.TypeTikTok, dir); !errors.Is(e, ErrSessionUnavailable) {
		t.Fatal("cross-platform cookie accepted", e)
	}
	symlink := filepath.Join(dir, "link.cookies")
	if e = os.Symlink(src, symlink); e != nil {
		t.Fatal(e)
	}
	if SessionFileReady(symlink) {
		t.Fatal("symlink accepted")
	}
	if e = os.Chmod(src, 0644); e != nil {
		t.Fatal(e)
	}
	if SessionFileReady(src) {
		t.Fatal("world-readable file accepted")
	}
}
