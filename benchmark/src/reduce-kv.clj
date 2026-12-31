(ns bench.reduce-kv)

;; Reduce: reduce-kv over hash maps and vectors.

(defn run [n]
  (let [m (zipmap (range n) (map #(* % 3) (range n)))
        v (vec (range n))]
    [(reduce-kv (fn [acc k v] (+ acc k v)) 0 m)
     (reduce-kv (fn [acc i x] (+ acc (* i x))) 0 v)
     (count (reduce-kv (fn [acc k v] (if (even? k) (assoc acc v k) acc))
                       {}
                       m))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
