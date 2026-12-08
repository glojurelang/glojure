(ns bench.str-build
  (:require [clojure.string :as str]))

;; Strings: str concatenation, join, split, subs, replace and case changes.

(defn run [n]
  (let [words (mapv #(str "w" % "-" (mod (* % 31) 97)) (range n))
        joined (str/join "," words)
        parts (str/split joined #",")
        upper (str/upper-case (subs joined 0 (min 1000 (count joined))))
        sb (loop [i 0 s ""]
             (if (< i 2000) (recur (inc i) (str s (mod i 10))) s))
        rep (str/replace joined "w1" "W__")
        total (reduce + (map count parts))]
    [(count joined) (count parts) total (count upper) (count sb) (count rep)
     (str/includes? joined "w99-")
     (str/index-of joined "w50")
     (str/trim (str "  " (nth parts 7) " "))
     (count (str/reverse (subs joined 0 100)))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
