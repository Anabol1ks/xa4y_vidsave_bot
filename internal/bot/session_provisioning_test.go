package bot

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xa4yy_vidsave/internal/link"
)

func TestSessionProvisioningStatus(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.cookies")
	now := time.Unix(1000, 0)
	check := func(wantPresent bool, wantStatus string) {
		t.Helper()
		present, status := sessionProvisioningStatus(path, link.TypeInstagram, now)
		if present != wantPresent || status != wantStatus {
			t.Fatalf("got (%t, %q), want (%t, %q)", present, status, wantPresent, wantStatus)
		}
	}
	check(false, "missing_or_invalid")
	if err := os.WriteFile(path, []byte(".instagram.com\tTRUE\t/\tTRUE\t2000\tsessionid\tsynthetic\n"), 0600); err != nil {
		t.Fatal(err)
	}
	check(true, "unchecked")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	check(false, "missing_or_invalid")
}
