(ns bench.transient-build)

;; Transients: building vectors, maps and sets with conj! and assoc!.

(defn run [n]
  (let [v (persistent!
           (loop [i 0 t (transient [])]
             (if (< i n) (recur (inc i) (conj! t (* i 2))) t)))
        m (persistent!
           (loop [i 0 t (transient {})]
             (if (< i n) (recur (inc i) (assoc! t i (- n i))) t)))
        s (persistent!
           (loop [i 0 t (transient #{})]
             (if (< i n) (recur (inc i) (conj! t (mod (* i 7) 1000))) t)))]
    [(count v) (nth v (dec n)) (count m) (get m 10) (count s)]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
