// Command native builds and measures the native binary benchmark suite.
//
// All workloads in manifest.yaml are compiled together into one binary
// per variant (Glojure and GraalVM native-image at -O3, and on request
// at -O1 and -O2), all through Gloat. A binary is run as a separate
// process per workload and measured from the outside, so every engine is
// treated the same way.
//
// See README.md in this directory.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Variant is one way of building the suite.
type Variant struct {
	Name   string
	Engine string // Gloat engine name
	Level  string // native-image -O level, empty for Glojure
}

var allVariants = []Variant{
	{Name: "glj", Engine: "glj"},
	{Name: "graal-O1", Engine: "graalvm", Level: "1"},
	{Name: "graal-O2", Engine: "graalvm", Level: "2"},
	{Name: "graal-O3", Engine: "graalvm", Level: "3"},
}

// defaultVariants are measured unless -variant names others. GraalVM -O3
// is the reference for the speed of the machine; -O1 and -O2 move with
// it and only say how the levels of GraalVM compare.
var defaultVariants = []Variant{allVariants[0], allVariants[3]}

// Workload is one manifest entry.
type Workload struct {
	Name          string `yaml:"name"`
	Category      string `yaml:"category"`
	About         string `yaml:"about,omitempty"`
	Arg           string `yaml:"arg,omitempty"`
	Expected      string `yaml:"expected,omitempty"`
	QuickArg      string `yaml:"quick_arg,omitempty"`
	QuickExpected string `yaml:"quick_expected,omitempty"`
}

// Manifest is the content of manifest.yaml.
type Manifest struct {
	Workloads []Workload `yaml:"workloads"`
}

func loadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := yaml.Load(data, &m, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	for _, w := range m.Workloads {
		switch {
		case w.Name == "":
			return nil, fmt.Errorf("%s: workload without a name", path)
		case seen[w.Name]:
			return nil, fmt.Errorf("%s: duplicate workload %s", path, w.Name)
		case w.Category == "":
			return nil, fmt.Errorf("%s: %s has no category", path, w.Name)
		case w.Arg == "" || w.Expected == "" || w.QuickArg == "" ||
			w.QuickExpected == "":
			return nil, fmt.Errorf(
				"%s: %s needs arg, expected, quick_arg and quick_expected",
				path, w.Name)
		}
		seen[w.Name] = true
	}
	return &m, nil
}

// Config holds the command line settings shared by the subcommands.
type Config struct {
	Dir        string // benchmark/native
	Cache      string // build products
	Store      string // data sets: worktree of the data branch
	Gloat      string // gloat command
	Glojure    string // Glojure checkout to benchmark
	Workloads  string // regexp
	Variants   string // comma separated list
	Runs       int    // 0: from the config of the machine
	CPUs       string // CPUs to pin to; empty: from the config
	Noisy      bool   // measure even when a rule is broken
	Old        string // compare: the commit to compare with
	New        string // compare: the commit to compare
	Quick      bool
	Jobs       int
	Timeout    int // seconds per run
	Machine    string
	Commit     string // data: commit to measure, empty for the worktree
	Force      bool   // data: measure even when the data set is stored
	Port       int    // serve: port to listen on
	Out        string // site: directory to write the page to
	SiteRepo   string // site: GitHub repository of the data branch
	SiteBranch string // site: data branch the page reads

	// binTag is added to the name of the cached binaries, to keep those
	// of two commits apart.
	binTag string
	// logTag names what is measured, as part of the name of the log.
	logTag string
	// commit names the Glojure commit when Glojure is an extracted tree
	// without git metadata.
	commit string
	// commitDate is the committer date of the measured commit, and
	// version its tag when the commit was named by one.
	commitDate string
	version    string
}

func (c *Config) flags(fs *flag.FlagSet) {
	fs.StringVar(&c.Dir, "dir", "benchmark/native", "suite directory")
	fs.StringVar(&c.Cache, "cache", ".cache/bench-native",
		"directory for binaries and unstored data sets")
	fs.StringVar(&c.Store, "store", "benchmarks",
		"directory of the stored data sets (worktree of the data branch)")
	fs.StringVar(&c.Gloat, "gloat", "gloat", "gloat command")
	fs.StringVar(&c.Glojure, "glojure", ".", "Glojure checkout to benchmark")
	fs.StringVar(&c.Workloads, "workload", "",
		"regexp selecting workloads to measure (default: all)")
	fs.StringVar(&c.Variants, "variant", "",
		"comma separated variants (default: glj,graal-O3)")
	fs.IntVar(&c.Runs, "runs", 0,
		"timed runs per workload and binary (default: config.yaml)")
	fs.StringVar(&c.CPUs, "cpus", "",
		"CPUs to pin timed runs to: auto, all or a list like 0-3 "+
			"(default: config.yaml)")
	fs.BoolVar(&c.Noisy, "noisy", false,
		"measure even when the machine breaks a rule of config.yaml")
	fs.StringVar(&c.Old, "old", "", "compare: the commit to compare with")
	fs.StringVar(&c.New, "new", "", "compare: the commit to compare")
	fs.BoolVar(&c.Quick, "quick", false,
		"use the small quick_arg inputs (smoke test, not for results)")
	fs.IntVar(&c.Jobs, "jobs", 1,
		"parallel builds (more than 1 inflates recorded build times)")
	fs.IntVar(&c.Timeout, "timeout", 300, "seconds allowed per run")
	fs.StringVar(&c.Machine, "machine", "",
		"machine name for the data sets (default: derived from CPU)")
	fs.StringVar(&c.Commit, "commit", "",
		"data: what to measure: current, HEAD, a tag or a commit")
	fs.BoolVar(&c.Force, "force", false,
		"data: measure a commit even when its data set is stored")
	fs.IntVar(&c.Port, "port", 8642, "serve: port to listen on")
	fs.StringVar(&c.Out, "out", "", "site: directory to write the page to")
	fs.StringVar(&c.SiteRepo, "site-repo", "",
		"site: GitHub repository (owner/name) holding the data branch")
	fs.StringVar(&c.SiteBranch, "site-branch", "",
		"site: data branch the published page reads")
}

func (c *Config) machine() string {
	if c.Machine != "" {
		return c.Machine
	}
	return machineSlug()
}

// selection returns the workloads and variants picked by the filters.
func (c *Config) selection(m *Manifest) ([]Workload, []Variant, error) {
	var re *regexp.Regexp
	if c.Workloads != "" {
		var err error
		re, err = regexp.Compile("^(?:" + c.Workloads + ")$")
		if err != nil {
			return nil, nil, err
		}
	}
	var ws []Workload
	for _, w := range m.Workloads {
		if re == nil || re.MatchString(w.Name) {
			ws = append(ws, w)
		}
	}
	if len(ws) == 0 {
		return nil, nil, fmt.Errorf("no workload matches %q", c.Workloads)
	}
	vs := defaultVariants
	if c.Variants != "" {
		vs = nil
		for _, name := range strings.Split(c.Variants, ",") {
			v, ok := findVariant(strings.TrimSpace(name))
			if !ok {
				return nil, nil, fmt.Errorf("unknown variant %q", name)
			}
			vs = append(vs, v)
		}
	}
	return ws, vs, nil
}

// partial reports whether the filters leave out part of the suite: a
// workload, or one of the default variants.
func (c *Config) partial() bool {
	if c.Workloads != "" {
		return true
	}
	if c.Variants == "" {
		return false
	}
	chosen := map[string]bool{}
	for _, name := range strings.Split(c.Variants, ",") {
		chosen[strings.TrimSpace(name)] = true
	}
	for _, v := range defaultVariants {
		if !chosen[v.Name] {
			return true
		}
	}
	return false
}

func findVariant(name string) (Variant, bool) {
	for _, v := range allVariants {
		if v.Name == name {
			return v, true
		}
	}
	return Variant{}, false
}

const usage = `usage: go run ./benchmark/native <command> [flags]

commands:
  build    build missing or stale binaries
  data     measure a commit or the worktree (-commit) and store its data set
  compare  measure two commits (-old, -new) together, round by round
  graalvm  measure every GraalVM level, for data sets without -O1 and -O2
  check    check that -commit names something to measure
  serve    serve the page that compares stored data sets
  index    write the list of data sets that the published page reads
  site     write the page as static files (-out)
  machine  print the machine name used for the data branch

Run a command with -h to see its flags.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd := os.Args[1]
	cfg := &Config{}
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	cfg.flags(fs)
	_ = fs.Parse(os.Args[2:])

	var err error
	switch cmd {
	case "build":
		err = cmdBuild(cfg)
	case "data":
		err = cmdData(cfg)
	case "compare":
		err = cmdCompare(cfg)
	case "graalvm":
		err = cmdGraalvm(cfg)
	case "check":
		err = checkCommit(cfg, cfg.Commit)
	case "serve":
		err = cmdServe(cfg)
	case "index":
		err = cmdIndex(cfg)
	case "site":
		err = cmdSite(cfg)
	case "machine":
		fmt.Println(cfg.machine())
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var bad usageError
	if errors.As(err, &bad) {
		fmt.Fprint(os.Stderr, string(bad))
		os.Exit(2)
	}
	if err != nil {
		logbook.add("error", "exit=1 %s %q", logbook.state(), err.Error())
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	logbook.add("end", "exit=0 %s", logbook.state())
}
