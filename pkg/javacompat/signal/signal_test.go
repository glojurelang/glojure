package signal

import (
	"testing"

	"github.com/glojurelang/glojure/pkg/lang"
	"github.com/glojurelang/glojure/pkg/pkgmap"
)

func TestNewSignalNames(t *testing.T) {
	for _, name := range []any{"TERM", "term", "SIGTERM", lang.NewKeyword("term")} {
		s := NewSignal(name)
		if s.GetName() != "TERM" || s.GetNumber() != 15 {
			t.Fatalf("NewSignal(%v) = %s/%d, want TERM/15", name, s.GetName(), s.GetNumber())
		}
	}
	if s := NewSignal("INT"); s.String() != "SIGINT" || !s.Equals(NewSignal("int")) {
		t.Fatalf("SIGINT printed as %q or does not equal itself", s.String())
	}
}

func TestUnknownSignalPanics(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("unknown signal did not panic")
		}
		if err, ok := r.(error); !ok || err.Error() != "Unknown signal: BOGUS" {
			t.Fatalf("panic = %v, want Unknown signal: BOGUS", r)
		}
	}()
	NewSignal("BOGUS")
}

func TestHostRegistration(t *testing.T) {
	class, ok := pkgmap.Get("sun.misc.Signal")
	if !ok {
		t.Fatal("sun.misc.Signal is not a host class")
	}
	sig := lang.NewHostInstance(class, "HUP").(*Signal)
	if sig.GetName() != "HUP" {
		t.Fatalf("(sun.misc.Signal. \"HUP\") = %v", sig)
	}
	for _, member := range []string{"handle", "raise"} {
		if _, ok := pkgmap.LookupHostMember("sun.misc.Signal", member); !ok {
			t.Fatalf("sun.misc.Signal/%s is not registered", member)
		}
	}
	dfl, ok := pkgmap.LookupHostMember("sun.misc.SignalHandler", "SIG_DFL")
	if !ok || dfl != SigDfl {
		t.Fatal("sun.misc.SignalHandler/SIG_DFL is not registered")
	}
	ign, ok := pkgmap.LookupHostMember("SignalHandler", "SIG_IGN")
	if !ok || ign != SigIgn {
		t.Fatal("SignalHandler/SIG_IGN is not registered")
	}
}
