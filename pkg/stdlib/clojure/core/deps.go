package core

// reduce, reduce-kv, into and transduce fall back to the protocols of
// clojure.core.protocols for collections that do not reduce themselves
// (a string, a map entry seq), so they must be linked wherever
// clojure.core is, also in a compact AOT runtime.
import _ "github.com/glojurelang/glojure/pkg/stdlib/clojure/core/protocols"
