(ns bench.binary-trees)

;; Allocation: builds and walks many short-lived binary trees.
;; Exercises the allocator, the garbage collector and recursion.

(defn make [d]
  (if (zero? d)
    [nil nil]
    [(make (dec d)) (make (dec d))]))

(defn check [t]
  (if (nil? (nth t 0))
    1
    (+ 1 (check (nth t 0)) (check (nth t 1)))))

(defn run [n]
  (let [long-lived (make n)
        counts (loop [d 4 acc []]
                 (if (<= d n)
                   (let [iters (bit-shift-left 1 (- (+ n 4) d))]
                     (recur (+ d 2)
                            (conj acc
                                  (loop [i 0 c 0]
                                    (if (< i iters)
                                      (recur (inc i) (+ c (check (make d))))
                                      c)))))
                   acc))]
    [(check (make (inc n))) counts (check long-lived)]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
