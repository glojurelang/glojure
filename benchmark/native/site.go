package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// indexName is the list of data sets kept next to them on a data branch.
// The published page reads it, since a static site cannot list a branch.
const indexName = "index.json"

// Site tells the page where the data sets are. The local server leaves
// both fields empty and serves the data itself.
type Site struct {
	Data string `json:"data,omitempty"` // address of the data directory
	URL  string `json:"url,omitempty"`  // page of the data branch
}

// storeSets returns the data sets of the store, each with its file name.
func storeSets(cfg *Config) []DataSet {
	sets := []DataSet{}
	for _, s := range dataSets(cfg) {
		if !s.Own || s.User == "" {
			continue
		}
		s.File = s.ID[strings.LastIndex(s.ID, "~")+1:] + ".yaml"
		// Where the branch is pushed is not a property of the data.
		s.URL = ""
		sets = append(sets, s)
	}
	return sets
}

// writeIndex brings the index of the store up to date.
func writeIndex(cfg *Config) error {
	if _, err := os.Stat(cfg.Store); err != nil {
		return nil
	}
	data, err := json.MarshalIndent(storeSets(cfg), "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(cfg.Store, indexName)
	data = append(data, '\n')
	if old, err := os.ReadFile(path); err == nil && string(old) == string(data) {
		return nil
	}
	return os.WriteFile(path, data, 0o644)
}

// cmdIndex writes the index of the store.
func cmdIndex(cfg *Config) error {
	if err := writeIndex(cfg); err != nil {
		return err
	}
	fmt.Printf("%d data set(s) in %s\n", len(storeSets(cfg)),
		filepath.Join(cfg.Store, indexName))
	return nil
}

// cmdSite writes the page as static files. The data sets are not copied:
// the page fetches them from the data branch when it is viewed, so new
// data shows up without publishing the site again.
func cmdSite(cfg *Config) error {
	if cfg.Out == "" || cfg.SiteRepo == "" || cfg.SiteBranch == "" {
		return errors.New("site needs -out, -site-repo and -site-branch")
	}
	m, err := loadManifest(filepath.Join(cfg.Dir, "manifest.yaml"))
	if err != nil {
		return err
	}
	built, err := buildPage(cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(cfg.Out, "src"), 0o755); err != nil {
		return err
	}
	web := filepath.Join(cfg.Dir, "web")
	files := map[string]string{
		"index.html":    filepath.Join(web, "index.html"),
		"app.css":       filepath.Join(web, "app.css"),
		"app.js":        filepath.Join(web, "app.js"),
		"compare.wasm":  filepath.Join(built, "compare.wasm"),
		"wasm_exec.js":  filepath.Join(built, "wasm_exec.js"),
		"manifest.yaml": filepath.Join(cfg.Dir, "manifest.yaml"),
	}
	for _, w := range m.Workloads {
		files[filepath.Join("src", w.Name+".clj")] = sourcePath(cfg, w)
	}
	for name, from := range files {
		data, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		to := filepath.Join(cfg.Out, name)
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
	}
	site, err := json.Marshal(Site{
		Data: "https://raw.githubusercontent.com/" + cfg.SiteRepo + "/" +
			cfg.SiteBranch + "/",
		URL: "https://github.com/" + cfg.SiteRepo + "/tree/" +
			cfg.SiteBranch,
	})
	if err != nil {
		return err
	}
	fmt.Printf("wrote the page to %s, with data from %s on %s\n", cfg.Out,
		cfg.SiteBranch, cfg.SiteRepo)
	return os.WriteFile(filepath.Join(cfg.Out, "site.json"),
		append(site, '\n'), 0o644)
}
