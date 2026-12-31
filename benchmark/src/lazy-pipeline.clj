(ns bench.lazy-pipeline)

;; Lazy seqs: map, filter, mapcat, partition, iterate, interleave, cycle.

(defn run [n]
  (let [xs (->> (range n)
                (map #(* % 3))
                (filter odd?)
                (mapcat (fn [x] [x (inc x)]))
                (partition 4)
                (map #(reduce + %))
                (remove #(zero? (mod % 7))))
        ys (take-while #(< % 100000) (iterate #(+ 3 (* 2 %)) 1))
        zs (->> (interleave (range n) (cycle [1 2 3]))
                (drop 10)
                (take-nth 3)
                (take (quot n 2)))]
    [(count xs)
     (mod (reduce + xs) 1000000007)
     (last ys)
     (reduce + zs)
     (first (drop (quot n 4) (map inc (range))))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
