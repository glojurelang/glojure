(ns bench.multimethod-hierarchy)

;; Dispatch: multimethods resolved through a derive hierarchy and on class.

(derive ::poodle ::dog)
(derive ::dog ::animal)
(derive ::cat ::animal)

(defmulti legs identity)
(defmethod legs ::animal [_] 4)
(defmethod legs ::dog [_] 5)
(defmethod legs ::bird [_] 2)

(defmulti kind class)
(defmethod kind Long [_] 1)
(defmethod kind String [_] 2)
(defmethod kind :default [_] 3)

(def animals [::poodle ::dog ::cat ::bird ::animal])
(def things [1 "s" :k 2 "t"])

(defn run [n]
  (loop [i 0 acc 0]
    (if (< i n)
      (recur (inc i)
             (+ acc
                (legs (nth animals (mod i 5)))
                (kind (nth things (mod i 5)))))
      acc)))

(defn -main [& args]
  (println (run (parse-long (first args)))))
