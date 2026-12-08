package operations

import (
	"bufio"
	"errors"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Resources struct {
	LogicalCPUs        int      `json:"logical_cpus"`
	Load1              *float64 `json:"load_1m"`
	MemTotalBytes      *uint64  `json:"mem_total_bytes"`
	MemAvailableBytes  *uint64  `json:"mem_available_bytes"`
	TempTotalBytes     *uint64  `json:"temp_fs_total_bytes"`
	TempAvailableBytes *uint64  `json:"temp_fs_available_bytes"`
	ProcessHeapBytes   uint64   `json:"process_heap_bytes"`
	Goroutines         int      `json:"goroutines"`
	TempDirs           int      `json:"temp_dirs_observed"`
	OldTempDirs        int      `json:"old_temp_dirs_observed"`
	TempScanComplete   bool     `json:"temp_scan_complete"`
}

func ResourcesSnapshot() Resources {
	r := Resources{LogicalCPUs: runtime.NumCPU(), Goroutines: runtime.NumGoroutine()}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	r.ProcessHeapBytes = m.HeapAlloc
	if raw, e := os.ReadFile("/proc/loadavg"); e == nil {
		f := strings.Fields(string(raw))
		if len(f) > 0 {
			if v, e := strconv.ParseFloat(f[0], 64); e == nil {
				r.Load1 = &v
			}
		}
	}
	if f, e := os.Open("/proc/meminfo"); e == nil {
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			parts := strings.Fields(scanner.Text())
			if len(parts) < 3 || parts[2] != "kB" {
				continue
			}
			if parts[0] != "MemTotal:" && parts[0] != "MemAvailable:" {
				continue
			}
			v, e := strconv.ParseUint(parts[1], 10, 64)
			if e != nil {
				continue
			}
			v *= 1024
			if parts[0] == "MemTotal:" {
				r.MemTotalBytes = &v
			} else {
				r.MemAvailableBytes = &v
			}
		}
		f.Close()
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(os.TempDir(), &fs) == nil && fs.Bsize > 0 {
		total, free := fs.Blocks*uint64(fs.Bsize), fs.Bavail*uint64(fs.Bsize)
		r.TempTotalBytes = &total
		r.TempAvailableBytes = &free
	}
	r.TempDirs, r.OldTempDirs, r.TempScanComplete = scanTemp(os.TempDir(), time.Now())
	return r
}

// Only inspect top-level dirs, never follow symlinks, never delete files.
// Bound enumeration to 1024 entries even if /tmp contains unrelated data.
func scanTemp(root string, now time.Time) (count, old int, complete bool) {
	f, e := os.Open(root)
	if e != nil {
		return
	}
	defer f.Close()
	entries, e := f.ReadDir(1025)
	if e != nil && !errors.Is(e, io.EOF) {
		return
	}
	complete = len(entries) <= 1024
	for _, entry := range entries[:min(len(entries), 1024)] {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "vidsave_") {
			continue
		}
		count++
		if info, e := entry.Info(); e == nil {
			if now.Sub(info.ModTime()) > time.Hour {
				old++
			}
		} else {
			complete = false
		}
	}
	return
}
