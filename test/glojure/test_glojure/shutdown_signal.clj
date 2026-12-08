(ns glojure.test-glojure.shutdown-signal
  (:use clojure.test))

;; java.lang.Runtime shutdown hooks and sun.misc.Signal, as portable
;; Clojure code uses them. Hooks themselves run after the script ends and
;; cannot be asserted here; the Go tests in pkg/javacompat/shutdown cover that.

;; Hooks and handlers run on goroutines that see the root bindings, so the
;; standard streams must have root values.
(deftest standard-streams-have-roots
  (is (some? (.getRawRoot #'*out*)))
  (is (some? (.getRawRoot #'*err*)))
  (is (some? (.getRawRoot #'*in*))))

(deftest runtime-singleton
  (let [rt (Runtime/getRuntime)]
    (is (identical? rt (Runtime/getRuntime)))
    (is (identical? rt (java.lang.Runtime/getRuntime)))
    (is (pos? (.availableProcessors rt)))))

(deftest add-and-remove-hook
  (let [rt (Runtime/getRuntime)
        hook (Thread. (fn [] nil) "test-hook")]
    (is (= "test-hook" (.getName hook)))
    (.addShutdownHook rt hook)
    (is (true? (.removeShutdownHook rt hook)))
    (is (false? (.removeShutdownHook rt hook)))))

(deftest thread-run
  (let [ran (atom false)
        t (Thread. #(reset! ran true))]
    (.run t)
    (is (true? @ran))))

(deftest signal-construction
  (let [sig (sun.misc.Signal. "TERM")]
    (is (= "TERM" (.getName sig)))
    (is (= 15 (.getNumber sig)))
    (is (= "SIGTERM" (str sig)))
    (is (= "INT" (.getName (sun.misc.Signal. "int")))))
  (is (thrown? Exception (sun.misc.Signal. "BOGUS"))))

(deftest signal-handlers
  (let [sig (sun.misc.Signal. "USR1")
        got (promise)
        prev (sun.misc.Signal/handle sig (fn [s] (deliver got (.getName s))))]
    (is (identical? sun.misc.SignalHandler/SIG_DFL prev))
    (sun.misc.Signal/raise sig)
    (is (= "USR1" (deref got 5000 :timeout)))
    (is (fn? (sun.misc.Signal/handle sig sun.misc.SignalHandler/SIG_IGN)))
    (sun.misc.Signal/raise sig)
    (is (identical? sun.misc.SignalHandler/SIG_IGN
                    (sun.misc.Signal/handle sig sun.misc.SignalHandler/SIG_DFL)))))

(run-tests)
