(ns bench.closures)

;; Calls: closures, higher-order functions, comp and partial.

(defn make-adder [k]
  (fn [x] (+ x k)))

(defn twice [g]
  (fn [x] (g (g x))))

(defn run [n]
  (let [fs (mapv make-adder (range 8))
        f (fn [x] (reduce (fn [acc g] (g acc)) x fs))
        h (twice f)
        c (comp inc (partial * 2) (make-adder 5))
        p (partial + 3)]
    (loop [i 0 acc 0]
      (if (< i n)
        (recur (inc i) (mod (+ acc (h i) (c i) (p i)) 1000000007))
        acc))))

(defn -main [& args]
  (println (run (parse-long (first args)))))
