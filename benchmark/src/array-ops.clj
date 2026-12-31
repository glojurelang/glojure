(ns bench.array-ops)

;; Arrays: primitive long and double arrays with aget, aset, alength,
;; aclone, areduce and amap, in many rounds over small arrays.

(def size 256)

(defn fill [round]
  (let [^longs a (long-array size)]
    (loop [i 0]
      (when (< i size)
        (aset a i (long (mod (* (+ i round) 31) 1009)))
        (recur (inc i))))
    a))

(defn prefix-sum [^longs a]
  (let [^longs b (aclone a)
        n (alength b)]
    (loop [i 1]
      (when (< i n)
        (aset b i (long (mod (+ (aget b i) (aget b (dec i))) 1000003)))
        (recur (inc i))))
    b))

(defn sieve [n]
  (let [^longs flags (long-array (inc n))]
    (loop [i 2 primes 0]
      (if (<= i n)
        (if (zero? (aget flags i))
          (do
            (loop [j (* i i)]
              (when (<= j n)
                (aset flags j 1)
                (recur (+ j i))))
            (recur (inc i) (inc primes)))
          (recur (inc i) primes))
        primes))))

(defn dot [^doubles x ^doubles y]
  (let [n (alength x)]
    (loop [i 0 acc 0.0]
      (if (< i n)
        (recur (inc i) (+ acc (* (aget x i) (aget y i))))
        acc))))

(defn round [r]
  (let [^longs a (fill r)
        ^longs b (prefix-sum a)
        ^doubles x (double-array size 0.5)
        ^doubles y (double-array (map #(double (mod (+ % r) 7)) (range size)))
        total (areduce a i acc 0 (+ acc (aget a i)))
        ^longs twice (amap a i ret (long (* 2 (aget a i))))]
    (+ total
       (aget b (dec size))
       (aget twice (mod r size))
       (sieve (+ size (mod r 16)))
       (long (dot x y)))))

(defn run [n]
  (loop [r 0 acc 0]
    (if (< r n)
      (recur (inc r) (mod (+ (* acc 31) (round r)) 1000000007))
      acc)))

(defn -main [& args]
  (println (run (parse-long (first args)))))
