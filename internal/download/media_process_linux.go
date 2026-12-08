package download

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func configureMediaCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		e := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(e, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return e
	}
	cmd.WaitDelay = 2 * time.Second
}
func sufficientDisk(dir string) bool {
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) != nil {
		return false
	}
	return fs.Bsize > 0 && fs.Bavail*uint64(fs.Bsize) >= 2*1024*1024*1024
}

// Host-visible available memory, not a cgroup quota. Fail closed if unknown.
func sufficientMemory() bool {
	raw, e := os.ReadFile("/proc/meminfo")
	if e != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "MemAvailable:" && f[2] == "kB" {
			n, e := strconv.ParseUint(f[1], 10, 64)
			return e == nil && n >= 256*1024
		}
	}
	return false
}
