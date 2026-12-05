(ns bench.permutations)

;; Vectors: generates every permutation and counts pancake flips.
;; Exercises indexed vector updates, subvec, into and nested loops.

(defn flips [perm]
  (loop [p perm c 0]
    (let [k (nth p 0)]
      (if (zero? k)
        c
        (recur (loop [i 0 j k p p]
                 (if (< i j)
                   (let [a (nth p i) b (nth p j)]
                     (recur (inc i) (dec j) (assoc p i b j a)))
                   p))
               (inc c))))))

(defn each-perm [prefix remaining acc f]
  (if (empty? remaining)
    (f acc prefix)
    (loop [i 0 acc acc]
      (if (< i (count remaining))
        (recur (inc i)
               (each-perm (conj prefix (nth remaining i))
                          (into (subvec remaining 0 i)
                                (subvec remaining (inc i)))
                          acc
                          f))
        acc))))

(defn run [n]
  (each-perm [] (vec (range n)) [0 0]
             (fn [[mx sum] p]
               (let [c (flips p)]
                 [(max mx c) (+ sum c)]))))

(defn -main [& args]
  (println (run (parse-long (first args)))))
