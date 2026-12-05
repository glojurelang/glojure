(ns bench.varargs)

;; Calls: variadic functions, multiple arities and apply.

(defn sum-all [& xs]
  (reduce + 0 xs))

(defn arity
  ([a] a)
  ([a b] (+ a b))
  ([a b c] (+ a b c))
  ([a b c & more] (+ a b c (count more))))

(defn run [n]
  (loop [i 0 acc 0]
    (if (< i n)
      (recur (inc i)
             (mod (+ acc
                     (sum-all i 1 2 3)
                     (apply sum-all i [4 5 6])
                     (arity i)
                     (arity i 1)
                     (arity i 1 2)
                     (arity i 1 2 3 4)
                     (apply arity [i 2 3 4 5 6]))
                  1000000007))
      acc)))

(defn -main [& args]
  (println (run (parse-long (first args)))))
