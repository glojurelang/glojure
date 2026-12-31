(ns bench.map-ops)

;; Maps: assoc, get, dissoc and contains? on hash maps with integer keys,
;; plus keyword-keyed small maps used like records.

(def ks [:a :b :c :d :e :f :g :h])

(defn run [n]
  (let [m (loop [i 0 m {}]
            (if (< i n) (recur (inc i) (assoc m i (* i i))) m))
        s (loop [i 0 s 0]
            (if (< i n)
              (recur (inc i) (mod (+ s (get m i 0) (get m (+ i n) 1)) 1000000007))
              s))
        m2 (loop [i 0 m m]
             (if (< i n) (recur (+ i 3) (dissoc m i)) m))
        rec (loop [i 0 r {:a 0 :b 0 :c 0 :d 0 :e 0 :f 0 :g 0 :h 0}]
              (if (< i n)
                (let [k (nth ks (mod i 8))]
                  (recur (inc i) (assoc r k (+ (k r) i))))
                r))]
    [(count m) s (count m2) (:a rec) (:h rec)
     (contains? m2 3) (contains? m2 4)]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
