(ns bench.atom-swap)

;; State: atoms (swap!, reset!, compare-and-set!) and volatiles.

(defn run [n]
  (let [a (atom 0)
        m (atom {})
        v (volatile! 0)]
    (dotimes [i n]
      (swap! a + i)
      (when (zero? (mod i 16))
        (swap! m update (mod i 64) (fnil inc 0)))
      (vswap! v (fn [x] (mod (+ x (* i 3)) 1000003)))
      (when (zero? (mod i 1000))
        (compare-and-set! a @a (mod @a 1000000007))))
    [(mod @a 1000000007) (count @m) (get @m 0) @v (reset! a 5)]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
