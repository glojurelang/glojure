(ns bench.fib)

;; Calls: naive doubly recursive Fibonacci.
;; Exercises function call overhead and small integer arithmetic.

(defn fib [n]
  (if (< n 2)
    n
    (+ (fib (- n 1)) (fib (- n 2)))))

(defn run [n] (fib n))

(defn -main [& args]
  (println (run (parse-long (first args)))))
