(ns bench.reduce-range)

;; Reduce: reduce over ranges, lazy seqs and map entries, and reductions.

(defn run [n]
  [(reduce + (range n))
   (reduce (fn [acc x] (mod (+ (* acc 31) x) 1000000007)) 7 (range n))
   (reduce (fn [acc [k v]] (+ acc k v)) 0 (zipmap (range 1000) (range 1000)))
   (count (reductions + (range 1000)))
   (reduce max (map #(mod (* % 7919) 10007) (range n)))])

(defn -main [& args]
  (println (run (parse-long (first args)))))
