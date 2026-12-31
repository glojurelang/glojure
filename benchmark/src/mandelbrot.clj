(ns bench.mandelbrot)

;; Float math: nested numeric loops over doubles.

(defn iterations [cr ci limit]
  (loop [zr 0.0 zi 0.0 i 0]
    (if (or (= i limit) (> (+ (* zr zr) (* zi zi)) 4.0))
      i
      (recur (+ (- (* zr zr) (* zi zi)) cr)
             (+ (* 2.0 zr zi) ci)
             (inc i)))))

(defn run [n]
  (loop [y 0 total 0]
    (if (< y n)
      (recur (inc y)
             (loop [x 0 t total]
               (if (< x n)
                 (recur (inc x)
                        (+ t (iterations (- (/ (* 3.0 x) n) 2.0)
                                         (- (/ (* 2.0 y) n) 1.0)
                                         50)))
                 t)))
      total)))

(defn -main [& args]
  (println (run (parse-long (first args)))))
