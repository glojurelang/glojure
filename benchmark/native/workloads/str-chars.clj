(ns bench.str-chars
  (:require [clojure.string :as str]))

;; Strings: indexing into strings with count, nth and subs, and converting
;; between strings and collections of characters (seq, vec, mapv, apply
;; str, join). Half of the strings hold multi-byte characters.

(defn text [i]
  (let [word (str "item" (mod (* i 37) 1000) "-" (mod i 17))]
    (if (even? i)
      (str word " plain ascii text " word)
      (str word " café λ→✓ " word))))

(defn index-sum [s]
  (let [size (count s)]
    (loop [i 0 acc 0]
      (if (< i size)
        (recur (inc i) (+ acc (int (nth s i))))
        acc))))

(defn subs-sum [s]
  (let [size (count s)]
    (loop [i 0 acc 0]
      (if (< (+ i 3) size)
        (recur (+ i 2)
               (+ acc
                  (count (subs s i (+ i 3)))
                  (count (subs s i))
                  (int (nth (subs s i (+ i 3)) 2))))
        acc))))

(defn seq-sum [s]
  (loop [cs (seq s) acc 0]
    (if cs
      (recur (next cs) (+ acc (int (first cs))))
      acc)))

(defn convert [s]
  (let [v (vec s)
        codes (mapv int s)
        back (apply str v)
        joined (str/join (seq s))]
    (+ (count v)
       (count joined)
       (reduce + codes)
       (count back)
       (if (= s back joined) 1 0))))

(defn long-subs [n]
  (let [s (apply str (map #(mod % 10) (range 2000)))]
    (loop [i 0 acc 0]
      (if (< i n)
        (let [at (mod (* i 131) 1990)]
          (recur (inc i) (+ acc (int (nth (subs s at (+ at 5)) 4)))))
        acc))))

(defn run [n]
  (loop [i 0 a 0 b 0 c 0 d 0]
    (if (< i n)
      (let [s (text i)]
        (recur (inc i)
               (+ a (index-sum s))
               (+ b (subs-sum s))
               (+ c (seq-sum s))
               (+ d (convert s))))
      [a b c d (long-subs n)])))

(defn -main [& args]
  (println (run (parse-long (first args)))))
