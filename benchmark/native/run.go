package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v4"
)

// Results is the content of a results file.
type Results struct {
	Meta      Meta                   `yaml:"meta"`
	Binaries  map[string]*BinaryInfo `yaml:"binaries,omitempty"`
	Workloads []WorkloadResult       `yaml:"workloads"`
}

// Meta records what was measured, with what, and where.
type Meta struct {
	Date          string            `yaml:"date"`
	Machine       string            `yaml:"machine"`
	OS            string            `yaml:"os"`
	Arch          string            `yaml:"arch"`
	Kernel        string            `yaml:"kernel,omitempty"`
	CPU           string            `yaml:"cpu,omitempty"`
	Cores         int               `yaml:"cores"`
	Runs          int               `yaml:"runs"`
	Quick         bool              `yaml:"quick,omitempty"`
	Partial       bool              `yaml:"partial,omitempty"`
	GlojureCommit string            `yaml:"glojure_commit"`
	GlojureDirty  bool              `yaml:"glojure_dirty,omitempty"`
	CommitDate    string            `yaml:"glojure_commit_date,omitempty"`
	Version       string            `yaml:"version,omitempty"`
	GloatVersion  string            `yaml:"gloat_version"`
	GloatCommit   string            `yaml:"gloat_commit,omitempty"`
	Go            string            `yaml:"go,omitempty"`
	GraalVM       string            `yaml:"graalvm,omitempty"`
	Env           map[string]string `yaml:"env,omitempty"`
}

// BinaryInfo describes the binary of one variant.
type BinaryInfo struct {
	Status       string  `yaml:"status"` // ok, or why the build failed
	BinaryBytes  int64   `yaml:"binary_bytes,omitempty"`
	BuildSeconds float64 `yaml:"build_seconds,omitempty"`
}

// WorkloadResult holds every variant's measurements for one workload.
type WorkloadResult struct {
	Name     string                    `yaml:"name"`
	Category string                    `yaml:"category"`
	Arg      string                    `yaml:"arg,omitempty"`
	Variants map[string]*VariantResult `yaml:"variants,omitempty"`
}

// VariantResult holds one binary's measurements of one workload. Times are
// milliseconds.
type VariantResult struct {
	Status string `yaml:"status"` // ok, or what went wrong
	// Failure is the kind of failure: build (the workload or the binary
	// does not compile), run (it exits with an error, a panic mostly),
	// output (it prints the wrong result) or timeout.
	Failure    string  `yaml:"failure,omitempty"`
	Wall       *Stats  `yaml:"wall_ms,omitempty"`
	UserMedian float64 `yaml:"user_ms_median,omitempty"`
	SysMedian  float64 `yaml:"sys_ms_median,omitempty"`
	// CPURatio is (user + sys) / wall: above 1 means more than one core
	// was busy, which for these programs is mostly the garbage collector.
	CPURatio  float64  `yaml:"cpu_ratio,omitempty"`
	RSSMedian int64    `yaml:"rss_kb_median,omitempty"`
	RSSMax    int64    `yaml:"rss_kb_max,omitempty"`
	Samples   *Samples `yaml:"samples,omitempty"`
}

// Stats summarizes a list of samples.
type Stats struct {
	Min    float64 `yaml:"min"`
	Median float64 `yaml:"median"`
	P95    float64 `yaml:"p95"`
	Stddev float64 `yaml:"stddev"`
}

// Samples are the raw measurements, one entry per timed run.
type Samples struct {
	Wall []float64 `yaml:"wall_ms,flow"`
	User []float64 `yaml:"user_ms,flow"`
	Sys  []float64 `yaml:"sys_ms,flow"`
	RSS  []int64   `yaml:"rss_kb,flow"`
}

func round(x float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(x*p) / p
}

func sorted(xs []float64) []float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := sorted(xs)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// percentile uses the nearest-rank method.
func percentile(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := sorted(xs)
	rank := int(math.Ceil(p / 100 * float64(len(s))))
	return s[min(max(rank, 1), len(s))-1]
}

func stddev(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	mean := 0.0
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	sum := 0.0
	for _, x := range xs {
		sum += (x - mean) * (x - mean)
	}
	return math.Sqrt(sum / float64(len(xs)-1))
}

func geomean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += math.Log(x)
	}
	return math.Exp(sum / float64(len(xs)))
}

func summarize(xs []float64) *Stats {
	return &Stats{
		Min:    round(sorted(xs)[0], 3),
		Median: round(median(xs), 3),
		P95:    round(percentile(xs, 95), 3),
		Stddev: round(stddev(xs), 3),
	}
}

// sample is one measured process run.
type sample struct {
	wall, user, sys float64 // milliseconds
	rssKB           int64
}

// maxRSSKB converts ru_maxrss, which is bytes on macOS and KB elsewhere.
func maxRSSKB(ru *syscall.Rusage) int64 {
	if runtime.GOOS == "darwin" {
		return int64(ru.Maxrss) / 1024
	}
	return int64(ru.Maxrss)
}

func tvMillis(tv syscall.Timeval) float64 {
	return float64(tv.Sec)*1e3 + float64(tv.Usec)/1e3
}

// timeoutError is a run that was stopped after the time it was allowed.
type timeoutError time.Duration

func (e timeoutError) Error() string {
	return fmt.Sprintf("timed out after %s", time.Duration(e))
}

// fail records why a variant has no measurements.
func (r *VariantResult) fail(kind, status string) {
	r.Failure, r.Status = kind, status
}

// failRun records a run that did not finish properly.
func (r *VariantResult) failRun(err error) {
	var timeout timeoutError
	if errors.As(err, &timeout) {
		r.fail("timeout", err.Error())
		return
	}
	r.fail("run", "run failed: "+err.Error())
}

// runOnce runs one workload of a binary. With capture it returns stdout, otherwise stdout
// goes to the null device so every variant pays the same output cost.
func runOnce(path, name, arg string, timeout time.Duration, capture bool) (
	sample, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, name, arg)
	var stdout, stderr bytes.Buffer
	if capture {
		cmd.Stdout = &stdout
	} else {
		null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		if err != nil {
			return sample{}, nil, err
		}
		defer null.Close()
		cmd.Stdout = null
	}
	cmd.Stderr = &stderr
	start := time.Now()
	err := cmd.Run()
	wall := time.Since(start)
	if ctx.Err() != nil {
		return sample{}, nil, timeoutError(timeout)
	}
	if err != nil {
		return sample{}, nil, fmt.Errorf("%v: %s", err,
			lastLines(stderr.String(), 2))
	}
	s := sample{wall: float64(wall.Nanoseconds()) / 1e6}
	if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
		s.user = tvMillis(ru.Utime)
		s.sys = tvMillis(ru.Stime)
		s.rssKB = maxRSSKB(ru)
	}
	return s, stdout.Bytes(), nil
}

// matches compares a program's stdout with a manifest value, which is
// either the exact text (without the final newline) or "sha256:<hex>" of
// the full output for programs that print a lot.
func matches(out []byte, expected string) bool {
	if hash, ok := strings.CutPrefix(expected, "sha256:"); ok {
		sum := sha256.Sum256(out)
		return hex.EncodeToString(sum[:]) == hash
	}
	return strings.TrimRight(string(out), "\n") == expected
}

func describe(out []byte) string {
	s := strings.TrimRight(string(out), "\n")
	if len(s) > 120 || strings.Contains(s, "\n") {
		sum := sha256.Sum256(out)
		return "sha256:" + hex.EncodeToString(sum[:])
	}
	return s
}

func (r *VariantResult) fill(samples []sample) {
	s := &Samples{}
	var cpu []float64
	var rss []float64
	for _, x := range samples {
		s.Wall = append(s.Wall, round(x.wall, 3))
		s.User = append(s.User, round(x.user, 3))
		s.Sys = append(s.Sys, round(x.sys, 3))
		s.RSS = append(s.RSS, x.rssKB)
		cpu = append(cpu, x.user+x.sys)
		rss = append(rss, float64(x.rssKB))
	}
	r.Samples = s
	r.Wall = summarize(s.Wall)
	r.UserMedian = round(median(s.User), 3)
	r.SysMedian = round(median(s.Sys), 3)
	if r.Wall.Median > 0 {
		r.CPURatio = round(median(cpu)/r.Wall.Median, 2)
	}
	r.RSSMedian = int64(median(rss))
	r.RSSMax = int64(percentile(rss, 100))
}

// measure verifies and times every variant of one workload.
func measure(cfg *Config, w Workload, vs []Variant,
	bins map[string]Binary) *WorkloadResult {
	arg, expected := w.Arg, w.Expected
	if cfg.Quick {
		arg, expected = w.QuickArg, w.QuickExpected
	}
	res := &WorkloadResult{Name: w.Name, Category: w.Category, Arg: arg,
		Variants: map[string]*VariantResult{}}
	timeout := time.Duration(cfg.Timeout) * time.Second

	// The verification run doubles as the warm-up run: it pulls the
	// binary into the page cache before anything is timed.
	var ready []Variant
	for _, v := range vs {
		b := bins[v.Name]
		r := &VariantResult{Status: "ok"}
		res.Variants[v.Name] = r
		if b.Err != "" {
			r.fail("build", b.Err)
			continue
		}
		if why, bad := b.Meta.Failed[w.Name]; bad {
			r.fail("build", why)
			continue
		}
		_, out, err := runOnce(b.Path, w.Name, arg, timeout, true)
		switch {
		case err != nil:
			r.failRun(err)
		case !matches(out, expected):
			r.fail("output", fmt.Sprintf("wrong output: got %s, want %s",
				describe(out), expected))
		default:
			ready = append(ready, v)
		}
	}

	// Each round runs every variant once. The starting variant rotates so
	// that drift (thermal, background load) is spread over all of them.
	samples := map[string][]sample{}
	for n := 0; n < cfg.Runs; n++ {
		for i := range ready {
			v := ready[(i+n)%len(ready)]
			r := res.Variants[v.Name]
			if r.Status != "ok" {
				continue
			}
			s, _, err := runOnce(bins[v.Name].Path, w.Name, arg, timeout, false)
			if err != nil {
				r.failRun(err)
				continue
			}
			samples[v.Name] = append(samples[v.Name], s)
		}
	}
	for _, v := range ready {
		r := res.Variants[v.Name]
		if r.Status == "ok" && len(samples[v.Name]) > 0 {
			r.fill(samples[v.Name])
		}
	}
	return res
}

func loadResults(path string) (*Results, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseResults(path, data)
}

func parseResults(name string, data []byte) (*Results, error) {
	var r Results
	if err := yaml.Load(data, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &r, nil
}

func writeResults(path string, r *Results) error {
	data, err := yaml.Dump(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// runSuite builds and measures the selected workloads. It returns the
// results and the number of variants that failed.
func runSuite(cfg *Config) (*Results, int, error) {
	if cfg.Runs < 1 {
		return nil, 0, errors.New("-runs must be at least 1")
	}
	m, err := loadManifest(filepath.Join(cfg.Dir, "manifest.yaml"))
	if err != nil {
		return nil, 0, err
	}
	ws, vs, err := cfg.selection(m)
	if err != nil {
		return nil, 0, err
	}
	bins, tc, err := buildAll(cfg, m, vs)
	if err != nil {
		return nil, 0, err
	}

	res := &Results{Meta: Meta{
		Date:          time.Now().UTC().Format(time.RFC3339),
		Machine:       cfg.machine(),
		OS:            runtime.GOOS,
		Arch:          runtime.GOARCH,
		Kernel:        output("", "uname", "-r"),
		CPU:           cpuModel(),
		Cores:         runtime.NumCPU(),
		Runs:          cfg.Runs,
		Quick:         cfg.Quick,
		Partial:       cfg.partial(),
		GlojureCommit: tc.GlojureCommit,
		CommitDate:    cfg.commitDate,
		Version:       cfg.version,
		GlojureDirty:  tc.GlojureDirty,
		GloatVersion:  tc.GloatVersion,
		GloatCommit:   tc.GloatCommit,
		GraalVM:       tc.GraalVM,
	}}
	// These change how a Glojure binary behaves, so record them when set.
	for _, name := range []string{"GOGC", "GOMEMLIMIT", "GOMAXPROCS",
		"GODEBUG"} {
		if value, ok := os.LookupEnv(name); ok {
			if res.Meta.Env == nil {
				res.Meta.Env = map[string]string{}
			}
			res.Meta.Env[name] = value
		}
	}

	res.Meta.Go = goVersionOf(bins["glj"].Path)
	res.Binaries = map[string]*BinaryInfo{}
	for _, v := range vs {
		b := bins[v.Name]
		info := &BinaryInfo{Status: "ok", BinaryBytes: b.Meta.BinaryBytes,
			BuildSeconds: b.Meta.BuildSeconds}
		if b.Err != "" {
			info.Status = b.Err
		}
		res.Binaries[v.Name] = info
	}

	failures := 0
	for i, w := range ws {
		wr := measure(cfg, w, vs, bins)
		res.Workloads = append(res.Workloads, *wr)
		line := fmt.Sprintf("run   [%d/%d] %-22s", i+1, len(ws), w.Name)
		for _, v := range vs {
			r := wr.Variants[v.Name]
			if r.Status != "ok" {
				failures++
				line += fmt.Sprintf(" %s=FAILED", v.Name)
				fmt.Fprintf(os.Stderr, "      %s %s: %s\n", w.Name, v.Name,
					r.Status)
			} else {
				line += fmt.Sprintf(" %s=%.0fms", v.Name, r.Wall.Median)
			}
		}
		fmt.Fprintln(os.Stderr, line)
	}
	return res, failures, nil
}
