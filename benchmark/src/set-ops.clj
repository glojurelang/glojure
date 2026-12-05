(ns bench.set-ops)

;; Sets: building hash sets, membership, conj, disj and set-as-function.

(defn run [n]
  (let [a (into #{} (range 0 n 2))
        b (into #{} (range 0 n 3))
        u (into a b)
        i (into #{} (filter a) b)
        d (reduce disj a b)
        hits (loop [k 0 c 0]
               (if (< k n) (recur (inc k) (if (contains? u k) (inc c) c)) c))
        s2 (loop [k 0 s a]
             (if (< k n) (recur (+ k 4) (disj s k)) s))
        s3 (loop [k 0 s #{}]
             (if (< k n) (recur (inc k) (conj s (mod (* k 7919) 4096))) s))]
    [(count u) (count i) (count d) hits (count s2) (count s3)
     (every? a i) (some? (b 3)) (nil? (a 3))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
