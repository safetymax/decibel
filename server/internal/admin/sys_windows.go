//go:build windows

package admin

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	k32         = windows.NewLazySystemDLL("kernel32.dll")
	pMemStatus  = k32.NewProc("GlobalMemoryStatusEx")
	pSysTimes   = k32.NewProc("GetSystemTimes")
)

type memStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func ft(f windows.Filetime) float64 { return float64(uint64(f.HighDateTime)<<32|uint64(f.LowDateTime)) / 1e7 }

func readSys(dataDir string) Sys {
	var s Sys
	var c, e, k, u windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &c, &e, &k, &u) == nil {
		s.ProcCPUSec = ft(k) + ft(u)
	}
	var idle, kern, user windows.Filetime
	if r, _, _ := pSysTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user))); r != 0 {
		s.MachineAll = ft(kern) + ft(user) // kernel time includes idle
		s.MachineBusy = s.MachineAll - ft(idle)
	}
	m := memStatusEx{Length: uint32(unsafe.Sizeof(memStatusEx{}))}
	if r, _, _ := pMemStatus.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		s.MemTotalB, s.MemAvailB = m.TotalPhys, m.AvailPhys
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s.ProcMemB = ms.Sys
	if p, err := windows.UTF16PtrFromString(dataDir); err == nil {
		var free, total, totalFree uint64
		if windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree) == nil {
			s.DiskFreeB, s.DiskTotalB = free, total
		}
	}
	return s
}
