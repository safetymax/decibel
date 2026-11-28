package admin

import (
	"sync"
	"time"
)

// Point is one sample for the Health charts.
type Point struct {
	At         int64   `json:"at"`          // unix ms
	ProcCPU    float64 `json:"proc_cpu"`    // % of one core... of all cores: 0-100 of the machine
	MachineCPU float64 `json:"machine_cpu"` // 0-100
	ProcMem    uint64  `json:"proc_mem"`
	MemUsedPct float64 `json:"mem_used_pct"`
	RxBps      float64 `json:"rx_bps"`
	TxBps      float64 `json:"tx_bps"`
	Online     int     `json:"online"`
	Voice      int     `json:"voice"`
}

// Sampler keeps the last hour every 10 s and the last day every 5 min, in memory only.
type Sampler struct {
	mu      sync.Mutex
	hour    []Point
	day     []Point
	acc     []Point
	last    Sys
	lastAt  time.Time
	dataDir string
	cores   float64
	counts  func() (online, voice int)
	now     Sys
}

func NewSampler(dataDir string, cores int, counts func() (int, int)) *Sampler {
	return &Sampler{dataDir: dataDir, cores: float64(max(cores, 1)), counts: counts}
}

// Run samples until stop closes.
func (s *Sampler) Run(stop <-chan struct{}) {
	s.Sample()
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.Sample()
		}
	}
}

// Sample takes one reading (also used by tests).
func (s *Sampler) Sample() Point {
	cur := readSys(s.dataDir)
	now := time.Now()
	online, voice := 0, 0
	if s.counts != nil {
		online, voice = s.counts()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := Point{At: now.UnixMilli(), ProcMem: cur.ProcMemB, Online: online, Voice: voice}
	if cur.MemTotalB > 0 {
		p.MemUsedPct = 100 * float64(cur.MemTotalB-cur.MemAvailB) / float64(cur.MemTotalB)
	}
	if !s.lastAt.IsZero() {
		dt := now.Sub(s.lastAt).Seconds()
		if dt > 0 {
			p.ProcCPU = clamp(100 * (cur.ProcCPUSec - s.last.ProcCPUSec) / dt / s.cores)
			if all := cur.MachineAll - s.last.MachineAll; all > 0 {
				p.MachineCPU = clamp(100 * (cur.MachineBusy - s.last.MachineBusy) / all)
			}
			if cur.NetRxB >= s.last.NetRxB && cur.NetTxB >= s.last.NetTxB {
				p.RxBps = float64(cur.NetRxB-s.last.NetRxB) / dt
				p.TxBps = float64(cur.NetTxB-s.last.NetTxB) / dt
			}
		}
	}
	s.last, s.lastAt, s.now = cur, now, cur
	s.hour = append(s.hour, p)
	if len(s.hour) > 360 {
		s.hour = s.hour[len(s.hour)-360:]
	}
	s.acc = append(s.acc, p)
	if len(s.acc) >= 30 { // 5 minutes
		s.day = append(s.day, avg(s.acc))
		s.acc = nil
		if len(s.day) > 288 {
			s.day = s.day[len(s.day)-288:]
		}
	}
	return p
}

// Series returns the last hour or day (oldest first) and the latest machine reading.
func (s *Sampler) Series(day bool) ([]Point, Sys) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.hour
	if day {
		src = append(append([]Point{}, s.day...), s.acc...)
	}
	return append([]Point{}, src...), s.now
}

// Latest is the newest point (zero before the first sample).
func (s *Sampler) Latest() Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.hour) == 0 {
		return Point{}
	}
	return s.hour[len(s.hour)-1]
}

func clamp(v float64) float64 { return min(100, max(0, v)) }

func avg(ps []Point) Point {
	var a Point
	n := float64(len(ps))
	for _, p := range ps {
		a.ProcCPU += p.ProcCPU / n
		a.MachineCPU += p.MachineCPU / n
		a.ProcMem += p.ProcMem / uint64(len(ps))
		a.MemUsedPct += p.MemUsedPct / n
		a.RxBps += p.RxBps / n
		a.TxBps += p.TxBps / n
		a.Online = max(a.Online, p.Online)
		a.Voice = max(a.Voice, p.Voice)
	}
	a.At = ps[len(ps)-1].At
	return a
}

// LogRing keeps the last lines written to the server log (Logs page). Use as an io.Writer.
type LogRing struct {
	mu    sync.Mutex
	lines []string
	part  []byte
	max   int
}

func NewLogRing(n int) *LogRing { return &LogRing{max: n} }

func (r *LogRing) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.part = append(r.part, b...)
	for {
		i := indexByte(r.part, '\n')
		if i < 0 {
			break
		}
		r.lines = append(r.lines, string(r.part[:i]))
		r.part = r.part[i+1:]
	}
	if len(r.lines) > r.max {
		r.lines = append([]string{}, r.lines[len(r.lines)-r.max:]...)
	}
	return len(b), nil
}

func (r *LogRing) Lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.lines...)
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}
