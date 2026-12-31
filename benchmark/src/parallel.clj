(ns bench.parallel)

;; Concurrency: futures and pmap over CPU-bound work.

(defn work [seed k]
  (loop [i 0 acc seed]
    (if (< i k)
      (recur (inc i) (mod (+ (* acc 31) i) 1000000007))
      acc)))

(defn run [n]
  (let [fs (mapv (fn [i] (future (work i n))) (range 8))
        a (reduce + (map deref fs))
        b (reduce + (pmap (fn [i] (work i (quot n 4))) (range 32)))]
    [(mod a 1000000007) (mod b 1000000007)]))

(defn -main [& args]
  (println (run (parse-long (first args))))
  ;; Without this the JVM thread pool keeps the process alive for a minute.
  (shutdown-agents))
