(ns bench.protocol-dispatch)

;; Dispatch: protocol methods on records, called through a mixed vector.

(defprotocol Shape
  (area [s])
  (perimeter [s])
  (scale [s k]))

(defrecord Rect [w h]
  Shape
  (area [_] (* w h))
  (perimeter [_] (* 2 (+ w h)))
  (scale [_ k] (->Rect (* w k) (* h k))))

(defrecord Square [s]
  Shape
  (area [_] (* s s))
  (perimeter [_] (* 4 s))
  (scale [_ k] (->Square (* s k))))

(defrecord Tri [a b c]
  Shape
  (area [_] (quot (* a b) 2))
  (perimeter [_] (+ a b c))
  (scale [_ k] (->Tri (* a k) (* b k) (* c k))))

(extend-protocol Shape
  nil
  (area [_] 0)
  (perimeter [_] 0)
  (scale [_ k] nil))

(def shapes
  [(->Rect 3 4) (->Square 5) (->Tri 3 4 5) nil (->Rect 1 9) (->Square 2)
   (->Tri 6 8 10)])

(defn run [n]
  (loop [i 0 acc 0]
    (if (< i n)
      (let [s (nth shapes (mod i 7))]
        (recur (inc i)
               (mod (+ acc (area s) (perimeter s)
                       (area (scale s (inc (mod i 3)))))
                    1000000007)))
      acc)))

(defn -main [& args]
  (println (run (parse-long (first args)))))
