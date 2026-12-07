package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Conditions records the state of the machine during a run, and the
// rules of config.yaml that applied to it.
type Conditions struct {
	Require          *Rules  `yaml:"require,omitempty"`
	Power            string  `yaml:"power,omitempty"`
	Governor         string  `yaml:"governor,omitempty"`
	EnergyPreference string  `yaml:"energy_preference,omitempty"`
	PlatformProfile  string  `yaml:"platform_profile,omitempty"`
	Turbo            string  `yaml:"turbo,omitempty"`
	TempStart        float64 `yaml:"temp_start,omitempty"`
	TempMax          float64 `yaml:"temp_max,omitempty"`
	LoadStart        float64 `yaml:"load_start,omitempty"`
	LoadTimed        float64 `yaml:"load_timed,omitempty"`
	BusyMax          float64 `yaml:"busy_max,omitempty"`
	// Waited is the time spent waiting for the machine to calm down.
	Waited float64 `yaml:"waited_seconds,omitempty"`
	// Broken lists the rules that were not met in a noisy run, and
	// Spread the workloads that stayed above max_spread.
	Broken []string `yaml:"broken,omitempty"`
	Spread []string `yaml:"spread_above,omitempty"`
}

// readTrim returns the content of a small file without surrounding
// space, or nothing when it cannot be read. The files below only exist
// on Linux, so elsewhere every reading is empty and no rule is checked.
func readTrim(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// powerSource reports ac or battery.
func powerSource() string {
	if onMac {
		return macPower(output("", "pmset", "-g", "batt"))
	}
	dirs, _ := filepath.Glob("/sys/class/power_supply/*")
	battery := ""
	for _, dir := range dirs {
		kind := readTrim(filepath.Join(dir, "type"))
		switch {
		case kind == "Battery":
			if battery == "" {
				battery = "ac"
			}
			if readTrim(filepath.Join(dir, "status")) == "Discharging" {
				battery = "battery"
			}
		case readTrim(filepath.Join(dir, "online")) == "1":
			return "ac"
		}
	}
	if battery == "" {
		if _, err := os.Stat("/sys/class/power_supply"); err == nil {
			// A machine without a battery.
			return "ac"
		}
	}
	return battery
}

func cpufreq(cpu int, name string) string {
	return readTrim(fmt.Sprintf("/sys/devices/system/cpu/cpu%d/cpufreq/%s",
		cpu, name))
}

// governorOf returns the frequency governor of the CPUs, and the first
// one that differs from want.
func governorOf(cpus []int, want string) string {
	if len(cpus) == 0 {
		cpus = []int{0}
	}
	got := ""
	for _, n := range cpus {
		got = cpufreq(n, "scaling_governor")
		if got != want {
			break
		}
	}
	return got
}

func turbo() string {
	switch readTrim("/sys/devices/system/cpu/intel_pstate/no_turbo") {
	case "0":
		return "on"
	case "1":
		return "off"
	}
	switch readTrim("/sys/devices/system/cpu/cpufreq/boost") {
	case "1":
		return "on"
	case "0":
		return "off"
	}
	return ""
}

// packageTemp returns the temperature of the CPU package in C, or of
// the hottest thermal zone when there is no zone for the package.
func packageTemp() (float64, bool) {
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	hottest, found := 0.0, false
	for _, zone := range zones {
		milli, err := strconv.ParseFloat(
			readTrim(filepath.Join(zone, "temp")), 64)
		if err != nil {
			continue
		}
		if readTrim(filepath.Join(zone, "type")) == "x86_pkg_temp" {
			return milli / 1000, true
		}
		if !found || milli/1000 > hottest {
			hottest, found = milli/1000, true
		}
	}
	return hottest, found
}

// loadAverage returns the 1 minute load average.
func loadAverage() (float64, bool) {
	if onMac {
		return macLoad(output("", "sysctl", "-n", "vm.loadavg"))
	}
	fields := strings.Fields(readTrim("/proc/loadavg"))
	if len(fields) == 0 {
		return 0, false
	}
	x, err := strconv.ParseFloat(fields[0], 64)
	return x, err == nil
}

// parseTicks reads the first line of /proc/stat: the time all CPUs
// spent working and in total, in clock ticks.
func parseTicks(stat string) (busy, total float64, ok bool) {
	line, _, _ := strings.Cut(stat, "\n")
	fields := strings.Fields(line)
	if len(fields) < 6 || fields[0] != "cpu" {
		return 0, 0, false
	}
	for i, field := range fields[1:] {
		x, err := strconv.ParseFloat(field, 64)
		if err != nil {
			return 0, 0, false
		}
		// Guest time (fields 9 and 10) is already part of user time.
		if i >= 8 {
			break
		}
		total += x
		// Fields 4 and 5 are idle and iowait.
		if i != 3 && i != 4 {
			busy += x
		}
	}
	return busy, total, true
}

// busyShare returns the percent of all CPUs that was in use during d.
// The harness sleeps meanwhile, so that is the work of other processes.
func busyShare(d time.Duration) (float64, bool) {
	if onMac {
		return macBusyShare(d)
	}
	b0, t0, ok := parseTicks(readTrim("/proc/stat"))
	if !ok {
		return 0, false
	}
	time.Sleep(d)
	b1, t1, ok := parseTicks(readTrim("/proc/stat"))
	if !ok || t1 <= t0 {
		return 0, false
	}
	return 100 * (b1 - b0) / (t1 - t0), true
}

// gate enforces the rules of a machine's config.yaml and records the
// conditions of the run.
type gate struct {
	rules   Rules
	wait    time.Duration
	poll    time.Duration
	cpus    []int
	lenient bool // warn where a rule is broken, and measure anyway
	noisy   bool // a rule was broken
	cond    Conditions
	// next names what a wait holds up, for its messages.
	next string
	// full is the frequency in MHz that the measured CPUs reached under
	// load when timing started.
	full   float64
	warned map[string]bool
}

func newGate(cfg *Config, mc *Machine, cpus []int) *gate {
	g := &gate{
		rules: mc.Require,
		wait:  time.Duration(mc.Wait) * time.Second,
		poll:  2 * time.Second,
		cpus:  cpus,
		// A quick run is a smoke test; it never refuses.
		lenient: cfg.Noisy || cfg.Quick,
		warned:  map[string]bool{},
	}
	if !g.rules.empty() {
		rules := g.rules
		g.cond.Require = &rules
	}
	return g
}

// broken handles a rule that is not met: it ends the run, or in a noisy
// run warns once per rule.
func (g *gate) broken(rule, what string) error {
	logbook.add("broken", "rule=%s lenient=%v what=%q", rule, g.lenient,
		what)
	if !g.lenient {
		return fmt.Errorf("%s\n  (rule %s of %s; BENCH-NOISY=1 measures "+
			"anyway and marks the data set as noisy)", what, rule,
			machineConfig)
	}
	g.noisy = true
	if !g.warned[rule] {
		g.warned[rule] = true
		g.cond.Broken = append(g.cond.Broken, rule)
		fmt.Fprintf(os.Stderr, "noisy %s (rule %s)\n", what, rule)
	}
	return nil
}

// settings checks the rules about how the machine is set up. They do
// not change during a run, so this is done once, before anything is
// built.
func (g *gate) settings() error {
	c := &g.cond
	c.Power = powerSource()
	c.Governor = governorOf(g.cpus, g.rules.Governor)
	c.EnergyPreference = cpufreq(0, "energy_performance_preference")
	c.PlatformProfile = readTrim("/sys/firmware/acpi/platform_profile")
	c.Turbo = turbo()
	logbook.add("settings", "power=%s governor=%s energy_preference=%s "+
		"platform_profile=%s turbo=%s %s", c.Power, c.Governor,
		c.EnergyPreference, c.PlatformProfile, c.Turbo, logbook.state())
	if t, ok := packageTemp(); ok {
		c.TempStart, c.TempMax = t, t
	}
	for _, check := range []struct{ rule, want, got, fix string }{
		{"power", g.rules.Power, c.Power, ""},
		{"governor", g.rules.Governor, c.Governor,
			"; set it with: sudo cpupower frequency-set -g " +
				g.rules.Governor},
		{"energy_preference", g.rules.EnergyPreference,
			c.EnergyPreference,
			"; set it with: powerprofilesctl set " +
				g.rules.EnergyPreference},
		{"platform_profile", g.rules.PlatformProfile, c.PlatformProfile,
			"; set it with: powerprofilesctl set " +
				g.rules.PlatformProfile},
	} {
		switch {
		case check.want == "" || check.got == check.want:
		case check.got == "":
			fmt.Fprintf(os.Stderr,
				"note  cannot read %s on this system, not checked\n",
				check.rule)
		default:
			if err := g.broken(check.rule, fmt.Sprintf(
				"%s is %s, not %s%s", check.rule, check.got, check.want,
				check.fix)); err != nil {
				return err
			}
		}
	}
	return nil
}

// hold waits until a reading is at most its limit. It returns the first
// reading, which is the state the machine was found in.
func (g *gate) hold(rule, what string, limit float64,
	read func() (float64, bool)) (float64, error) {
	return g.keep(rule, what, limit, false, read)
}

// keep is hold for either kind of limit: with floor the reading has to be
// at least the limit.
func (g *gate) keep(rule, what string, limit float64, floor bool,
	read func() (float64, bool)) (float64, error) {
	met := func(x float64) bool {
		if floor {
			return x >= limit
		}
		return x <= limit
	}
	side, goal := "above", "within"
	if floor {
		side, goal = "below", "at least"
	}
	first, ok := read()
	logbook.add("check", "rule=%s value=%.1f limit=%.1f read=%v %s", rule,
		first, limit, ok, logbook.state())
	if !ok || limit <= 0 || met(first) {
		return first, nil
	}
	x := first
	if !g.lenient && g.wait > 0 {
		fmt.Fprintf(os.Stderr,
			"wait  %s is %.1f, waiting up to %.0fs for %.1f to start %s\n",
			what, x, g.wait.Seconds(), limit, g.next)
		start := time.Now()
		for !met(x) && time.Since(start) < g.wait {
			time.Sleep(g.poll)
			if y, ok := read(); ok {
				x = y
			}
			logbook.add("wait", "rule=%s value=%.1f limit=%.1f %s", rule,
				x, limit, logbook.state())
		}
		waited := time.Since(start).Seconds()
		g.cond.Waited = round(g.cond.Waited+waited, 1)
		if met(x) {
			fmt.Fprintf(os.Stderr,
				"ok    %s is %.1f after %.0fs, %s %.1f. starting %s\n",
				what, x, waited, goal, limit, g.next)
			logbook.add("ok", "rule=%s value=%.1f limit=%.1f waited=%.1f %s",
				rule, x, limit, waited, logbook.state())
			return first, nil
		}
	}
	return first, g.broken(rule, fmt.Sprintf(
		"%s is %.1f, %s the limit of %.1f", what, x, side, limit))
}

// calm checks the load average. That works only while nothing is being
// timed, since a timed run is itself a load of 1.
func (g *gate) calm(timed bool) error {
	g.next = "the builds"
	if timed {
		g.next = "the timed runs"
	}
	x, err := g.hold("max_load", "the load average", g.rules.MaxLoad,
		loadAverage)
	if timed && err == nil && g.rules.MinSpeed > 0 {
		g.full, _ = loadedMHz(g.cpus)
		logbook.add("speed", "full_mhz=%.0f %s", g.full, logbook.state())
	}
	if timed {
		g.cond.LoadTimed = x
	} else {
		g.cond.LoadStart = x
	}
	return err
}

// quiet is checked before the named workload starts: nothing else may
// be using the CPUs, and the package must have cooled down.
func (g *gate) quiet(name string) error {
	g.next = "'" + name + "'"
	busy, err := g.hold("max_busy", "the CPU use of other processes (%)",
		g.rules.MaxBusy, func() (float64, bool) {
			return busyShare(500 * time.Millisecond)
		})
	if err != nil {
		return err
	}
	g.cond.BusyMax = round(max(g.cond.BusyMax, busy), 1)
	temp, err := g.hold("max_temp", "the CPU temperature (C)",
		g.rules.MaxTemp, packageTemp)
	g.cond.TempMax = max(g.cond.TempMax, temp)
	return err
}

// spreadFloor is the wall time in milliseconds below which the spread is
// not judged: a run that short is mostly process startup, which varies
// by more than any sensible limit.
const spreadFloor = 50

// spread is the widest relative spread of a workload's wall times over
// its variants, in percent. Runs shorter than spreadFloor do not count.
func spread(w *WorkloadResult) float64 {
	widest := 0.0
	for _, r := range w.Variants {
		if r.Status == "ok" && r.Wall != nil && r.Wall.Median >= spreadFloor {
			widest = max(widest, 100*r.Wall.Stddev/r.Wall.Median)
		}
	}
	return widest
}

// measured counts the variants of a workload that have timings.
func measured(w *WorkloadResult) int {
	n := 0
	for _, r := range w.Variants {
		if r.Status == "ok" {
			n++
		}
	}
	return n
}

// loadedMHz keeps the given CPUs (all of them when there are none given)
// busy for a moment and returns the median frequency they ran at. A CPU
// that the firmware has throttled shows it only while it works.
func loadedMHz(cpus []int) (float64, bool) {
	if len(cpus) == 0 {
		for n := 0; n < runtime.NumCPU(); n++ {
			cpus = append(cpus, n)
		}
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range cpus {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for x := 1; ; x++ {
				if x%4096 == 0 {
					select {
					case <-stop:
						return
					default:
					}
				}
			}
		}()
	}
	time.Sleep(200 * time.Millisecond)
	var mhz []float64
	for _, n := range cpus {
		khz, err := strconv.Atoi(cpufreq(n, "scaling_cur_freq"))
		if err == nil {
			mhz = append(mhz, float64(khz)/1000)
		}
	}
	close(stop)
	wg.Wait()
	if len(mhz) == 0 {
		return 0, false
	}
	sort.Float64s(mhz)
	return mhz[len(mhz)/2], true
}

// recovered is checked before a workload is measured again: its spread
// may come from the firmware having slowed the CPUs down, which lasts
// for a while and shows in neither the temperature nor the CPU use.
func (g *gate) recovered() error {
	if g.full <= 0 {
		return nil
	}
	_, err := g.keep("min_speed", "the CPU speed under load (% of full)",
		g.rules.MinSpeed, true, func() (float64, bool) {
			mhz, ok := loadedMHz(g.cpus)
			return round(100*mhz/g.full, 1), ok
		})
	return err
}
