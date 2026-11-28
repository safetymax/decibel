//go:build !linux && !windows

package admin

import "runtime"

func readSys(dataDir string) Sys {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return Sys{ProcMemB: ms.Sys}
}
