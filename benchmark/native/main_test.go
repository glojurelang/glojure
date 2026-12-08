package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestStats(t *testing.T) {
	xs := []float64{5, 1, 4, 2, 3, 100}
	if got := median(xs); !near(got, 3.5) {
		t.Errorf("median = %v", got)
	}
	if got := median([]float64{3, 1, 2}); !near(got, 2) {
		t.Errorf("odd median = %v", got)
	}
	if got := percentile(xs, 95); !near(got, 100) {
		t.Errorf("p95 = %v", got)
	}
	if got := percentile(xs, 50); !near(got, 3) {
		t.Errorf("p50 = %v", got)
	}
	if got := stddev([]float64{2, 4, 4, 4, 5, 5, 7, 9}); !near(got,
		math.Sqrt(32.0/7)) {
		t.Errorf("stddev = %v", got)
	}
	if got := geomean([]float64{0.5, 2, 4, 0.25}); !near(got, 1) {
		t.Errorf("geomean = %v", got)
	}
	if got := stddev([]float64{1}); got != 0 {
		t.Errorf("stddev of one sample = %v", got)
	}
}

func TestMatches(t *testing.T) {
	if !matches([]byte("[1 2]\n"), "[1 2]") {
		t.Error("exact output should match")
	}
	if matches([]byte("[1 3]\n"), "[1 2]") {
		t.Error("different output should not match")
	}
	const sum = "sha256:" +
		"a948904f2f0f479b8f8197694b30184b0d2ed1c1cd2a1ec0fb85d299a192a447"
	if !matches([]byte("hello world\n"), sum) {
		t.Error("sha256 of the output should match")
	}
	if matches([]byte("hello world"), sum) {
		t.Error("sha256 covers the final newline")
	}
}

func TestSlug(t *testing.T) {
	got := slug("linux-amd64-13th Gen Intel(R) Core(TM) i7-1365U")
	if want := "linux-amd64-13th-gen-intel-core-i7-1365u"; got != want {
		t.Errorf("slug = %q, want %q", got, want)
	}
}

func TestManifest(t *testing.T) {
	m, err := loadManifest("manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range m.Workloads {
		if _, err := os.Stat(filepath.Join("workloads",
			w.Name+".clj")); err != nil {
			t.Errorf("%s: %v", w.Name, err)
		}
	}
	if len(m.Workloads) < 20 {
		t.Errorf("only %d workloads", len(m.Workloads))
	}
	files, _ := filepath.Glob("workloads/*.clj")
	if len(files) != len(m.Workloads) {
		t.Errorf("%d workload files, %d manifest entries", len(files),
			len(m.Workloads))
	}

	bad := filepath.Join(t.TempDir(), "manifest.yaml")
	text := "workloads:\n- name: x\n  category: c\n  arg: 1\n"
	if err := os.WriteFile(bad, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(bad); err == nil {
		t.Error("a workload without expected output should be rejected")
	}
}

func TestMainSourceEmpty(t *testing.T) {
	// (:require) without a namespace does not compile.
	if none := mainSource(nil); strings.Contains(none, ":require") {
		t.Errorf("entry point without workloads:\n%s", none)
	}
	if got := clip("abcdef", 3); got != "abc..." {
		t.Errorf("clip = %q", got)
	}
}

func TestSelection(t *testing.T) {
	m := &Manifest{Workloads: []Workload{{Name: "fib"}, {Name: "fib2"},
		{Name: "hello"}}}
	cfg := &Config{Workloads: "fib|hello", Variants: "glj,graal-O3"}
	ws, vs, err := cfg.selection(m)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 2 || ws[0].Name != "fib" || ws[1].Name != "hello" {
		t.Errorf("workloads = %v", ws)
	}
	if len(vs) != 2 || vs[1].Level != "3" {
		t.Errorf("variants = %v", vs)
	}
	if _, _, err := (&Config{Variants: "jvm"}).selection(m); err == nil {
		t.Error("unknown variant should be rejected")
	}
	if _, _, err := (&Config{Workloads: "nope"}).selection(m); err == nil {
		t.Error("a filter matching nothing should be rejected")
	}
}

// result builds a workload result from median wall times per variant.
// The fastest run is 5 percent below the median.
func result(name string, times map[string]float64) WorkloadResult {
	w := WorkloadResult{Name: name, Category: "c",
		Variants: map[string]*VariantResult{}}
	for variant, ms := range times {
		r := &VariantResult{Status: "ok"}
		if ms <= 0 {
			r.Status = "run failed"
		} else {
			r.Wall = &Stats{Min: ms * 0.95, Median: ms, P95: ms * 1.1}
		}
		w.Variants[variant] = r
	}
	return w
}

func TestResultsRoundTrip(t *testing.T) {
	w := result("fib", map[string]float64{"glj": 200, "graal-O1": 4000,
		"graal-O2": 3900, "graal-O3": 3000})
	w.Variants["glj"].fill([]sample{
		{wall: 210, user: 200, sys: 5, rssKB: 11000},
		{wall: 190, user: 185, sys: 4, rssKB: 12000},
		{wall: 200, user: 190, sys: 6, rssKB: 11500},
	})
	res := &Results{
		Meta: Meta{Machine: "test", Runs: 3, GlojureCommit: "abc1234"},
		Binaries: map[string]*BinaryInfo{
			"glj": {Status: "ok", BinaryBytes: 1 << 20, BuildSeconds: 2.5}},
		Workloads: []WorkloadResult{w,
			{Name: "gap", Category: "c",
				Variants: map[string]*VariantResult{"glj": {
					Status: "run failed: boom", Failure: "run"}}}},
	}
	path := filepath.Join(t.TempDir(), "sub", "results.yaml")
	if err := writeResults(path, res); err != nil {
		t.Fatal(err)
	}
	back, err := loadResults(path)
	if err != nil {
		t.Fatal(err)
	}
	glj := back.Workloads[0].Variants["glj"]
	if glj.Wall.Median != 200 || glj.Wall.Min != 190 || glj.RSSMax != 12000 ||
		len(glj.Samples.Wall) != 3 || glj.CPURatio != 0.98 {
		t.Errorf("glj after round trip = %+v %+v", glj, glj.Wall)
	}

	if b := back.Binaries["glj"]; b == nil || b.BinaryBytes != 1<<20 {
		t.Errorf("binaries after round trip = %+v", back.Binaries)
	}

	var buf bytes.Buffer
	writeTable(&buf, back)
	table := buf.String()
	for _, want := range []string{
		"fib                           200.0     3000.0     0.07",
		"gap                            run!          -        -",
		"geomean (no startup)                               0.07",
	} {
		if !strings.Contains(table, want) {
			t.Errorf("table lacks %q:\n%s", want, table)
		}
	}
}

func TestResultsLayout(t *testing.T) {
	w := result("fib", map[string]float64{"glj": 200})
	w.Variants["glj"].fill([]sample{
		{wall: 210, user: 200, sys: 5, rssKB: 11000},
		{wall: 190, user: 185, sys: 4, rssKB: 12000},
	})
	path := filepath.Join(t.TempDir(), "results.yaml")
	err := writeResults(path, &Results{Workloads: []WorkloadResult{w}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{
		"\nworkloads:\n- name: fib\n", // sequences are not indented
		"wall_ms: [210, 190]\n",       // raw samples are flow sequences
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("results file lacks %q:\n%s", want, data)
		}
	}
}

func TestManifestUnknownKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.yaml")
	text := "workloads:\n- name: x\n  category: c\n  arg: 1\n" +
		"  expected: 1\n  expcted: 2\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(path); err == nil {
		t.Error("a manifest with an unknown key should be rejected")
	}
}

func TestStorePath(t *testing.T) {
	cfg := &Config{Dir: "d", Cache: "c", Store: "s", Machine: "m"}
	name := dataName("2026-12-04T20:34:00", "abc1234")
	if want := "20261204T2034-abc1234"; name != want {
		t.Errorf("dataName = %q, want %q", name, want)
	}
	if got, want := dataName("2026-11-20T08:00:00", "v0.7.21"),
		"20261120T0800-v0.7.21"; got != want {
		t.Errorf("dataName = %q, want %q", got, want)
	}
	if got, want := cfg.storePath(name, false),
		filepath.Join("s", "20261204T2034-abc1234.yaml"); got != want {
		t.Errorf("storePath = %q, want %q", got, want)
	}
	if got, want := cfg.storePath(name, true), filepath.Join("c", "compare",
		"20261204T2034-abc1234-dirty.yaml"); got != want {
		t.Errorf("dirty storePath = %q, want %q", got, want)
	}
	// Filtered and quick runs stay out of the stored history.
	cfg.Workloads = "fib"
	if got, want := cfg.storePath(name, false), filepath.Join("c", "compare",
		"20261204T2034-abc1234.yaml"); got != want {
		t.Errorf("partial storePath = %q, want %q", got, want)
	}
	// A run with more than the default variants is a full one, a run
	// without one of them is not.
	for variants, want := range map[string]bool{
		"":                               false,
		"glj, graal-O3":                  false,
		"glj,graal-O1,graal-O2,graal-O3": false,
		"glj":                            true,
		"glj,graal-O1":                   true,
	} {
		if got := (&Config{Variants: variants}).partial(); got != want {
			t.Errorf("partial(%q) = %v, want %v", variants, got, want)
		}
	}
}

// TestResolve checks what a commit argument selects, without measuring:
// a missing or unknown one is a usage error, and a stored data set is
// found under the short commit or, for a tag, the version.
func TestResolve(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{
			"-c", "user.name=test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"},
			args...)...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_COMMITTER_DATE=2026-03-04T05:06:07+00:00")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "Code")
	git("tag", "v1.2.3")
	head := output(repo, "git", "rev-parse", "--short", "HEAD")

	store := filepath.Join(repo, "store")
	// Dir has no manifest, so no stored set counts as stale.
	cfg := &Config{Glojure: repo, Store: store, Dir: repo,
		Cache: filepath.Join(repo, "cache")}
	var bad usageError
	for _, spec := range []string{"", "nonsense"} {
		if _, err := resolve(cfg, spec); !errors.As(err, &bad) ||
			!strings.Contains(err.Error(), "c=current") {
			t.Errorf("resolve(%q) = %v, want the options", spec, err)
		}
	}

	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	for spec, name := range map[string]string{
		"HEAD":    "20260304T0506-" + head + ".yaml",
		"current": "20260304T0506-" + head + ".yaml",
		head:      "20260304T0506-" + head + ".yaml",
		"v1.2.3":  "20260304T0506-v1.2.3.yaml",
	} {
		want := filepath.Join(store, name)
		if err := os.WriteFile(want, []byte("meta: {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := resolve(cfg, spec); err != nil || got != want {
			t.Errorf("resolve(%q) = %q, %v, want %q", spec, got, err, want)
		}
		if err := os.Remove(want); err != nil {
			t.Fatal(err)
		}
	}
}

// TestDataSets lists the data sets of a repository with two data
// branches of this machine (one checked out as the store, one that only
// exists as a ref) and one of another machine.
func TestDataSets(t *testing.T) {
	repo := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{
			"-c", "user.name=test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	set := func(path, commit, date string) {
		t.Helper()
		res := &Results{
			Meta: Meta{Machine: "cpu", Runs: 3, GlojureCommit: commit,
				Date: date},
			Binaries: map[string]*BinaryInfo{"glj": {Status: "ok"}},
		}
		if err := writeResults(path, res); err != nil {
			t.Fatal(err)
		}
	}
	git(repo, "init", "-q", "-b", "main")
	git(repo, "commit", "-q", "--allow-empty", "-m", "Code")

	// Data of two other branches: committed, then no longer checked out.
	// Only the one of this machine is listed.
	for branch, commit := range map[string]string{
		"benchmarks/ann/x86-box": "aaa1111",
		"benchmarks/ann/arm-box": "ddd4444",
	} {
		other := filepath.Join(repo, "other")
		git(repo, "worktree", "add", "-q", "--orphan", "-b", branch, other)
		set(filepath.Join(other, commit+".yaml"), commit, "2026-01-01")
		git(other, "add", "-f", ".")
		git(other, "commit", "-q", "-m", "Data")
		git(repo, "worktree", "remove", other)
	}

	// This machine's data: one file committed, one not yet.
	store := filepath.Join(repo, "benchmarks")
	git(repo, "worktree", "add", "-q", "--orphan", "-b",
		"benchmarks/bob/x86-box", store)
	set(filepath.Join(store, "bbb2222.yaml"), "bbb2222", "2026-01-02")
	git(store, "add", "-f", ".")
	git(store, "commit", "-q", "-m", "Data")
	set(filepath.Join(store, "ccc3333.yaml"), "ccc3333", "2026-01-03")

	// A run that is not stored stays in the cache and is not listed.
	cache := filepath.Join(repo, "cache")
	set(filepath.Join(cache, "compare", "ccc3333-dirty.yaml"), "ccc3333",
		"2026-01-04")

	cfg := &Config{Glojure: repo, Store: store, Cache: cache}
	var got []string
	for _, s := range dataSets(cfg) {
		own := ""
		if s.Own {
			own = " own"
		}
		got = append(got, s.ID+" ["+s.Group+"]"+own)
		if !bytes.Contains(s.data, []byte(s.Commit)) {
			t.Errorf("%s: content lacks its commit", s.ID)
		}
	}
	want := []string{
		"bob~x86-box~ccc3333 [bob] own",
		"bob~x86-box~bbb2222 [bob] own",
		"ann~x86-box~aaa1111 [ann]",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("dataSets =\n%s\nwant\n%s", strings.Join(got, "\n"),
			strings.Join(want, "\n"))
	}

	// The index of the store lists its own files only, by file name.
	if err := writeIndex(cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(store, indexName))
	if err != nil {
		t.Fatal(err)
	}
	var listed []DataSet
	if err := json.Unmarshal(data, &listed); err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, s := range listed {
		files = append(files, s.File)
	}
	if strings.Join(files, " ") != "ccc3333.yaml bbb2222.yaml" {
		t.Errorf("index lists %v", files)
	}
}

// TestKeptBinary keeps a GraalVM binary on the data branch and gets it
// back into an empty cache.
func TestKeptBinary(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{Store: filepath.Join(dir, "store")}
	graal := Variant{Name: "graal-O1", Engine: "graalvm", Level: "1"}
	if keptPath(cfg, graal) != "" {
		t.Error("nothing is kept without a store directory")
	}
	if err := os.Mkdir(cfg.Store, 0o755); err != nil {
		t.Fatal(err)
	}
	if keptPath(cfg, Variant{Name: "glj", Engine: "glj"}) != "" {
		t.Error("the Glojure binary is not kept")
	}
	content := bytes.Repeat([]byte("binary "), 1000)
	built := filepath.Join(dir, "built")
	if err := os.WriteFile(built, content, 0o755); err != nil {
		t.Fatal(err)
	}
	keepBinary(cfg, Binary{Variant: graal, Path: built, Meta: BuildMeta{
		Key: "k1", BinaryBytes: int64(len(content)), BuildSeconds: 9}})

	back := filepath.Join(dir, "back")
	if _, ok := keptBinary(cfg, graal, "k2", back); ok {
		t.Error("a binary of another key should not be used")
	}
	meta, ok := keptBinary(cfg, graal, "k1", back)
	if !ok || meta.BuildSeconds != 9 {
		t.Fatalf("keptBinary = %+v, %v", meta, ok)
	}
	got, _ := os.ReadFile(back)
	info, _ := os.Stat(back)
	if !bytes.Equal(got, content) || info.Mode()&0o100 == 0 {
		t.Error("the binary did not come back whole and executable")
	}
	if _, ok := loadBuildMeta(back + ".yaml"); !ok {
		t.Error("the cache lacks the build metadata")
	}
}

func TestResolveNoGit(t *testing.T) {
	// The temporary directory can be inside a checkout (make shell puts
	// it below .cache), and git would then measure that checkout.
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	if _, err := resolve(&Config{Glojure: dir}, "HEAD"); err == nil {
		t.Error("a directory without git should be rejected")
	}
}

func TestMainSource(t *testing.T) {
	got := mainSource([]Workload{{Name: "fib"}, {Name: "map-ops"}})
	for _, want := range []string{
		"(ns bench.suite\n  (:require\n   [bench.fib]\n   [bench.map-ops]))",
		`{"fib" bench.fib/-main` + "\n   " + `"map-ops" bench.map-ops/-main}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("main source lacks %q:\n%s", want, got)
		}
	}
}

func TestCPUList(t *testing.T) {
	for list, want := range map[string]string{
		"0-3":       "0-3",
		"3,0,1,2":   "0-3",
		"0-3,8":     "0-3,8",
		" 4 , 6-7 ": "4,6-7",
		"5":         "5",
		"1,1,2":     "1-2",
	} {
		cpus, err := parseCPUs(list)
		if got := formatCPUs(cpus); err != nil || got != want {
			t.Errorf("parseCPUs(%q) = %q, %v, want %q", list, got, err, want)
		}
	}
	for _, list := range []string{"", "a", "3-1", "-1", "0-", "0,,1", "4096"} {
		if cpus, err := parseCPUs(list); err == nil {
			t.Errorf("parseCPUs(%q) = %v, want an error", list, cpus)
		}
	}
	for _, setting := range []string{"", "all"} {
		if cpus, err := pinnedCPUs(setting); err != nil || cpus != nil {
			t.Errorf("pinnedCPUs(%q) = %v, %v, want no pinning", setting,
				cpus, err)
		}
	}
}

func TestMachineConfig(t *testing.T) {
	mc, err := parseMachine("config.yaml", nil)
	if err != nil || mc.CPUs != "auto" || mc.Runs != 10 || mc.Wait != 300 ||
		!mc.Require.empty() {
		t.Errorf("empty config = %+v, %v, want the defaults", mc, err)
	}
	if _, err := parseMachine("config.yaml", []byte("# none\n")); err != nil {
		t.Errorf("a config of comments = %v", err)
	}
	mc, err = parseMachine("config.yaml", []byte(
		"cpus: 0-3\nruns: 5\nrequire:\n  power: ac\n  max_load: 1.5\n"))
	if err != nil || mc.CPUs != "0-3" || mc.Runs != 5 ||
		mc.Require.Power != "ac" || mc.Require.MaxLoad != 1.5 ||
		mc.Require.Governor != "" {
		t.Errorf("config = %+v, %v", mc, err)
	}
	for _, bad := range []string{
		"require:\n  max_laod: 1\n",
		"require:\n  power: solar\n",
		"runs: -1\n",
	} {
		if mc, err := parseMachine("config.yaml", []byte(bad)); err == nil {
			t.Errorf("config %q = %+v, want an error", bad, mc)
		}
	}
	// The default that a new store gets must be valid.
	data, err := os.ReadFile(filepath.Join("store", machineConfig))
	if err != nil {
		t.Fatal(err)
	}
	if mc, err = parseMachine(machineConfig, data); err != nil ||
		mc.Require.MaxLoad != 1 ||
		mc.Require.EnergyPreference != "performance" {
		t.Errorf("default config = %+v, %v", mc, err)
	}
}

func TestLoadMachine(t *testing.T) {
	store := t.TempDir()
	cfg := &Config{Dir: ".", Store: store}
	if _, err := loadMachine(cfg); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store, machineConfig)
	if !isFile(path) {
		t.Fatal("a store without a config should get the default")
	}
	if err := os.WriteFile(path, []byte("runs: 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if mc, err := loadMachine(cfg); err != nil || mc.Runs != 3 ||
		!mc.Require.empty() {
		t.Errorf("the config of the store = %+v, %v", mc, err)
	}
	// The config is not a data set.
	if sets := dataSets(cfg); len(sets) != 0 {
		t.Errorf("dataSets = %v, want none", sets)
	}
}

func TestParseTicks(t *testing.T) {
	busy, total, ok := parseTicks(
		"cpu  100 10 50 800 40 5 5 0 30 0\ncpu0 1 2 3 4 5 6 7 8 9 10\n")
	if !ok || busy != 170 || total != 1010 {
		t.Errorf("parseTicks = %v, %v, %v, want 170, 1010", busy, total, ok)
	}
	for _, bad := range []string{"", "cpu0 1 2 3 4 5", "cpu 1 2 x 4 5"} {
		if _, _, ok := parseTicks(bad); ok {
			t.Errorf("parseTicks(%q) should fail", bad)
		}
	}
}

func TestGate(t *testing.T) {
	mc := &Machine{Require: Rules{MaxLoad: 1}}
	reading := 3.0
	read := func() (float64, bool) { return reading, true }

	strict := newGate(&Config{}, mc, nil)
	strict.wait = 0
	if _, err := strict.hold("max_load", "the load", 1, read); err == nil ||
		!strings.Contains(err.Error(), "BENCH-NOISY=1") {
		t.Errorf("a broken rule = %v, want a refusal", err)
	}
	if x, err := strict.hold("max_load", "the load", 5, read); err != nil ||
		x != 3 {
		t.Errorf("a met rule = %v, %v", x, err)
	}
	if _, err := strict.hold("max_load", "the load", 0, read); err != nil {
		t.Errorf("a rule that is not set = %v", err)
	}

	noisy := newGate(&Config{Noisy: true}, mc, nil)
	for i := 0; i < 2; i++ {
		if _, err := noisy.hold("max_load", "the load", 1, read); err != nil {
			t.Fatal(err)
		}
	}
	if !noisy.noisy || len(noisy.cond.Broken) != 1 ||
		noisy.cond.Broken[0] != "max_load" {
		t.Errorf("noisy gate = %v, %v", noisy.noisy, noisy.cond.Broken)
	}
	if noisy.cond.Require == nil || noisy.cond.Require.MaxLoad != 1 {
		t.Errorf("the rules are not recorded: %+v", noisy.cond.Require)
	}

	s := &suite{gate: noisy}
	res := &Results{}
	s.stamp(res)
	if !res.Meta.Noisy || res.Meta.Conditions == nil ||
		len(res.Meta.Conditions.Broken) != 1 {
		t.Errorf("stamp = %+v", res.Meta)
	}
}

func TestSpread(t *testing.T) {
	w := result("fib", map[string]float64{"glj": 200, "graal-O3": 20})
	w.Variants["glj"].Wall.Stddev = 30
	// A run below the floor is not judged.
	w.Variants["graal-O3"].Wall.Stddev = 15
	if got := spread(&w); !near(got, 15) {
		t.Errorf("spread = %v, want 15", got)
	}
	if got := measured(&w); got != 2 {
		t.Errorf("measured = %v, want 2", got)
	}
}

func TestSplit(t *testing.T) {
	both := []WorkloadResult{result("fib", map[string]float64{
		oldKey: 300, "glj": 200, "graal-O3": 100})}
	old, cur := split(both)
	for _, c := range []struct {
		side []WorkloadResult
		glj  float64
	}{{old, 300}, {cur, 200}} {
		w := c.side[0]
		glj, ok := w.wallMedian("glj")
		o3, ok3 := w.wallMedian("graal-O3")
		if !ok || !ok3 || glj != c.glj || o3 != 100 || len(w.Variants) != 2 {
			t.Errorf("split = %v and %v in %d variants, want %v and 100",
				glj, o3, len(w.Variants), c.glj)
		}
	}
	var out bytes.Buffer
	writeChanges(&out, &Results{Workloads: old}, &Results{Workloads: cur})
	if !strings.Contains(out.String(), "-33.3%") {
		t.Errorf("changes lack -33.3%%:\n%s", out.String())
	}
}

func TestStale(t *testing.T) {
	cfg := &Config{Dir: "."}
	m, err := loadManifest("manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	res := &Results{}
	for _, w := range m.Workloads {
		res.Workloads = append(res.Workloads,
			result(w.Name, map[string]float64{"glj": 100}))
	}
	path := filepath.Join(t.TempDir(), "set.yaml")
	if err := writeResults(path, res); err != nil {
		t.Fatal(err)
	}
	if stale(cfg, path) {
		t.Error("a set with every workload of the manifest is not stale")
	}
	res.Workloads = res.Workloads[1:]
	if err := writeResults(path, res); err != nil {
		t.Fatal(err)
	}
	if !stale(cfg, path) {
		t.Error("a set that lacks a workload is stale")
	}
	if stale(&Config{Dir: t.TempDir()}, path) {
		t.Error("without a manifest nothing is stale")
	}
}

func TestLogName(t *testing.T) {
	for tag, want := range map[string]string{
		"":                "",
		"v0.7.21":         "-v0.7.21",
		"8b43658-dirty":   "-8b43658-dirty",
		"v0.7.25-current": "-v0.7.25-current",
		"origin/main":     "-origin-main",
	} {
		if got := logName(tag); got != session+want+".log" {
			t.Errorf("logName(%q) = %q, want %s%s.log", tag, got, session,
				want)
		}
	}
}

func TestGateWaits(t *testing.T) {
	g := newGate(&Config{}, &Machine{Wait: 5, Require: Rules{MaxTemp: 80}},
		nil)
	g.poll = time.Millisecond
	g.next = "'fib'"
	readings := []float64{87, 84, 79}
	read := func() (float64, bool) {
		x := readings[0]
		if len(readings) > 1 {
			readings = readings[1:]
		}
		return x, true
	}
	// The first reading is what is recorded; the run goes on once the
	// value is back within the limit.
	if x, err := g.hold("max_temp", "the temperature", 80, read); err != nil ||
		x != 87 || len(readings) != 1 {
		t.Errorf("hold = %v, %v with %v left", x, err, readings)
	}
}

func TestGateFloor(t *testing.T) {
	g := newGate(&Config{}, &Machine{Wait: 5, Require: Rules{MinSpeed: 85}},
		nil)
	g.poll = time.Millisecond
	readings := []float64{57, 60, 99}
	read := func() (float64, bool) {
		x := readings[0]
		if len(readings) > 1 {
			readings = readings[1:]
		}
		return x, true
	}
	x, err := g.keep("min_speed", "the speed", 85, true, read)
	if err != nil || x != 57 || len(readings) != 1 {
		t.Errorf("keep = %v, %v with %v left", x, err, readings)
	}
	g.wait = 3 * time.Millisecond
	low := func() (float64, bool) { return 50, true }
	if _, err := g.keep("min_speed", "the speed", 85, true, low); err == nil ||
		!strings.Contains(err.Error(), "below the limit") {
		t.Errorf("keep below the floor = %v", err)
	}
	// Without a reference there is nothing to compare with.
	if err := g.recovered(); err != nil {
		t.Error(err)
	}
	if mhz, ok := loadedMHz([]int{0}); ok && mhz <= 0 {
		t.Errorf("loadedMHz = %v", mhz)
	}
}

// TestMacReaders checks the parsers of the macOS tools on their output.
func TestMacReaders(t *testing.T) {
	for text, want := range map[string]string{
		"Now drawing from 'AC Power'\n":                       "ac",
		"Now drawing from 'Battery Power'\n -InternalBattery": "battery",
		"": "",
	} {
		if got := macPower(text); got != want {
			t.Errorf("macPower(%q) = %q, want %q", text, got, want)
		}
	}
	if x, ok := macLoad("{ 2.21 1.80 1.07 }\n"); !ok || x != 2.21 {
		t.Errorf("macLoad = %v, %v, want 2.21", x, ok)
	}
	if _, ok := macLoad(""); ok {
		t.Error("macLoad of nothing should not be a reading")
	}
	top := "Processes: 300 total\n" +
		"CPU usage: 20.00% user, 30.00% sys, 50.00% idle \n" +
		"Processes: 300 total\n" +
		"CPU usage: 3.40% user, 5.10% sys, 91.50% idle \n"
	if x, ok := macBusy(top); !ok || x != 8.5 {
		t.Errorf("macBusy = %v, %v, want 8.5", x, ok)
	}
	// One sample is the average since boot, not a reading.
	if _, ok := macBusy("CPU usage: 3.4% user, 5.1% sys, 91.5% idle"); ok {
		t.Error("macBusy of one sample should not be a reading")
	}
}

// TestLevelTimes checks that the file of a kept GraalVM binary still
// reads as its build record once it holds times, and holds only the
// times of its own level.
func TestLevelTimes(t *testing.T) {
	res := &Results{Meta: Meta{Session: "s1"}, Workloads: []WorkloadResult{{
		Name: "fib", Variants: map[string]*VariantResult{
			"graal-O1": {Status: "ok", Wall: &Stats{Median: 3}},
			"graal-O3": {Status: "ok", Wall: &Stats{Median: 2}},
		}}}}
	build := BuildMeta{Key: "k", BinaryBytes: 7}
	data, err := yaml.Dump(levelTimes(res, build, "graal-O1"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "graal-O1.yaml")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := loadBuildMeta(path); !ok || !reflect.DeepEqual(got, build) {
		t.Errorf("build record = %+v, %v, want %+v", got, ok, build)
	}
	var lt LevelTimes
	if err := yaml.Load(data, &lt); err != nil {
		t.Fatal(err)
	}
	vs := lt.Workloads[0].Variants
	if len(vs) != 1 || vs["graal-O1"].Wall.Median != 3 ||
		lt.Meta.Session != "s1" {
		t.Errorf("times = %+v, meta %+v", vs, lt.Meta)
	}
}
