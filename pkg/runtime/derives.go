package runtime

import (
	"sort"
	"sync"

	"github.com/glojurelang/glojure/pkg/lang"
)

// A derive call at the top level of a namespace changes
// clojure.core/global-hierarchy, a var of another namespace. The code
// generator writes only the vars of the namespace it compiles, so what
// a namespace derived while it loaded is recorded here for it to replay.

type derivePair struct {
	tag, parent any
}

var (
	deriveMtx  sync.Mutex
	nsDerives  = map[*lang.Namespace][]derivePair{}
	deriveSeen = map[string]bool{}
)

// globalParents returns the :parents map of the global hierarchy, or
// nil before clojure.core has defined it.
func globalParents() any {
	core := lang.FindNamespace(lang.NewSymbol("clojure.core"))
	if core == nil {
		return nil
	}
	vr := core.FindInternedVar(lang.NewSymbol("global-hierarchy"))
	if vr == nil || !vr.HasRoot() {
		return nil
	}
	h, ok := vr.Get().(lang.IPersistentMap)
	if !ok {
		return nil
	}
	return lang.Get(h, lang.NewKeyword("parents"))
}

// recordDerives stores for ns what the global hierarchy gained since
// before was read. A namespace loaded meanwhile recorded its own pairs
// first, and those are not recorded again.
func recordDerives(ns *lang.Namespace, before any) {
	after := globalParents()
	if after == nil || lang.Identical(before, after) {
		return
	}
	byKey := map[string]derivePair{}
	deriveMtx.Lock()
	defer deriveMtx.Unlock()
	for seq := lang.Seq(after); seq != nil; seq = seq.Next() {
		entry := seq.First().(lang.IMapEntry)
		tag := entry.Key()
		var old any
		if before != nil {
			old = lang.Get(before, tag)
		}
		for ps := lang.Seq(entry.Val()); ps != nil; ps = ps.Next() {
			parent := ps.First()
			if set, ok := old.(lang.IPersistentSet); ok && set.Contains(parent) {
				continue
			}
			key := lang.PrintString(tag) + " " + lang.PrintString(parent)
			if deriveSeen[key] {
				continue
			}
			deriveSeen[key] = true
			byKey[key] = derivePair{tag, parent}
		}
	}
	sorted := make([]string, 0, len(byKey))
	for key := range byKey {
		sorted = append(sorted, key)
	}
	sort.Strings(sorted)
	for _, key := range sorted {
		nsDerives[ns] = append(nsDerives[ns], byKey[key])
	}
}

// derivesOf returns what ns added to the global hierarchy.
func derivesOf(ns *lang.Namespace) []derivePair {
	deriveMtx.Lock()
	defer deriveMtx.Unlock()
	return nsDerives[ns]
}
