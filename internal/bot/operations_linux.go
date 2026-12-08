package bot

import (
	"fmt"
	"strings"
	"xa4yy_vidsave/internal/operations"
)

func resourceText(r operations.Resources) string {
	var s strings.Builder
	fmt.Fprintf(&s, "Ресурсы: %d CPU · goroutines %d · heap %.1f МиБ\n", r.LogicalCPUs, r.Goroutines, float64(r.ProcessHeapBytes)/1048576)
	if r.Load1 != nil {
		fmt.Fprintf(&s, "Load 1m: %.2f\n", *r.Load1)
	}
	if r.MemAvailableBytes != nil && r.MemTotalBytes != nil {
		fmt.Fprintf(&s, "RAM доступно: %.0f / %.0f МиБ\n", float64(*r.MemAvailableBytes)/1048576, float64(*r.MemTotalBytes)/1048576)
	}
	if r.TempAvailableBytes != nil && r.TempTotalBytes != nil && *r.TempTotalBytes > 0 {
		fmt.Fprintf(&s, "Диск временных файлов: %.2f ГиБ доступно\n", float64(*r.TempAvailableBytes)/(1<<30))
		if float64(*r.TempAvailableBytes)/float64(*r.TempTotalBytes) < 0.15 {
			s.WriteString("Внимание: свободно менее 15%\n")
		}
	}
	fmt.Fprintf(&s, "Временные папки: %d · старше часа: %d", r.TempDirs, r.OldTempDirs)
	if !r.TempScanComplete {
		s.WriteString(" (неполная проверка)")
	}
	return s.String()
}
