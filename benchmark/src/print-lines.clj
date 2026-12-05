(ns bench.print-lines)

;; I/O: writes many lines to stdout with println, print, prn and pr-str.

(defn run [n]
  (dotimes [i n]
    (println i (* i i) "line")
    (when (zero? (mod i 4))
      (print "k" i "\n")
      (prn {:id i :tags [:a "b"]})
      (println (pr-str [i "s" :k]))))
  n)

(defn -main [& args]
  (println (run (parse-long (first args)))))
