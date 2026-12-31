(ns bench.transduce)

;; Transducers: composed transducers through transduce and into.

(defn add-mod [acc x]
  (mod (+ acc x) 1000000007))

(defn run [n]
  (let [xf (comp (map inc)
                 (filter even?)
                 (map #(* % %))
                 (partition-by #(quot % 30))
                 (map #(reduce + %)))
        a (transduce xf (completing add-mod) 0 (range n))
        b (into []
                (comp (mapcat (fn [x] [x x]))
                      (dedupe)
                      (remove #(zero? (mod % 5)))
                      (take 1000))
                (range n))
        c (into [] (comp (map #(mod % 10)) (distinct)) (range n))
        d (transduce (comp (keep #(when (odd? %) (* 2 %))) (drop 5))
                     (completing add-mod)
                     0
                     (range n))]
    [a (count b) (reduce + b) (count c) d]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
