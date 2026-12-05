(ns bench.hello)

;; Startup baseline: does no work beyond printing its argument.

(defn run [n] n)

(defn -main [& args]
  (println (run (parse-long (first args)))))
