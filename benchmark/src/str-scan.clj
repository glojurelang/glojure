(ns bench.str-scan
  (:require [clojure.string :as str]))

;; Strings: a tokenizer over many short lines. Each line becomes a vector
;; of characters that is walked by index, with set membership tests and
;; one subs per token.

(defn line [i]
  (str/join " "
            [(str "name-" (mod (* i 31) 97))
             "=:"
             (str "f" (mod i 13) "(" (mod (* i 7) 1000) ")")
             (nth ["+" "*" "-" "<=" "=="] (mod i 5))
             (str "x.y" (mod i 9) ".z")
             (str "\"s" (mod i 11) "\"")]))

(defn scan-while [cs pos size cset]
  (loop [pos pos]
    (if (and (< pos size) (contains? cset (nth cs pos)))
      (recur (inc pos))
      pos)))

(defn scan-string [cs pos size]
  (loop [pos (inc pos)]
    (cond
      (>= pos size) pos
      (= \" (nth cs pos)) (inc pos)
      :else (recur (inc pos)))))

(defn scan [text alpha digit space]
  (let [cs (vec text)
        size (count cs)]
    (loop [pos 0 words 0 nums 0 strs 0 others 0 total 0 hash 7]
      (if (>= pos size)
        [words nums strs others total hash]
        (let [c (nth cs pos)
              kind (cond
                     (contains? space c) 0
                     (contains? alpha c) 1
                     (contains? digit c) 2
                     (= \" c) 3
                     :else 4)
              end (case kind
                    0 (scan-while cs pos size space)
                    1 (scan-while cs pos size alpha)
                    2 (scan-while cs pos size digit)
                    3 (scan-string cs pos size)
                    (inc pos))
              token (subs text pos end)
              size1 (count token)]
          (recur end
                 (if (= kind 1) (inc words) words)
                 (if (= kind 2) (inc nums) nums)
                 (if (= kind 3) (inc strs) strs)
                 (if (= kind 4) (inc others) others)
                 (+ total size1)
                 (mod (+ (* hash 31) size1 kind (int (nth token 0)))
                      1000000007)))))))

(defn run [n]
  (let [alpha (set "abcdefghijklmnopqrstuvwxyz-")
        digit (set "0123456789")
        space #{\space \tab}]
    (loop [i 0 acc [0 0 0 0 0 0]]
      (if (< i n)
        (let [res (scan (line i) alpha digit space)]
          (recur (inc i)
                 (conj (mapv + (pop acc) (pop res))
                       (mod (+ (* 31 (peek acc)) (peek res))
                            1000000007))))
        acc))))

(defn -main [& args]
  (println (run (parse-long (first args)))))
