package download

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"xa4yy_vidsave/internal/operations"
)

func writeInstagramJPEG(t *testing.T, path string) {
	t.Helper()
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 16, 24)), nil); e != nil {
		f.Close()
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
}
func TestInstagramManifestOrderAndCompleteness(t *testing.T) {
	dir := t.TempDir()
	writeInstagramJPEG(t, filepath.Join(dir, "01.jpg"))
	if e := os.WriteFile(filepath.Join(dir, "02.mp4"), []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	good := "VIDSAVE_ITEM|2|2|mp4|ABC\nVIDSAVE_ITEM|1|2|jpg|ABC\n"
	got, e := instagramManifest(good, dir, "ABC")
	if e != nil || len(got) != 2 || got[0].Kind != "photo" || got[1].Kind != "video" {
		t.Fatal(got, e)
	}
	for _, bad := range []string{
		"VIDSAVE_ITEM|1|2|jpg|ABC\n",
		good + "VIDSAVE_ITEM|1|2|jpg|ABC\n",
		"VIDSAVE_ITEM|1|2|jpg|OTHER\nVIDSAVE_ITEM|2|2|mp4|ABC\n",
		"VIDSAVE_ITEM|1|2|../jpg|ABC\nVIDSAVE_ITEM|2|2|mp4|ABC\n",
		"VIDSAVE_ITEM|1|3|jpg|ABC\nVIDSAVE_ITEM|2|2|mp4|ABC\n",
	} {
		if _, e = instagramManifest(bad, dir, "ABC"); !errors.Is(e, ErrInstagramIncomplete) {
			t.Fatal(bad, e)
		}
	}
	if _, e = instagramManifest("VIDSAVE_ITEM|1|21|jpg|ABC\n", dir, "ABC"); !errors.Is(e, ErrInstagramTooMany) {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "03.jpg"), []byte("extra"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = instagramManifest(good, dir, "ABC"); !errors.Is(e, ErrInstagramIncomplete) {
		t.Fatal("extra file accepted", e)
	}
}
func TestInstagramExtractorPhotoAndFailures(t *testing.T) {
	if !sufficientDisk(os.TempDir()) || !sufficientMemory() {
		t.Skip("requires Linux with 2GiB available")
	}
	for _, tc := range []struct {
		name, body string
		want       error
	}{
		{"photo", "cp \"$FIXTURE\" \"$out/01.jpg\"; echo 'VIDSAVE_ITEM|1|1|jpg|ABC'", nil},
		{"auth", "echo \"[instagram][error] HttpError: '401 Unauthorized'\" >&2; exit 1", ErrYtDlpAuth},
		{"partial", "cp \"$FIXTURE\" \"$out/01.jpg\"; echo 'VIDSAVE_ITEM|1|2|jpg|ABC'", ErrInstagramIncomplete},
		{"corrupt", "printf 'not a JPEG' > \"$out/01.jpg\"; echo 'VIDSAVE_ITEM|1|1|jpg|ABC'", ErrInstagramIncomplete},
		{"missing", "cp \"$FIXTURE\" \"$out/01.jpg\"; echo 'VIDSAVE_ITEM|1|1|jpg|ABC'; echo '[instagram][warning] Missing media in post ABC' >&2", ErrInstagramIncomplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			tmp := t.TempDir()
			f := filepath.Join(bin, "source.jpg")
			writeInstagramJPEG(t, f)
			t.Setenv("FIXTURE", f)
			t.Setenv("TMPDIR", tmp)
			script := "#!/bin/sh\nwhile [ \"$#\" -gt 0 ]; do if [ \"$1\" = '--directory' ]; then shift; out=\"$1\"; fi; shift; done\n" + tc.body + "\n"
			if e := os.WriteFile(filepath.Join(bin, "gallery-dl"), []byte(script), 0700); e != nil {
				t.Fatal(e)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			ops := &operations.Counters{}
			ctx, cancel := context.WithTimeout(operations.WithCounters(context.Background(), ops), 5*time.Second)
			defer cancel()
			r, e := DownloadInstagramPost(ctx, "https://www.instagram.com/p/ABC/?img_index=2", "")
			if !errors.Is(e, tc.want) {
				t.Fatal(e, tc.want)
			}
			if e == nil {
				if r == nil || len(r.Items) != 1 || r.Items[0].Kind != "photo" {
					t.Fatal(r)
				}
				r.Cleanup()
			}
			entries, e := os.ReadDir(tmp)
			if e != nil || len(entries) != 0 {
				t.Fatal(entries, e)
			}
			if m := ops.Snapshot(); len(m.Extractors) != 1 || m.Extractors[0].Attempts != 1 || m.Extractors[0].Success != uint64(btoi(tc.want == nil)) {
				t.Fatal(m)
			}
		})
	}
}
func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}
func TestInstagramURLScope(t *testing.T) {
	for _, raw := range []string{"https://www.instagram.com/reel/ABC/", "https://www.instagram.com/stories/user/123/", "https://evil.example/p/ABC/", "https://foo.instagram.com/p/ABC/"} {
		if _, e := DownloadInstagramPost(context.Background(), raw, ""); !errors.Is(e, ErrInstagramIncomplete) {
			t.Fatal(fmt.Sprintf("%s: %v", raw, e))
		}
	}
}
