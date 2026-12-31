(ns bench.math-interop)

;; Interop: java.lang.Math functions and String methods.

(defn run [n]
  (loop [i 1 acc 0.0 cnt 0]
    (if (<= i n)
      (let [x (double i)
            v (+ (Math/sqrt x)
                 (Math/sin x)
                 (Math/abs (Math/cos x))
                 (Math/log x)
                 (Math/pow x 0.25)
                 (Math/floor (/ x 3.0)))
            s (.toUpperCase (str "v" (mod i 100)))]
        (recur (inc i)
               (+ acc v)
               (+ cnt
                  (.length s)
                  (if (.startsWith s "V1") 1 0)
                  (Math/max 1 (Math/min 3 (rem i 5))))))
      [(long (/ acc 1000.0)) cnt])))

(defn -main [& args]
  (println (run (parse-long (first args)))))
