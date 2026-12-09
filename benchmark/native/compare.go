package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

const compareOptions = `make bench-compare needs old=<commit> new=<commit>:

  make bench-compare old=v0.7.25 new=current

Each of them is current (the worktree, with its uncommitted changes),
HEAD, a tag or a commit.
`

// split turns the results of a comparison into those of its two
// commits. Both get the same GraalVM measurements, which do not depend
// on the Glojure commit.
func split(both []WorkloadResult) (old, cur []WorkloadResult) {
	for _, w := range both {
		o, n := w, w
		o.Variants = map[string]*VariantResult{}
		n.Variants = map[string]*VariantResult{}
		for key, r := range w.Variants {
			switch key {
			case oldKey:
				o.Variants["glj"] = r
			case "glj":
				n.Variants["glj"] = r
			default:
				o.Variants[key], n.Variants[key] = r, r
			}
		}
		old, cur = append(old, o), append(cur, n)
	}
	return old, cur
}

// writeChanges prints one line per workload: the median wall times of
// the two Glojure binaries and how much the new one differs.
func writeChanges(out io.Writer, old, cur *Results) {
	fmt.Fprintf(out, "%-24s %10s %10s %8s\n", "workload", "old ms",
		"new ms", "change")
	var ratios []float64
	for i := range cur.Workloads {
		w := &cur.Workloads[i]
		a, ok1 := old.Workloads[i].wallMedian("glj")
		b, ok2 := w.wallMedian("glj")
		cell := func(x float64, ok bool) string {
			if !ok {
				return "-"
			}
			return fmt.Sprintf("%.1f", x)
		}
		change := "-"
		if ok1 && ok2 && a > 0 {
			change = fmt.Sprintf("%+.1f%%", 100*(b/a-1))
			if w.Category != "startup" {
				ratios = append(ratios, b/a)
			}
		}
		fmt.Fprintf(out, "%-24s %10s %10s %8s\n", w.Name, cell(a, ok1),
			cell(b, ok2), change)
	}
	if len(ratios) > 0 {
		fmt.Fprintf(out, "%-24s %10s %10s %+7.1f%%\n",
			"geomean (no startup)", "", "", 100*(geomean(ratios)-1))
	}
}

// cmdCompare measures two commits in one session. Every round runs both
// Glojure binaries and the GraalVM ones, so whatever the machine does
// meanwhile happens to both commits alike.
func cmdCompare(cfg *Config) error {
	if cfg.Old == "" || cfg.New == "" {
		return usageError(compareOptions)
	}
	cfg.logTag = cfg.Old + "-" + cfg.New
	s, err := openSuite(cfg)
	if err != nil {
		return err
	}
	if !hasVariant(s.vs, "glj") {
		return errors.New("a comparison needs the glj variant")
	}
	old, err := locate(cfg, cfg.Old)
	if err != nil {
		return err
	}
	cur, err := locate(cfg, cfg.New)
	if err != nil {
		return err
	}
	if old.commit == cur.commit {
		return fmt.Errorf("-old and -new are both %s", old.commit)
	}
	if err := errors.Join(old.source(), cur.source()); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "comparing Glojure %s with %s\n", old.commit,
		cur.commit)
	bins, tc, err := buildAll(cur.cfg, s.m, s.vs)
	if err != nil {
		return err
	}
	// The old commit needs only its own Glojure binary.
	glj, _ := findVariant("glj")
	old.cfg.binTag = "-old"
	oldBins, oldTC, err := buildAll(old.cfg, s.m, []Variant{glj})
	if err != nil {
		return err
	}
	old1 := map[string]Binary{"old glj": oldBins["glj"]}
	if err := failedBuilds(old1); err != nil {
		return err
	}
	if err := failedBuilds(bins); err != nil {
		return err
	}

	rs := []runner{{oldKey, oldBins["glj"]}}
	rs = append(rs, runners(s.vs, bins)...)
	both, failures, err := s.time(cfg, rs)
	if err != nil {
		return err
	}

	// The old data set describes the GraalVM binaries it was timed
	// against, and its own Glojure binary.
	oldAll := map[string]Binary{}
	for name, b := range bins {
		oldAll[name] = b
	}
	oldAll["glj"] = oldBins["glj"]
	oldTC.GraalVM = tc.GraalVM
	oldRes := s.newResults(old.cfg, oldTC, oldAll)
	curRes := s.newResults(cur.cfg, tc, bins)
	oldRes.Workloads, curRes.Workloads = split(both)
	for _, x := range []struct {
		t   *target
		res *Results
	}{{old, oldRes}, {cur, curRes}} {
		s.stamp(x.res)
		if err := writeResults(x.t.path, x.res); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "wrote", x.t.path)
	}
	if failures > 0 {
		fmt.Fprintf(os.Stderr, "warning: %d measurement(s) failed\n",
			failures)
	}
	writeChanges(os.Stdout, oldRes, curRes)
	fmt.Printf("\ndata sets:\n  %s\n  %s\n", old.path, cur.path)
	return writeIndex(cfg)
}

func hasVariant(vs []Variant, name string) bool {
	for _, v := range vs {
		if v.Name == name {
			return true
		}
	}
	return false
}
