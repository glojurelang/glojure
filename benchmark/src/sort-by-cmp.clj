(ns bench.sort-by-cmp)

;; Sorting: sort and sort-by with default, custom and composite comparators.

(defn lcg [x]
  (mod (+ (* x 1103515245) 12345) 2147483648))

(defn run [n]
  (let [xs (vec (take n (iterate lcg 42)))
        a (sort xs)
        b (sort-by #(mod % 1000) xs)
        c (sort (fn [x y] (compare y x)) xs)
        recs (mapv (fn [x] {:id x :k (mod x 100) :name (str "n" (mod x 1000))})
                   xs)
        d (sort-by (juxt :k :name :id) recs)
        e (sort-by :name recs)]
    [(first a) (last a) (first b) (first c)
     (:id (first d)) (:id (last d)) (:name (first e))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
