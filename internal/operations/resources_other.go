//go:build !linux

package operations

import "runtime"

type Resources struct {
	LogicalCPUs int `json:"logical_cpus"`
	Goroutines  int `json:"goroutines"`
}

func ResourcesSnapshot() Resources {
	return Resources{LogicalCPUs: runtime.NumCPU(), Goroutines: runtime.NumGoroutine()}
}
