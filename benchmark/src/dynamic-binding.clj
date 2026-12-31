(ns bench.dynamic-binding)

;; State: dynamic vars read and rebound with binding in a hot loop.

(def ^:dynamic *depth* 0)
(def ^:dynamic *scale* 1)

(defn leaf [x]
  (+ (* x *scale*) *depth*))

(defn nested [x d]
  (if (zero? d)
    (leaf x)
    (binding [*depth* (inc *depth*)]
      (nested x (dec d)))))

(defn run [n]
  (loop [i 0 acc 0]
    (if (< i n)
      (recur (inc i)
             (mod (+ acc
                     (binding [*scale* (inc (mod i 5))] (nested i 3))
                     (leaf i))
                  1000000007))
      acc)))

(defn -main [& args]
  (println (run (parse-long (first args)))))
