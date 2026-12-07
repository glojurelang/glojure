package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// DataSet is one entry of /data/index.json.
type DataSet struct {
	ID        string   `json:"id"`
	Group     string   `json:"group"`
	User      string   `json:"user"`
	Own       bool     `json:"own"`
	Commit    string   `json:"commit"`
	Version   string   `json:"version"`
	Dirty     bool     `json:"dirty"`
	Subject   string   `json:"subject"`
	Committed string   `json:"committed"` // date of the commit
	Date      string   `json:"date"`      // date of the measurement
	Machine   string   `json:"machine"`
	CPU       string   `json:"cpu"`
	Cores     int      `json:"cores"`
	Runs      int      `json:"runs"`
	Quick     bool     `json:"quick"`
	Partial   bool     `json:"partial"`
	Levels    []string `json:"levels"` // GraalVM variants measured
	Workloads int      `json:"workloads"`
	URL       string   `json:"url,omitempty"`
	File      string   `json:"file,omitempty"`

	data []byte
}

// localGroup names the data sets that are not on a data branch.
const localGroup = "Local, not stored"

// A data branch is benchmarks/<user>/<machine>, here or on a remote.
var dataBranch = regexp.MustCompile(
	`^(?:refs/(?:heads|remotes/[^/]+)/)?benchmarks/([^/]+)/([^/]+)$`)

// yamlFiles returns the content of the YAML files in a directory.
func yamlFiles(dir string) map[string][]byte {
	files := map[string][]byte{}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	for _, path := range paths {
		if data, err := os.ReadFile(path); err == nil {
			files[filepath.Base(path)] = data
		}
	}
	return files
}

// branchFiles returns the content of the YAML files at the top of a
// branch, without checking it out.
func branchFiles(repo, ref string) map[string][]byte {
	files := map[string][]byte{}
	names := output(repo, "git", "ls-tree", "--name-only", ref)
	for _, name := range strings.Fields(names) {
		if !strings.HasSuffix(name, ".yaml") {
			continue
		}
		cmd := exec.Command("git", "show", ref+":"+name)
		cmd.Dir = repo
		if data, err := cmd.Output(); err == nil {
			files[name] = data
		}
	}
	return files
}

// branchURL returns the web address of a data branch on the remote that
// holds it, or nothing when it was not pushed to a GitHub remote.
func branchURL(cfg *Config, user, machine string) string {
	branch := "benchmarks/" + user + "/" + machine
	refs := output(cfg.Glojure, "git", "for-each-ref", "--format=%(refname)",
		"refs/remotes/*/"+branch)
	for _, ref := range strings.Fields(refs) {
		remote := strings.Split(strings.TrimPrefix(ref, "refs/remotes/"), "/")[0]
		if m := githubRepo.FindStringSubmatch(output(cfg.Glojure, "git",
			"remote", "get-url", remote)); m != nil {
			return "https://github.com/" + m[1] + "/tree/" + branch
		}
	}
	return ""
}

// githubRepo picks owner/name out of a GitHub remote address.
var githubRepo = regexp.MustCompile(
	`github\.com[:/]([^/]+/[^/]+?)(?:\.git)?\s*$`)

// dataSets finds every data set of this machine. They are ordered by the
// date of their commit, newest first, then by when they were measured.
// There are three places to look:
//   - the store, which is the worktree of the data branch of this user and
//     machine, including files that are not committed yet
//   - the data branches of other users for this machine, local or fetched
//     from a remote
//   - the cache, for uncommitted code and quick or filtered runs
func dataSets(cfg *Config) []DataSet {
	var sets []DataSet
	add := func(user, machine string, own bool, files map[string][]byte) {
		id, group := "local", localGroup
		url := ""
		if user != "" {
			// A ref name cannot hold a tilde, so the id is unambiguous.
			id, group = user+"~"+machine, user
			url = branchURL(cfg, user, machine)
		}
		for name, data := range files {
			res, err := parseResults(name, data)
			if err != nil || res.Binaries == nil {
				// Not a data set, or one from before the combined
				// binaries.
				continue
			}
			m := res.Meta
			committed := m.CommitDate
			if committed == "" {
				committed = m.Date
			}
			sets = append(sets, DataSet{
				ID:      id + "~" + strings.TrimSuffix(name, ".yaml"),
				Group:   group,
				User:    user,
				Own:     own,
				Commit:  m.GlojureCommit,
				Version: m.Version,
				Dirty:   m.GlojureDirty,
				Subject: output(cfg.Glojure, "git", "log", "-1",
					"--format=%s", m.GlojureCommit),
				Committed: committed,
				Date:      m.Date,
				Machine:   m.Machine,
				CPU:       m.CPU,
				Cores:     m.Cores,
				Runs:      m.Runs,
				Quick:     m.Quick,
				Partial:   m.Partial,
				Levels:    graalLevels(res),
				Workloads: len(res.Workloads),
				URL:       url,
				data:      data,
			})
		}
	}

	seen := map[string]bool{}
	this := cfg.machine()
	if _, err := os.Stat(cfg.Store); err == nil {
		user, machine := "unknown", this
		branch := output(cfg.Store, "git", "branch", "--show-current")
		if m := dataBranch.FindStringSubmatch(branch); m != nil {
			user, machine = m[1], m[2]
		}
		this = machine
		seen[user+"/"+machine] = true
		add(user, machine, true, yamlFiles(cfg.Store))
	}
	// Local branches sort before the remote ones, so a branch that exists
	// in both places is read from the local one.
	refs := output(cfg.Glojure, "git", "for-each-ref", "--format=%(refname)",
		"refs/heads/benchmarks", "refs/remotes")
	for _, ref := range strings.Fields(refs) {
		m := dataBranch.FindStringSubmatch(ref)
		// Timings of another machine cannot be compared with these.
		if m == nil || m[2] != this || seen[m[1]+"/"+m[2]] {
			continue
		}
		seen[m[1]+"/"+m[2]] = true
		add(m[1], m[2], false, branchFiles(cfg.Glojure, ref))
	}
	add("", "", true, yamlFiles(filepath.Join(cfg.Cache, "compare")))

	sort.SliceStable(sets, func(i, j int) bool {
		if sets[i].Committed != sets[j].Committed {
			return sets[i].Committed > sets[j].Committed
		}
		if sets[i].Date != sets[j].Date {
			return sets[i].Date > sets[j].Date
		}
		return sets[i].ID < sets[j].ID
	})
	return sets
}

// graalLevels names the GraalVM variants that a data set has a binary
// of, which are the baselines it can be compared with.
func graalLevels(res *Results) []string {
	levels := []string{}
	for _, v := range allVariants {
		if v.Engine == "graalvm" && res.Binaries[v.Name] != nil {
			levels = append(levels, v.Name)
		}
	}
	return levels
}

// newer reports whether file a was modified after file b, or b is missing.
func newer(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	return err != nil || ia.ModTime().After(ib.ModTime())
}

// buildPage compiles web/compare.ys to WebAssembly when it changed, and
// copies the loader that belongs to the Go that Gloat compiled it with.
// It returns the directory holding both.
func buildPage(cfg *Config) (string, error) {
	dir, err := filepath.Abs(filepath.Join(cfg.Cache, "web"))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	src := filepath.Join(cfg.Dir, "web", "compare.ys")
	wasm := filepath.Join(dir, "compare.wasm")
	loader := filepath.Join(dir, "wasm_exec.js")
	if !newer(src, wasm) && isFile(loader) {
		return dir, nil
	}
	fmt.Fprintln(os.Stderr, "compiling", src, "to WebAssembly")
	// The component is built with the Glojure that Gloat pins, so
	// GLOJURE_DIR must not point it at the checkout being measured.
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GLOJURE_DIR=") {
			env = append(env, kv)
		}
	}
	tmp := wasm + ".tmp"
	cmd := exec.Command(cfg.Gloat, "-q", "-f", "-t", "js", "-o", tmp, src)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("gloat %s: %w\n%s", src, err,
			lastLines(string(out), 30))
	}
	which := exec.Command(cfg.Gloat, "--which=go")
	which.Env = env
	out, err := which.Output()
	if err != nil {
		return "", fmt.Errorf("gloat --which=go: %w", err)
	}
	goBin := strings.TrimSpace(string(out))
	js, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(goBin)),
		"lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(loader, js, 0o644); err != nil {
		return "", err
	}
	return dir, os.Rename(tmp, wasm)
}

// handler serves the page, the data sets and the workload sources.
func handler(cfg *Config, built string) http.Handler {
	web := filepath.Join(cfg.Dir, "web")
	mux := http.NewServeMux()
	file := func(route, path string) {
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter,
			r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, path)
		})
	}
	file("/{$}", filepath.Join(web, "index.html"))
	file("/app.css", filepath.Join(web, "app.css"))
	file("/app.js", filepath.Join(web, "app.js"))
	file("/compare.wasm", filepath.Join(built, "compare.wasm"))
	file("/wasm_exec.js", filepath.Join(built, "wasm_exec.js"))
	file("/manifest.yaml", filepath.Join(cfg.Dir, "manifest.yaml"))
	mux.HandleFunc("GET /site.json", func(w http.ResponseWriter,
		r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}\n"))
	})

	// The times of the GraalVM levels, kept with their binaries.
	for _, v := range graalVariants() {
		name := filepath.Join("graalvm", v.Name+".yaml")
		file("/data/"+filepath.ToSlash(name), filepath.Join(cfg.Store, name))
	}
	mux.HandleFunc("GET /data/index.json", func(w http.ResponseWriter,
		r *http.Request) {
		sets := dataSets(cfg)
		if sets == nil {
			sets = []DataSet{}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		_ = json.NewEncoder(w).Encode(sets)
	})
	// Only data sets that the index lists are served, so the id in the
	// URL never becomes a path or a git revision.
	mux.HandleFunc("GET /data/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		id := strings.TrimSuffix(r.PathValue("id"), ".yaml")
		for _, s := range dataSets(cfg) {
			if s.ID == id {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
				_, _ = w.Write(s.data)
				return
			}
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("GET /src/{name}", func(w http.ResponseWriter,
		r *http.Request) {
		name := strings.TrimSuffix(r.PathValue("name"), ".clj")
		m, err := loadManifest(filepath.Join(cfg.Dir, "manifest.yaml"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for _, wl := range m.Workloads {
			if wl.Name == name {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				http.ServeFile(w, r, sourcePath(cfg, wl))
				return
			}
		}
		http.NotFound(w, r)
	})
	return mux
}

// cmdServe serves the page that compares data sets, on this machine only.
func cmdServe(cfg *Config) error {
	built, err := buildPage(cfg)
	if err != nil {
		return err
	}
	addr := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	fmt.Printf("%d data set(s); compare them at http://%s/ "+
		"(Ctrl-C stops)\n", len(dataSets(cfg)), addr)
	return http.Serve(ln, handler(cfg, built))
}
