package main

import (
	"errors"
	"fmt"
	"os"

	"go.yaml.in/yaml/v4"
)

// LevelTimes is the file of a GraalVM binary kept on the data branch
// (graalvm/<variant>.yaml): how it was built and, after `graalvm`, its
// times. The GraalVM binaries do not depend on the Glojure commit, so
// the page compares any data set with a level it did not measure by
// these times, scaled by the -O3 times that every data set has.
type LevelTimes struct {
	BuildMeta `yaml:",inline"`
	// Meta describes the session that measured the times. The levels
	// are only comparable with each other within one session.
	Meta      *Meta            `yaml:"meta,omitempty"`
	Workloads []WorkloadResult `yaml:"workloads,omitempty"`
}

// graalVariants returns the GraalVM variants, lowest level first.
func graalVariants() []Variant {
	var vs []Variant
	for _, v := range allVariants {
		if v.Engine == "graalvm" {
			vs = append(vs, v)
		}
	}
	return vs
}

// levelTimes returns the part of the results that one variant measured.
func levelTimes(res *Results, build BuildMeta, name string) *LevelTimes {
	meta := res.Meta
	lt := &LevelTimes{BuildMeta: build, Meta: &meta}
	for _, w := range res.Workloads {
		one := w
		one.Variants = map[string]*VariantResult{}
		if r := w.Variants[name]; r != nil {
			one.Variants[name] = r
		}
		lt.Workloads = append(lt.Workloads, one)
	}
	return lt
}

// cmdGraalvm measures every GraalVM level in one session and stores the
// times of each with its binary.
func cmdGraalvm(cfg *Config) error {
	if cfg.Quick || cfg.Workloads != "" || cfg.Variants != "" {
		return errors.New("the GraalVM times cover every workload and " +
			"level: no -quick, -workload or -variant")
	}
	names := ""
	for i, v := range graalVariants() {
		if i > 0 {
			names += ","
		}
		names += v.Name
	}
	cfg.Variants = names
	cfg.logTag = "graalvm"
	res, failures, err := runSuite(cfg)
	if err != nil {
		return err
	}
	for name, b := range res.Binaries {
		if b.Status != "ok" {
			return fmt.Errorf("%s binary: %s", name, b.Status)
		}
	}
	// Nothing of Glojure was measured.
	res.Meta.Partial = false
	res.Meta.GlojureCommit, res.Meta.GlojureDirty = "", false
	res.Meta.CommitDate, res.Meta.Version = "", ""
	for _, v := range graalVariants() {
		path := keptPath(cfg, v) + ".yaml"
		build, ok := loadBuildMeta(path)
		if !ok {
			return fmt.Errorf("%s: the binary is not kept there", path)
		}
		data, err := yaml.Dump(levelTimes(res, build, v.Name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "wrote", path)
	}
	if failures > 0 {
		fmt.Fprintf(os.Stderr, "warning: %d variant(s) failed\n", failures)
	}
	writeLevels(res)
	return nil
}

// writeLevels prints how much slower the lower levels are than -O3, as
// a geometric mean over the workloads.
func writeLevels(res *Results) {
	for _, v := range graalVariants() {
		var ratios []float64
		for i := range res.Workloads {
			w := &res.Workloads[i]
			x, ok1 := w.wallMedian(v.Name)
			o3, ok2 := w.wallMedian("graal-O3")
			if ok1 && ok2 && o3 > 0 {
				ratios = append(ratios, x/o3)
			}
		}
		if len(ratios) > 0 {
			fmt.Printf("%-10s %.2fx the time of graal-O3 (%d workloads)\n",
				v.Name, geomean(ratios), len(ratios))
		}
	}
}
