package operations

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTempScanNoDeleteOrSymlink(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	for _, name := range []string{"vidsave_old", "vidsave_fresh", "unrelated"} {
		if e := os.Mkdir(filepath.Join(root, name), 0700); e != nil {
			t.Fatal(e)
		}
	}
	old := filepath.Join(root, "vidsave_old")
	if e := os.Chtimes(old, now.Add(-2*time.Hour), now.Add(-2*time.Hour)); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(old, filepath.Join(root, "vidsave_link")); e != nil {
		t.Fatal(e)
	}
	n, o, ok := scanTemp(root, now)
	if n != 2 || o != 1 || !ok {
		t.Fatal(n, o, ok)
	}
	if _, e := os.Stat(old); e != nil {
		t.Fatal("monitor mutated filesystem", e)
	}
	n, o, ok = scanTemp(t.TempDir(), now)
	if n != 0 || o != 0 || !ok {
		t.Fatal(n, o, ok)
	}
}
