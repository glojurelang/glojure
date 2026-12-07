package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// usageError is a message about a wrong call; main exits with status 2.
type usageError string

func (e usageError) Error() string { return string(e) }

const commitOptions = `make bench-data needs c=<what to measure>:

  c=current    the worktree, with its uncommitted changes
  c=HEAD       the current commit
  c=<tag>      a release, for example c=v0.7.21
  c=<commit>   any commit hash or branch
`

// commitDate returns the committer date of a commit, in the time zone of
// the committer.
func commitDate(dir, commit string) string {
	return output(dir, "git", "log", "-1", "--format=%cd",
		"--date=format:%Y-%m-%dT%H:%M:%S", commit)
}

// dataName is the file name of a data set without its extension: the
// date and time of the commit and its short hash or version, as in
// 20261204T2034-fc83f31 and 20261120T0800-v0.7.21.
func dataName(date, label string) string {
	if len(date) >= 16 {
		return strings.ReplaceAll(date[:10], "-", "") + "T" +
			date[11:13] + date[14:16] + "-" + label
	}
	return label
}

// storePath is where a data set is kept. The full run of a commit goes
// to the store, the worktree of the data branch: <store>/<name>.yaml.
// Everything else cannot be reproduced and stays in the cache.
func (c *Config) storePath(name string, dirty bool) string {
	if dirty {
		name += "-dirty"
	}
	dir := c.Store
	if dirty || c.Quick || c.partial() {
		// Uncommitted code and quick or filtered runs are for trying
		// things out; keep them away from the stored history.
		dir = filepath.Join(c.Cache, "compare")
	}
	return filepath.Join(dir, name+".yaml")
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// checkCommit reports whether spec names something to measure. It is
// also the check subcommand, which make runs before it builds anything.
func checkCommit(cfg *Config, spec string) error {
	if spec == "" {
		return usageError(commitOptions)
	}
	if output(cfg.Glojure, "git", "rev-parse", "--short", "HEAD") == "" {
		return fmt.Errorf("%s is not a git checkout", cfg.Glojure)
	}
	if spec != "current" && output(cfg.Glojure, "git", "rev-parse",
		"--verify", "--quiet", spec+"^{commit}") == "" {
		return usageError(fmt.Sprintf("unknown commit '%s'\n\n%s", spec,
			commitOptions))
	}
	return nil
}

// resolve returns the path of the data set that spec names: "current"
// target is what a commit spec names: the settings to measure it with,
// and where its data set goes.
type target struct {
	cfg    *Config
	path   string
	commit string
	// extract is set when the commit is not the one checked out, so its
	// source has to be unpacked before it can be built.
	extract bool
	// fresh is set for uncommitted code, which differs from one call to
	// the next and is always measured again.
	fresh bool
}

// locate works out what spec names: "current" for the worktree with its
// uncommitted changes, else a tag or anything git takes as a commit.
func locate(cfg *Config, spec string) (*target, error) {
	if err := checkCommit(cfg, spec); err != nil {
		return nil, err
	}
	head, dirty, _ := glojureState(cfg.Glojure)
	at := *cfg
	if spec == "current" {
		if dirty {
			at.commitDate = commitDate(cfg.Glojure, head)
			at.logTag = head + "-dirty"
			return &target{cfg: &at, commit: head + "-dirty", fresh: true,
				path: cfg.storePath(dataName(at.commitDate, head), true)}, nil
		}
		spec = head
	}
	commit := output(cfg.Glojure, "git", "rev-parse", "--short", "--verify",
		"--quiet", spec+"^{commit}")
	label := commit
	if output(cfg.Glojure, "git", "rev-parse", "--verify", "--quiet",
		"refs/tags/"+spec) != "" {
		// A release is named by its version.
		at.version, label = spec, spec
	}
	at.logTag = label
	at.commitDate = commitDate(cfg.Glojure, commit)
	return &target{cfg: &at, commit: commit,
		extract: commit != head || dirty,
		path:    cfg.storePath(dataName(at.commitDate, label), false)}, nil
}

// source makes the code of the target available to build.
func (t *target) source() error {
	if !t.extract {
		return nil
	}
	src, err := extractCommit(t.cfg, t.commit)
	if err != nil {
		return err
	}
	t.cfg.Glojure = src
	t.cfg.commit = t.commit
	return nil
}

// stale reports whether a stored data set was measured with another
// list of workloads than the manifest has now. Such a set would compare
// as full of gaps, so it is measured again.
func stale(cfg *Config, path string) bool {
	m, err := loadManifest(filepath.Join(cfg.Dir, "manifest.yaml"))
	if err != nil {
		return false
	}
	ws, _, err := cfg.selection(m)
	res, err2 := loadResults(path)
	if err != nil || err2 != nil || len(ws) != len(res.Workloads) {
		return err == nil && err2 == nil
	}
	for i, w := range ws {
		if res.Workloads[i].Name != w.Name {
			return true
		}
	}
	return false
}

// resolve returns the path of the data set that spec names. A data set
// that is not stored yet is measured first.
func resolve(cfg *Config, spec string) (string, error) {
	t, err := locate(cfg, spec)
	if err != nil {
		return "", err
	}
	if !t.fresh && !cfg.Force && isFile(t.path) {
		if !stale(cfg, t.path) {
			fmt.Fprintln(os.Stderr, "using", t.path,
				"(BENCH-FORCE=1 measures again)")
			return t.path, nil
		}
		fmt.Fprintln(os.Stderr, t.path,
			"has other workloads than the manifest, measuring again")
	}
	if err := t.source(); err != nil {
		return "", err
	}
	return measureInto(t.cfg, t.path)
}

// extractCommit unpacks the source of a commit below the cache directory
// and returns that directory. git archive is used instead of a git
// worktree so the repository's own metadata is left alone.
func extractCommit(cfg *Config, commit string) (string, error) {
	dir := filepath.Join(cfg.Cache, "src", commit)
	done := filepath.Join(dir, ".extracted")
	if isFile(done) {
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	archive := exec.Command("git", "archive", "--format=tar", commit)
	archive.Dir = cfg.Glojure
	archive.Stderr = os.Stderr
	untar := exec.Command("tar", "-x", "-C", dir)
	untar.Stderr = os.Stderr
	pipe, err := archive.StdoutPipe()
	if err != nil {
		return "", err
	}
	untar.Stdin = pipe
	if err := untar.Start(); err != nil {
		return "", err
	}
	if err := archive.Run(); err != nil {
		return "", fmt.Errorf("git archive %s: %w", commit, err)
	}
	if err := untar.Wait(); err != nil {
		return "", fmt.Errorf("unpacking %s: %w", commit, err)
	}
	return dir, os.WriteFile(done, nil, 0o644)
}

// measureInto runs the suite and stores the data set at path.
func measureInto(cfg *Config, path string) (string, error) {
	fmt.Fprintf(os.Stderr, "measuring Glojure in %s for %s\n", cfg.Glojure,
		path)
	res, failures, err := runSuite(cfg)
	if err != nil {
		return "", err
	}
	// A data set without one of the binaries would be reused for that
	// commit and would compare as nothing, so it is not stored.
	for _, v := range allVariants {
		if b := res.Binaries[v.Name]; b != nil && b.Status != "ok" {
			return "", fmt.Errorf("%s binary: %s", v.Name, b.Status)
		}
	}
	if err := writeResults(path, res); err != nil {
		return "", err
	}
	fmt.Fprintln(os.Stderr, "wrote", path)
	if failures > 0 {
		fmt.Fprintf(os.Stderr, "warning: %d variant(s) failed\n", failures)
	}
	return path, nil
}

// wallMedian returns the median wall time of a variant that ran.
func (w *WorkloadResult) wallMedian(variant string) (float64, bool) {
	r := w.Variants[variant]
	if r == nil || r.Status != "ok" || r.Wall == nil {
		return 0, false
	}
	return r.Wall.Median, true
}

// writeTable prints one line per workload: the Glojure and GraalVM -O3
// median wall times and their ratio, or how a variant failed. The page
// of bench-serve shows the rest.
func writeTable(out io.Writer, res *Results) {
	cell := func(x float64, ok bool, format string) string {
		if !ok {
			return "-"
		}
		return fmt.Sprintf(format, x)
	}
	// A variant that failed shows the kind of failure in place of a time.
	timed := func(w *WorkloadResult, variant string) (float64, bool,
		string) {
		x, ok := w.wallMedian(variant)
		if r := w.Variants[variant]; !ok && r != nil && r.Failure != "" {
			return x, ok, r.Failure + "!"
		}
		return x, ok, cell(x, ok, "%.1f")
	}
	fmt.Fprintf(out, "%-24s %10s %10s %8s\n", "workload", "glj ms",
		"O3 ms", "glj/O3")
	var ratios []float64
	for i := range res.Workloads {
		w := &res.Workloads[i]
		glj, ok1, gljCell := timed(w, "glj")
		o3, ok2, o3Cell := timed(w, "graal-O3")
		both := ok1 && ok2 && o3 > 0
		if both && w.Category != "startup" {
			ratios = append(ratios, glj/o3)
		}
		fmt.Fprintf(out, "%-24s %10s %10s %8s\n", w.Name,
			gljCell, o3Cell, cell(glj/o3, both, "%.2f"))
	}
	if len(ratios) > 0 {
		fmt.Fprintf(out, "%-24s %10s %10s %8.2f\n",
			"geomean (no startup)", "", "", geomean(ratios))
	}
}

// cmdData measures a commit or the worktree and stores its data set.
func cmdData(cfg *Config) error {
	path, err := resolve(cfg, cfg.Commit)
	if err != nil {
		return err
	}
	res, err := loadResults(path)
	if err != nil {
		return err
	}
	writeTable(os.Stdout, res)
	fmt.Println("\ndata set:", path)
	return writeIndex(cfg)
}
