(ns bench.set-algebra
  (:require [clojure.set :as set]))

;; Sets: clojure.set union, intersection, difference, subset? and select.

(defn run [n]
  (let [a (into #{} (range 0 n 2))
        b (into #{} (range 0 n 3))
        u (set/union a b)
        i (set/intersection a b)
        d (set/difference a b)
        s (set/select #(zero? (mod % 5)) u)]
    [(count u) (count i) (count d) (count s) (set/subset? i a)
     (set/superset? i a)]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
