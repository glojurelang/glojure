(ns bench.nested-maps)

;; Maps: update-in, assoc-in and get-in on nested keyword maps.

(def regions [:north :south :east :west])
(def kinds [:click :view :buy])

(defn run [n]
  (let [m (loop [i 0 m {}]
            (if (< i n)
              (let [r (nth regions (mod i 4))
                    k (nth kinds (mod i 3))]
                (recur (inc i)
                       (-> m
                           (update-in [r k :count] (fnil inc 0))
                           (update-in [r k :total] (fnil + 0) (mod i 17))
                           (assoc-in [r :last] i))))
              m))]
    [(get-in m [:north :click :count])
     (get-in m [:west :buy :total])
     (get-in m [:east :last])
     (reduce + (for [r regions k kinds] (get-in m [r k :total] 0)))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
