//go:build !linux

package bot

import (
	"fmt"
	"xa4yy_vidsave/internal/operations"
)

func resourceText(r operations.Resources) string {
	return fmt.Sprintf("CPU: %d · goroutines: %d", r.LogicalCPUs, r.Goroutines)
}
