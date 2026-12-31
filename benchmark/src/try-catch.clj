(ns bench.try-catch)

;; Exceptions: throw, catch, finally and ex-info with ex-data.

(defn risky [i]
  (if (zero? (mod i 3))
    (throw (ex-info "boom" {:i i}))
    i))

(defn run [n]
  (loop [i 0 acc 0 caught 0 fin 0]
    (if (< i n)
      (let [f (volatile! 0)
            r (try
                (risky i)
                (catch Exception e
                  (- -1 (:i (ex-data e))))
                (finally
                  (vreset! f 1)))]
        (recur (inc i)
               (+ acc r)
               (if (neg? r) (inc caught) caught)
               (+ fin @f)))
      [acc caught fin])))

(defn -main [& args]
  (println (run (parse-long (first args)))))
