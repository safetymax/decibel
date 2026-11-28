//go:build linux

package admin

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
)

const clkTck = 100 // USER_HZ on every Linux we run on

func readSys(dataDir string) Sys {
	var s Sys
	if b, err := os.ReadFile("/proc/self/stat"); err == nil {
		// Fields after the ")" of the command name: utime is the 14th field overall.
		if i := strings.LastIndexByte(string(b), ')'); i > 0 {
			f := strings.Fields(string(b[i+1:]))
			if len(f) > 13 {
				u, _ := strconv.ParseFloat(f[11], 64)
				k, _ := strconv.ParseFloat(f[12], 64)
				s.ProcCPUSec = (u + k) / clkTck
			}
		}
	}
	if f, err := os.Open("/proc/stat"); err == nil {
		sc := bufio.NewScanner(f)
		if sc.Scan() {
			fs := strings.Fields(sc.Text())
			for i, v := range fs[1:] {
				n, _ := strconv.ParseFloat(v, 64)
				s.MachineAll += n
				if i != 3 && i != 4 { // idle, iowait
					s.MachineBusy += n
				}
			}
		}
		f.Close()
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fs := strings.Fields(sc.Text())
			if len(fs) < 2 {
				continue
			}
			n, _ := strconv.ParseUint(fs[1], 10, 64)
			switch fs[0] {
			case "MemTotal:":
				s.MemTotalB = n * 1024
			case "MemAvailable:":
				s.MemAvailB = n * 1024
			}
		}
		f.Close()
	}
	if f, err := os.Open("/proc/self/status"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if fs := strings.Fields(sc.Text()); len(fs) >= 2 && fs[0] == "VmRSS:" {
				n, _ := strconv.ParseUint(fs[1], 10, 64)
				s.ProcMemB = n * 1024
			}
		}
		f.Close()
	}
	if f, err := os.Open("/proc/net/dev"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			i := strings.IndexByte(line, ':')
			if i < 0 {
				continue
			}
			name := strings.TrimSpace(line[:i])
			if name == "lo" {
				continue
			}
			fs := strings.Fields(line[i+1:])
			if len(fs) >= 9 {
				rx, _ := strconv.ParseUint(fs[0], 10, 64)
				tx, _ := strconv.ParseUint(fs[8], 10, 64)
				s.NetRxB += rx
				s.NetTxB += tx
			}
		}
		f.Close()
	}
	var st syscall.Statfs_t
	if syscall.Statfs(dataDir, &st) == nil {
		s.DiskFreeB = st.Bavail * uint64(st.Bsize)
		s.DiskTotalB = st.Blocks * uint64(st.Bsize)
	}
	return s
}
