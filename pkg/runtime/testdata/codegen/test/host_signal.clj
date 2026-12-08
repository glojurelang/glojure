(ns codegen.test.host-signal)

;; AOT twin of test/glojure/test_glojure/shutdown_signal.clj: the
;; java.lang.Runtime, java.lang.Thread and sun.misc.Signal bridges must
;; resolve as host classes in compiled code. Raising a signal and running
;; the hooks are left to the interpreted test, since they end the process.

(defn- check [name ok] (when-not ok name))

(defn ^{:expected-output :ok} -main []
  (let [rt (Runtime/getRuntime)
        hook (Thread. (fn [] nil) "hook")
        ran (atom false)
        sig (sun.misc.Signal. "USR1")]
    (or
     (check :runtime-singleton (identical? rt (java.lang.Runtime/getRuntime)))
     (check :processors (pos? (.availableProcessors rt)))
     (check :thread-name (= "hook" (.getName hook)))
     (check :thread-run (do (.run (Thread. #(reset! ran true))) @ran))
     (check :add-hook (do (.addShutdownHook rt hook) true))
     (check :remove-hook (true? (.removeShutdownHook rt hook)))
     (check :remove-again (false? (.removeShutdownHook rt hook)))
     (check :signal-name (= "USR1" (.getName sig)))
     (check :signal-number (= 10 (.getNumber sig)))
     (check :signal-str (= "SIGUSR1" (str sig)))
     (check :signal-lower (= "TERM" (.getName (sun.misc.Signal. "sigterm"))))
     (check :handle-returns-dfl
            (identical? sun.misc.SignalHandler/SIG_DFL
                        (sun.misc.Signal/handle sig sun.misc.SignalHandler/SIG_IGN)))
     (check :handle-returns-ign
            (identical? sun.misc.SignalHandler/SIG_IGN
                        (sun.misc.Signal/handle sig sun.misc.SignalHandler/SIG_DFL)))
     (check :unknown-signal
            (= "caught" (try (sun.misc.Signal. "BOGUS")
                             (catch Exception e "caught"))))
     :ok)))
