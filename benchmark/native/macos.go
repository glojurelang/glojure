package main

import (
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// macOS has no /proc or /sys, so the state of the machine is read from
// the output of its own tools. What cannot be read without root (the
// temperature, the CPU frequency) is not checked there.
var onMac = runtime.GOOS == "darwin"

// macPower reads `pmset -g batt`, which starts with a line like
// Now drawing from 'AC Power'.
func macPower(batt string) string {
	line, _, _ := strings.Cut(batt, "\n")
	switch {
	case strings.Contains(line, "'AC Power'"):
		return "ac"
	case strings.Contains(line, "'Battery Power'"),
		strings.Contains(line, "'UPS Power'"):
		return "battery"
	}
	return ""
}

// macLoad reads `sysctl -n vm.loadavg`, like { 2.21 1.80 1.07 }.
func macLoad(loadavg string) (float64, bool) {
	fields := strings.Fields(strings.Trim(loadavg, "{} \n"))
	if len(fields) == 0 {
		return 0, false
	}
	x, err := strconv.ParseFloat(fields[0], 64)
	return x, err == nil
}

var macIdle = regexp.MustCompile(`CPU usage:.* ([0-9.]+)% idle`)

// macBusy reads the percent of all CPUs in use from `top -l 2`. The
// first sample of top covers the time since boot, so the last line like
// CPU usage: 3.40% user, 5.12% sys, 91.48% idle counts.
func macBusy(top string) (float64, bool) {
	all := macIdle.FindAllStringSubmatch(top, -1)
	if len(all) < 2 {
		return 0, false
	}
	idle, err := strconv.ParseFloat(all[len(all)-1][1], 64)
	if err != nil || idle > 100 {
		return 0, false
	}
	return round(100-idle, 1), true
}

// macBusyShare is busyShare for macOS. top takes whole seconds between
// its samples, so d is rounded up.
func macBusyShare(d time.Duration) (float64, bool) {
	secs := int((d + time.Second - 1) / time.Second)
	return macBusy(output("", "top", "-l", "2", "-n", "0", "-s",
		strconv.Itoa(max(secs, 1))))
}
