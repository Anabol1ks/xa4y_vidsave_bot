//go:build !linux

package download

import (
	"os/exec"
	"time"
)

func configureMediaCommand(cmd *exec.Cmd) { cmd.WaitDelay = 2 * time.Second }

// Production runs on Linux. Fail closed on platforms without disk accounting.
func sufficientDisk(string) bool { return false }
func sufficientMemory() bool     { return false }
