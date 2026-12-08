(ns bench.sieve)

;; Integer math: primes by trial division against a growing vector.
;; Exercises rem, comparisons, nth and conj.

(defn prime? [primes n]
  (loop [i 0]
    (let [p (nth primes i)]
      (cond
        (> (* p p) n) true
        (zero? (rem n p)) false
        :else (recur (inc i))))))

(defn run [n]
  (loop [k 3 primes [2]]
    (if (< k n)
      (recur (+ k 2) (if (prime? primes k) (conj primes k) primes))
      [(count primes) (peek primes)])))

(defn -main [& args]
  (println (run (parse-long (first args)))))
