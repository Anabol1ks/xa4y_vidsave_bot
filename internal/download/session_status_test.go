package download

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xa4yy_vidsave/internal/link"
)

func TestInspectSession(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, tc := range []struct {
		name string
		platform link.Type
		data string
		want SessionStatus
	}{
		{"valid", link.TypeInstagram, ".instagram.com\tTRUE\t/\tTRUE\t2000\tsessionid\tfixture\n", SessionUnchecked},
		{"http-only", link.TypeInstagram, "#HttpOnly_.instagram.com\tTRUE\t/\tTRUE\t0\tsessionid\tfixture\r\n", SessionUnchecked},
		{"expired", link.TypeInstagram, ".instagram.com\tTRUE\t/\tTRUE\t1000\tsessionid\tfixture\n", SessionLocallyExpired},
		{"no login", link.TypeInstagram, ".instagram.com\tTRUE\t/\tTRUE\t2000\tother\tfixture\n", SessionLoginCookieMissing},
		{"empty login", link.TypeInstagram, ".instagram.com\tTRUE\t/\tTRUE\t2000\tsessionid\t\n", SessionLoginCookieMissing},
		{"tiktok", link.TypeTikTok, ".tiktok.com\tTRUE\t/\tTRUE\t2000\tsessionid_ss\tfixture\n", SessionUnchecked},
		{"cross-platform", link.TypeTikTok, ".instagram.com\tTRUE\t/\tTRUE\t2000\tsessionid\tfixture\n", SessionMalformed},
		{"invalid expiry", link.TypeInstagram, ".instagram.com\tTRUE\t/\tTRUE\tx\tsessionid\tfixture\n", SessionMalformed},
		{"bad row", link.TypeInstagram, "invalid\n", SessionMalformed},
		{"comment only", link.TypeInstagram, "# Netscape HTTP Cookie File\n", SessionMalformed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.cookies")
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			if got := InspectSession(path, tc.platform, now); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
