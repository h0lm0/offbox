package tui

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ncnlvp/offbox/internal/core"
)

type cpuSample struct {
	valid    bool
	total    uint64
	idle     uint64
	perTotal []uint64
	perIdle  []uint64
}

type hostDisk struct {
	Label string
	Path  string
	Total uint64
	Used  uint64
}

type hostTelemetry struct {
	Hostname string
	CPUs     int
	CPU      float64
	PerCPU   []float64

	MemTotal  uint64
	MemUsed   uint64
	MemAvail  uint64
	MemCached uint64
	SwapTotal uint64
	SwapUsed  uint64

	Load   [3]float64
	Uptime time.Duration
	Disks  []hostDisk
	NetRx  uint64
	NetTx  uint64
	Procs  int
}

func parseCPULine(fields []string) (total, idle uint64) {
	vals := make([]uint64, 0, 8)
	for _, f := range fields {
		v, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			continue
		}
		vals = append(vals, v)
		if len(vals) == 8 {
			break
		}
	}
	if len(vals) == 0 {
		return 0, 0
	}
	for _, v := range vals {
		total += v
	}
	if len(vals) > 3 {
		idle += vals[3]
	}
	if len(vals) > 4 {
		idle += vals[4] // iowait
	}
	return total, idle
}

func readCPUSample() cpuSample {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return cpuSample{}
	}
	defer f.Close()
	var s cpuSample
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		total, idle := parseCPULine(fields[1:])
		if fields[0] == "cpu" {
			s.total, s.idle = total, idle
			s.valid = true
			continue
		}
		idx, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu"))
		if err != nil || idx < 0 {
			continue
		}
		for len(s.perTotal) <= idx {
			s.perTotal = append(s.perTotal, 0)
			s.perIdle = append(s.perIdle, 0)
		}
		s.perTotal[idx] = total
		s.perIdle[idx] = idle
	}
	return s
}

func cpuDeltaPercent(pt, ct, pi, ci uint64) float64 {
	if ct <= pt || ci < pi {
		return 0
	}
	dt := ct - pt
	di := ci - pi
	if dt == 0 {
		return 0
	}
	busy := float64(dt) - float64(di)
	if busy < 0 {
		busy = 0
	}
	pct := busy / float64(dt) * 100
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func cpuPercents(prev, cur cpuSample) (float64, []float64) {
	if !prev.valid || !cur.valid {
		return 0, nil
	}
	total := cpuDeltaPercent(prev.total, cur.total, prev.idle, cur.idle)
	n := len(cur.perTotal)
	if len(prev.perTotal) < n {
		n = len(prev.perTotal)
	}
	per := make([]float64, len(cur.perTotal))
	for i := 0; i < n; i++ {
		per[i] = cpuDeltaPercent(prev.perTotal[i], cur.perTotal[i], prev.perIdle[i], cur.perIdle[i])
	}
	return total, per
}

func readMeminfo() (total, used, avail, cached, swapTotal, swapUsed uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	vals := map[string]uint64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		key := strings.TrimSuffix(fields[0], ":")
		v, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		vals[key] = v * 1024 // /proc/meminfo is in KiB
	}
	total = vals["MemTotal"]
	avail = vals["MemAvailable"]
	if avail == 0 {
		avail = vals["MemFree"]
	}
	if avail > total {
		avail = total
	}
	if total >= avail {
		used = total - avail
	}
	cached = vals["Cached"] + vals["SReclaimable"]
	swapTotal = vals["SwapTotal"]
	if swapTotal > 0 {
		swapUsed = swapTotal - vals["SwapFree"]
	}
	return
}

func readLoadavg() [3]float64 {
	var out [3]float64
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return out
	}
	fields := strings.Fields(string(data))
	for i := 0; i < 3 && i < len(fields); i++ {
		out[i], _ = strconv.ParseFloat(fields[i], 64)
	}
	return out
}

func readUptime() time.Duration {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	secs, _ := strconv.ParseFloat(fields[0], 64)
	if secs <= 0 {
		return 0
	}
	return time.Duration(secs * float64(time.Second))
}

func diskUsage(label, path string) (hostDisk, bool) {
	if path == "" {
		return hostDisk{}, false
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return hostDisk{}, false
	}
	bsize := uint64(st.Bsize)
	total := st.Blocks * bsize
	free := st.Bfree * bsize
	used := uint64(0)
	if total > free {
		used = total - free
	}
	return hostDisk{Label: label, Path: path, Total: total, Used: used}, total > 0
}

func readDisks() []hostDisk {
	var out []hostDisk
	root, ok := diskUsage("root", "/")
	if ok {
		out = append(out, root)
	}
	cachePath := "/"
	if core.CacheDir != "" {
		cachePath = core.CacheDir
	}
	if cachePath != "/" {
		if d, ok := diskUsage("cache", cachePath); ok {
			// Only add it when it lives on a different filesystem than root.
			var rootStat, cacheStat syscall.Stat_t
			if err := syscall.Stat("/", &rootStat); err == nil {
				if err := syscall.Stat(cachePath, &cacheStat); err == nil && cacheStat.Dev == rootStat.Dev {
					return out
				}
			}
			for _, existing := range out {
				if existing.Total == d.Total && existing.Used == d.Used {
					return out
				}
			}
			out = append(out, d)
		}
	}
	return out
}

func readNetTotals() (rx, tx uint64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			first = false
			continue
		}
		idx := strings.IndexByte(line, ':')
		if idx < 0 {
			continue
		}
		iface := strings.TrimSpace(line[:idx])
		if iface == "lo" {
			continue
		}
		fields := strings.Fields(line[idx+1:])
		if len(fields) < 9 {
			continue
		}
		r, _ := strconv.ParseUint(fields[0], 10, 64)
		t, _ := strconv.ParseUint(fields[8], 10, 64)
		rx += r
		tx += t
	}
	return rx, tx
}

func countProcs() int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(filepath.Base(e.Name())); err == nil {
			n++
		}
	}
	return n
}

// collectHostTelemetry samples /proc and returns the new state plus the sample
// to pass into the next call.
func collectHostTelemetry(prev cpuSample) (hostTelemetry, cpuSample) {
	cur := readCPUSample()
	h := hostTelemetry{CPUs: len(cur.perTotal)}
	if h.CPUs == 0 {
		h.CPUs = runtime.NumCPU()
	}
	if prev.valid && cur.valid {
		h.CPU, h.PerCPU = cpuPercents(prev, cur)
	}
	h.Hostname, _ = os.Hostname()
	h.MemTotal, h.MemUsed, h.MemAvail, h.MemCached, h.SwapTotal, h.SwapUsed = readMeminfo()
	h.Load = readLoadavg()
	h.Uptime = readUptime()
	h.Disks = readDisks()
	h.NetRx, h.NetTx = readNetTotals()
	h.Procs = countProcs()
	return h, cur
}
