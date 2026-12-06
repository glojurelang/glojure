package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// runLog is the log of one session: every check of the machine and every
// timed run, with the state of the machine at that moment. It is there
// to find out afterwards why a data set came out as it did.
//
// A line is the time (UTC), an event and key=value fields.
type runLog struct {
	file *os.File
	path string
	cpus []int
}

// logbook is the log of this invocation; nil until a suite is opened.
// A nil log takes every call and writes nothing.
var logbook *runLog

// logDir is where a session is logged: next to the data sets, or with
// the runs that never reach the data branch.
func logDir(cfg *Config) string {
	if cfg.Quick || cfg.partial() {
		return filepath.Join(cfg.Cache, "compare", "log")
	}
	return filepath.Join(cfg.Store, "log")
}

// logName is the file of the session: its time and what was measured,
// like 20261206T163653Z-v0.7.21.log.
func logName(tag string) string {
	name := session
	if tag != "" {
		name += "-" + strings.NewReplacer("/", "-", " ", "-").Replace(tag)
	}
	return name + ".log"
}

// openLog starts the log of the session. A log that cannot be written
// is reported and does not stop the run.
func openLog(cfg *Config, cpus []int) *runLog {
	dir := logDir(cfg)
	path := filepath.Join(dir, logName(cfg.logTag))
	err := os.MkdirAll(dir, 0o755)
	var file *os.File
	if err == nil {
		file, err = os.OpenFile(path,
			os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "note  no log:", err)
		return nil
	}
	fmt.Fprintln(os.Stderr, "log  ", path)
	if len(cpus) == 0 {
		for n := 0; n < runtime.NumCPU(); n++ {
			cpus = append(cpus, n)
		}
	}
	l := &runLog{file: file, path: path, cpus: cpus}
	// A run that is stopped from outside says so in its log, and never
	// ends with status 0.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		sig := <-stop
		l.add("killed", "exit=130 signal=%q %s", sig.String(), l.state())
		fmt.Fprintln(os.Stderr, "\nerror: stopped by", sig, "- nothing stored")
		os.Exit(130)
	}()
	return l
}

// add writes one line.
func (l *runLog) add(event, format string, args ...any) {
	if l == nil {
		return
	}
	fmt.Fprintf(l.file, "%s %-8s %s\n",
		time.Now().UTC().Format("15:04:05.000"), event,
		fmt.Sprintf(format, args...))
}

// state describes the machine right now: the three load averages, the
// package temperature and the frequency of the measured CPUs in MHz.
func (l *runLog) state() string {
	if l == nil {
		return ""
	}
	load := strings.Fields(readTrim("/proc/loadavg"))
	if len(load) > 3 {
		load = load[:3]
	}
	temp := "-"
	if t, ok := packageTemp(); ok {
		temp = strconv.FormatFloat(t, 'f', 0, 64)
	}
	var mhz []string
	for _, n := range l.cpus {
		khz, err := strconv.Atoi(cpufreq(n, "scaling_cur_freq"))
		if err != nil {
			continue
		}
		mhz = append(mhz, strconv.Itoa(khz/1000))
	}
	return fmt.Sprintf("load=%s temp=%s mhz=%s", strings.Join(load, ","),
		temp, strings.Join(mhz, ","))
}
