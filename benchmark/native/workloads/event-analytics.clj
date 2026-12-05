(ns bench.event-analytics
  (:require [clojure.string :as str]))

;; Mixed: an application-shaped job that generates event maps, groups and
;; aggregates them, sorts the summary and formats a report.

(defn lcg [x]
  (mod (+ (* x 1103515245) 12345) 2147483648))

(def kinds [:view :click :buy :refund])

(defn make-events [n]
  (loop [i 0 seed 7 acc []]
    (if (< i n)
      (let [s (lcg seed)]
        (recur (inc i)
               s
               (conj acc {:id i
                          :user (str "u" (mod s 500))
                          :kind (nth kinds (mod (quot s 500) 4))
                          :amount (mod (quot s 2000) 200)
                          :ts (+ 1000000 (* i 37))})))
      acc)))

(defn amount-of [kind evs]
  (reduce + (map :amount (filter #(= kind (:kind %)) evs))))

(defn summarize [events]
  (->> events
       (group-by :user)
       (map (fn [[user evs]]
              {:user user
               :events (count evs)
               :revenue (- (amount-of :buy evs) (amount-of :refund evs))
               :kinds (frequencies (map :kind evs))
               :span (- (apply max (map :ts evs)) (apply min (map :ts evs)))}))
       (sort-by (juxt (comp - :revenue) :user))))

(defn run [n]
  (let [s (vec (summarize (make-events n)))
        report (str/join ";" (map #(str (:user %) "=" (:revenue %)) (take 5 s)))]
    [(count s)
     report
     (reduce + (map :events s))
     (reduce + (map :span s))
     (get-in s [0 :kinds :buy])]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
