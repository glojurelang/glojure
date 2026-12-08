package shutdown

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/glojurelang/glojure/pkg/lang"
	"github.com/glojurelang/glojure/pkg/pkgmap"
)

// reset returns the package to its initial state so each test can run the
// hooks once.
func reset() {
	mu.Lock()
	defer mu.Unlock()
	hooks = nil
	state = idle
	runnerGID = 0
	done = make(chan struct{})
}

func hook(log *[]string, name string) lang.IFn {
	return lang.FnFunc(func(args ...any) any {
		*log = append(*log, name)
		return nil
	})
}

func TestGetRuntimeIsRegistered(t *testing.T) {
	method, ok := pkgmap.Get("Runtime.getRuntime")
	if !ok {
		t.Fatal("Runtime.getRuntime is not registered")
	}
	rt := lang.Apply0(method.(lang.IFn)).(*Runtime)
	if rt != GetRuntime() {
		t.Fatal("Runtime/getRuntime did not return the singleton")
	}
	if rt.AvailableProcessors() < 1 {
		t.Fatal("availableProcessors < 1")
	}
	if _, ok := pkgmap.Get("java.lang.Runtime"); !ok {
		t.Fatal("java.lang.Runtime is not a host class")
	}
}

func TestHooksRunOnceMostRecentFirst(t *testing.T) {
	reset()
	var log []string
	rt := GetRuntime()
	rt.AddShutdownHook(hook(&log, "first"))
	rt.AddShutdownHook(hook(&log, "second"))
	RunHooks()
	RunHooks()
	if got := strings.Join(log, " "); got != "second first" {
		t.Fatalf("hooks ran as %q, want %q", got, "second first")
	}
}

func TestRemoveShutdownHook(t *testing.T) {
	reset()
	var log []string
	rt := GetRuntime()
	keep := hook(&log, "keep")
	drop := hook(&log, "drop")
	rt.AddShutdownHook(keep)
	rt.AddShutdownHook(drop)
	if !rt.RemoveShutdownHook(drop) {
		t.Fatal("removing a registered hook returned false")
	}
	if rt.RemoveShutdownHook(drop) {
		t.Fatal("removing a hook twice returned true")
	}
	RunHooks()
	if got := strings.Join(log, " "); got != "keep" {
		t.Fatalf("hooks ran as %q, want %q", got, "keep")
	}
}

func TestDuplicateHookPanics(t *testing.T) {
	reset()
	var log []string
	rt := GetRuntime()
	h := hook(&log, "h")
	rt.AddShutdownHook(h)
	defer func() {
		if recover() == nil {
			t.Fatal("adding a hook twice did not panic")
		}
	}()
	rt.AddShutdownHook(h)
}

func TestPanicInHookIsContained(t *testing.T) {
	reset()
	var log []string
	rt := GetRuntime()
	rt.AddShutdownHook(hook(&log, "after"))
	rt.AddShutdownHook(lang.FnFunc(func(args ...any) any { panic("boom") }))
	rt.AddShutdownHook(hook(&log, "before"))
	RunHooks()
	if got := strings.Join(log, " "); got != "before after" {
		t.Fatalf("hooks ran as %q, want %q", got, "before after")
	}
}

func TestAddHookDuringShutdownPanics(t *testing.T) {
	reset()
	rt := GetRuntime()
	var panicked bool
	rt.AddShutdownHook(lang.FnFunc(func(args ...any) any {
		defer func() { panicked = recover() != nil }()
		rt.AddShutdownHook(lang.FnFunc(func(args ...any) any { return nil }))
		return nil
	}))
	RunHooks()
	if !panicked {
		t.Fatal("addShutdownHook during shutdown did not panic")
	}
}

func TestRunHooksFromHookReturns(t *testing.T) {
	reset()
	rt := GetRuntime()
	var log []string
	rt.AddShutdownHook(hook(&log, "later"))
	rt.AddShutdownHook(lang.FnFunc(func(args ...any) any {
		RunHooks() // what a hook calling System/exit does; must not hang
		log = append(log, "exiting")
		return nil
	}))
	RunHooks()
	if got := strings.Join(log, " "); got != "exiting later" {
		t.Fatalf("hooks ran as %q, want %q", got, "exiting later")
	}
}

func TestRunnableHook(t *testing.T) {
	reset()
	ran := false
	GetRuntime().AddShutdownHook(runFunc(func() { ran = true }))
	RunHooks()
	if !ran {
		t.Fatal("runnable hook did not run")
	}
}

type runFunc func()

func (f runFunc) Run() { f() }

// helper runs this test binary as a subprocess that executes the named
// scenario of TestHelperProcess and returns its stdout and exit code.
func helper(t *testing.T, scenario string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperProcess")
	cmd.Env = append(os.Environ(), "SHUTDOWN_HELPER="+scenario)
	out, err := cmd.Output()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func TestExitRunsHooks(t *testing.T) {
	out, code := helper(t, "exit")
	if out != "hook\n" || code != 3 {
		t.Fatalf("exit: output %q status %d, want %q status 3", out, code, "hook\n")
	}
}

func TestExitFromHookTerminates(t *testing.T) {
	out, code := helper(t, "exit-from-hook")
	if out != "hook\n" || code != 4 {
		t.Fatalf("exit from hook: output %q status %d, want %q status 4",
			out, code, "hook\n")
	}
}

func TestHaltSkipsHooks(t *testing.T) {
	out, code := helper(t, "halt")
	if out != "" || code != 5 {
		t.Fatalf("halt: output %q status %d, want no output, status 5", out, code)
	}
}

func TestHelperProcess(t *testing.T) {
	scenario := os.Getenv("SHUTDOWN_HELPER")
	if scenario == "" {
		return
	}
	rt := GetRuntime()
	say := func(s string) lang.IFn {
		return lang.FnFunc(func(args ...any) any {
			os.Stdout.WriteString(s + "\n")
			return nil
		})
	}
	switch scenario {
	case "exit":
		rt.AddShutdownHook(say("hook"))
		rt.Exit(int64(3))
	case "exit-from-hook":
		rt.AddShutdownHook(say("skipped"))
		rt.AddShutdownHook(lang.FnFunc(func(args ...any) any {
			os.Stdout.WriteString("hook\n")
			rt.Exit(4)
			return nil
		}))
		rt.Exit(0)
	case "halt":
		rt.AddShutdownHook(say("hook"))
		rt.Halt(5)
	}
	helperScenario(scenario, rt)
	os.Stdout.WriteString("helper fell through\n")
	os.Exit(99)
}
