package admin

// Sys is one reading of the machine and the process. Zero = unknown on this OS.
type Sys struct {
	// CPU time used by this process since start (seconds) and by the whole machine (busy, total).
	ProcCPUSec  float64
	MachineBusy float64
	MachineAll  float64
	ProcMemB    uint64
	MemTotalB   uint64
	MemAvailB   uint64
	DiskFreeB   uint64
	DiskTotalB  uint64
	NetRxB      uint64
	NetTxB      uint64
}
