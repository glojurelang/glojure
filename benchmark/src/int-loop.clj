(ns bench.int-loop)

;; Integer math: a tight loop/recur with long arithmetic and bit operations.

(defn run [n]
  (loop [i 0 acc 0]
    (if (< i n)
      (recur (inc i)
             (mod (+ (* acc 31) (bit-xor i (quot i 7))) 1000000007))
      acc)))

(defn -main [& args]
  (println (run (parse-long (first args)))))
