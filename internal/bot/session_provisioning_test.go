package bot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionProvisioningStatus(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.cookies")
	check := func(wantPresent bool, wantStatus string) {
		t.Helper()
		present, status := sessionProvisioningStatus(path)
		if present != wantPresent || status != wantStatus {
			t.Fatalf("got (%t, %q), want (%t, %q)", present, status, wantPresent, wantStatus)
		}
	}
	check(false, "missing_or_invalid")
	if err := os.WriteFile(path, []byte("synthetic fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	check(true, "unchecked")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	check(false, "missing_or_invalid")
}
