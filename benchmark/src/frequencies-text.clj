(ns bench.frequencies-text)

;; Strings and maps: frequencies and group-by over generated text.

(def alphabet "abcdefghij")

(defn run [n]
  (let [text (apply str
                    (map #(nth alphabet (mod (quot (* % %) 7) 10)) (range n)))
        f (frequencies (seq text))
        words (map #(subs text % (+ % 3)) (range 0 (- n 3) 3))
        wf (frequencies words)
        top (take 3 (sort-by (fn [[w c]] [(- c) w]) wf))
        g (group-by #(mod (count (filter #{\a \e} %)) 2) (take 1000 words))]
    [(count text) (get f \a) (get f \j 0) (count wf) (vec top)
     (count (get g 1))]))

(defn -main [& args]
  (println (run (parse-long (first args)))))
