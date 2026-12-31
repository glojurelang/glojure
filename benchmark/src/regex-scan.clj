(ns bench.regex-scan
  (:require [clojure.string :as str]))

;; Regex: re-seq, re-find, re-matches, and regex split and replace.

(defn line [i]
  (str "user" i "@host" (mod i 13) ".example.com id=" (* i 17)
       " tag:" (if (even? i) "alpha" "beta") ";"))

(defn run [n]
  (let [text (str/join " " (map line (range n)))
        emails (re-seq #"[a-z]+\d+@[a-z]+\d+\.example\.com" text)
        ids (map #(parse-long (second %)) (re-seq #"id=(\d+)" text))
        replaced (str/replace text #"tag:(alpha|beta)" "t=$1")
        sevens (count (filter #(re-find #"^user\d*7@" %) emails))
        parts (str/split text #";\s*")]
    [(count emails) (reduce + ids) (count replaced) sevens
     (count (remove empty? parts))
     (re-matches #"(\w+)@(\w+)\..*" (first emails))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
