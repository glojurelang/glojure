package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// machineConfig is the file in the store that says how one tester's
// machine measures. It lives on the data branch, next to the data sets
// it governed.
const machineConfig = "config.yaml"

// Machine is the content of config.yaml.
type Machine struct {
	CPUs    string `yaml:"cpus,omitempty"`
	Runs    int    `yaml:"runs,omitempty"`
	Wait    int    `yaml:"wait,omitempty"`
	Require Rules  `yaml:"require,omitempty"`
}

// Rules are the conditions a run has to meet. An empty or zero rule is
// not enforced.
type Rules struct {
	Power            string  `yaml:"power,omitempty"`
	Governor         string  `yaml:"governor,omitempty"`
	EnergyPreference string  `yaml:"energy_preference,omitempty"`
	PlatformProfile  string  `yaml:"platform_profile,omitempty"`
	MaxLoad          float64 `yaml:"max_load,omitempty"`
	MaxBusy          float64 `yaml:"max_busy,omitempty"`
	MaxTemp          float64 `yaml:"max_temp,omitempty"`
	MaxSpread        float64 `yaml:"max_spread,omitempty"`
	MinSpeed         float64 `yaml:"min_speed,omitempty"`
}

func (r Rules) empty() bool { return r == Rules{} }

// parseMachine reads a config.yaml. A key it does not know is an error,
// so a typo cannot switch a rule off.
func parseMachine(name string, data []byte) (*Machine, error) {
	mc := &Machine{}
	if !blank(data) {
		err := yaml.Load(data, mc, yaml.WithKnownFields())
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if mc.CPUs == "" {
		mc.CPUs = "auto"
	}
	if mc.Runs == 0 {
		mc.Runs = 10
	}
	if mc.Wait == 0 {
		mc.Wait = 300
	}
	if mc.Runs < 1 || mc.Wait < 0 {
		return nil, fmt.Errorf("%s: runs must be at least 1 and wait 0 or more",
			name)
	}
	switch mc.Require.Power {
	case "", "ac", "battery":
	default:
		return nil, fmt.Errorf("%s: power must be ac or battery, not %q",
			name, mc.Require.Power)
	}
	return mc, nil
}

// blank reports whether a YAML text holds only comments, which is a
// config that leaves everything at its default.
func blank(data []byte) bool {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return false
		}
	}
	return true
}

// loadMachine returns the config of the store. A store without one gets
// a copy of the default, for its tester to adjust.
func loadMachine(cfg *Config) (*Machine, error) {
	path := filepath.Join(cfg.Store, machineConfig)
	data, err := os.ReadFile(path)
	if err != nil {
		fallback := filepath.Join(cfg.Dir, "store", machineConfig)
		if data, err = os.ReadFile(fallback); err != nil {
			return parseMachine(machineConfig, nil)
		}
		if info, err := os.Stat(cfg.Store); err == nil && info.IsDir() {
			if os.WriteFile(path, data, 0o644) == nil {
				fmt.Fprintln(os.Stderr, "wrote", path,
					"(the rules of this machine, adjust them there)")
			}
		} else {
			path = fallback
		}
	}
	return parseMachine(path, data)
}

// parseCPUs reads a CPU list like 0-3,8 into sorted CPU numbers.
func parseCPUs(list string) ([]int, error) {
	seen := map[int]bool{}
	for _, part := range strings.Split(strings.TrimSpace(list), ",") {
		lo, hi, isRange := strings.Cut(strings.TrimSpace(part), "-")
		a, err := strconv.Atoi(lo)
		b := a
		if err == nil && isRange {
			b, err = strconv.Atoi(hi)
		}
		if err != nil || a < 0 || b < a || b >= maxCPUs {
			return nil, fmt.Errorf("bad CPU list %q", list)
		}
		for n := a; n <= b; n++ {
			seen[n] = true
		}
	}
	var cpus []int
	for n := range seen {
		cpus = append(cpus, n)
	}
	sort.Ints(cpus)
	return cpus, nil
}

// formatCPUs writes sorted CPU numbers as a list like 0-3,8.
func formatCPUs(cpus []int) string {
	var parts []string
	for i := 0; i < len(cpus); {
		j := i
		for j+1 < len(cpus) && cpus[j+1] == cpus[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d-%d", cpus[i], cpus[j]))
		} else {
			parts = append(parts, strconv.Itoa(cpus[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

// maxCPUs is the size of the affinity mask.
const maxCPUs = 1024

// pinnedCPUs returns the CPUs that a setting names: nothing for all (no
// pinning), the performance cores of a hybrid CPU for auto.
func pinnedCPUs(setting string) ([]int, error) {
	switch setting {
	case "", "all":
		return nil, nil
	case "auto":
		setting = readTrim("/sys/devices/cpu_core/cpus")
		if setting == "" {
			return nil, nil
		}
	}
	return parseCPUs(setting)
}
