(ns bench.multimethod-dispatch)

;; Dispatch: multimethods on a keyword and on a vector of keywords.

(defmulti area :kind)
(defmethod area :rect [{:keys [w h]}] (* w h))
(defmethod area :square [{:keys [s]}] (* s s))
(defmethod area :default [_] 1)

(defmulti combine (fn [a b] [(:kind a) (:kind b)]))
(defmethod combine [:rect :rect] [a b] (+ (:w a) (:w b)))
(defmethod combine [:rect :square] [a b] (* (:w a) (:s b)))
(defmethod combine [:square :rect] [a b] (- (:s a) (:h b)))
(defmethod combine :default [a b] 7)

(def shapes
  [{:kind :rect :w 3 :h 4} {:kind :square :s 5} {:kind :blob}
   {:kind :rect :w 2 :h 7} {:kind :square :s 3}])

(defn run [n]
  (loop [i 0 acc 0]
    (if (< i n)
      (let [a (nth shapes (mod i 5))
            b (nth shapes (mod (* i 3) 5))]
        (recur (inc i)
               (mod (+ acc (area a) (combine a b)) 1000000007)))
      acc)))

(defn -main [& args]
  (println (run (parse-long (first args)))))
