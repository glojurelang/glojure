(ns bench.nbody)

;; Float math: a small gravitational simulation.
;; Exercises double arithmetic, Math/sqrt and persistent vector updates.

(def bodies
  [[0.0 0.0 0.0 0.0 0.0 0.0 40.0]
   [5.0 -1.0 -0.1 0.6 2.8 -0.02 0.04]
   [8.0 4.0 -0.4 -1.0 1.8 0.008 0.01]
   [13.0 -15.0 -0.2 1.0 0.9 -0.01 0.002]
   [15.0 -26.0 0.2 0.9 0.6 -0.03 0.002]])

(defn accelerate [bs i dt]
  (let [b (nth bs i)
        x (nth b 0) y (nth b 1) z (nth b 2)]
    (loop [j 0 vx (nth b 3) vy (nth b 4) vz (nth b 5)]
      (if (< j (count bs))
        (if (= i j)
          (recur (inc j) vx vy vz)
          (let [o (nth bs j)
                dx (- x (nth o 0))
                dy (- y (nth o 1))
                dz (- z (nth o 2))
                d2 (+ (* dx dx) (* dy dy) (* dz dz))
                mag (/ (* dt (nth o 6)) (* d2 (Math/sqrt d2)))]
            (recur (inc j)
                   (- vx (* dx mag))
                   (- vy (* dy mag))
                   (- vz (* dz mag)))))
        (assoc b 3 vx 4 vy 5 vz)))))

(defn advance [bs dt]
  (let [moved (mapv (fn [i] (accelerate bs i dt)) (range (count bs)))]
    (mapv (fn [b]
            (assoc b
                   0 (+ (nth b 0) (* dt (nth b 3)))
                   1 (+ (nth b 1) (* dt (nth b 4)))
                   2 (+ (nth b 2) (* dt (nth b 5)))))
          moved)))

(defn kinetic [bs]
  (reduce (fn [e b]
            (+ e (* 0.5 (nth b 6)
                    (+ (* (nth b 3) (nth b 3))
                       (* (nth b 4) (nth b 4))
                       (* (nth b 5) (nth b 5))))))
          0.0
          bs))

(defn run [n]
  (loop [i 0 bs bodies]
    (if (< i n)
      (recur (inc i) (advance bs 0.01))
      (long (* 1000000.0 (kinetic bs))))))

(defn -main [& args]
  (println (run (parse-long (first args)))))
