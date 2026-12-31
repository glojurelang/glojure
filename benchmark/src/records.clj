(ns bench.records)

;; Records: construction, keyword field access, assoc, update, equality
;; and use as map keys.

(defrecord Point [x y])
(defrecord Particle [pos vel mass])

(defn step [p]
  (let [{:keys [pos vel]} p]
    (-> p
        (assoc :pos (->Point (mod (+ (:x pos) (:x vel)) 1009)
                             (mod (+ (:y pos) (:y vel)) 1013)))
        (update :mass inc))))

(defn run [n]
  (let [ps (mapv (fn [i] (->Particle (->Point i (* 2 i))
                                     (map->Point {:x (inc i) :y 3})
                                     1))
                 (range 16))
        ps (loop [i 0 ps ps]
             (if (< i n) (recur (inc i) (mapv step ps)) ps))
        seen (reduce (fn [m p] (assoc m (:pos p) (:mass p))) {} ps)]
    [(reduce + (map (comp :x :pos) ps))
     (reduce + (map (comp :y :pos) ps))
     (:mass (first ps))
     (count seen)
     (= (->Point 1 2) (->Point 1 2))
     (get seen (:pos (peek ps)))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
