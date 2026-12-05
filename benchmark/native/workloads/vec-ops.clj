(ns bench.vec-ops)

;; Vectors: conj, nth, assoc, pop, peek and subvec on persistent vectors.

(defn run [n]
  (let [v (loop [i 0 v []]
            (if (< i n) (recur (inc i) (conj v (* i 3))) v))
        v (loop [i 0 v v]
            (if (< i n)
              (recur (+ i 2) (assoc v i (+ (nth v i) (v (quot i 2)))))
              v))
        s (loop [i 0 s 0]
            (if (< i n) (recur (inc i) (+ s (nth v i))) s))
        popped (loop [v v k (quot n 2)]
                 (if (pos? k) (recur (pop v) (dec k)) v))]
    [(count v) s (count popped) (peek popped) (reduce + (subvec v 10 20))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
