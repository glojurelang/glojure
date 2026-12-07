package pkgmap

import "testing"

func TestHostMemberResolvesLateAndKeepsValue(t *testing.T) {
	member := NewHostMember("pkgmap_test_host", "Late")
	if _, ok := member.Lookup(); ok {
		t.Fatal("unregistered host member resolved")
	}

	Set("pkgmap_test_host.Late", 1)
	if got, ok := member.Lookup(); !ok || got != 1 {
		t.Fatalf("Lookup() = %v, %v, want 1, true", got, ok)
	}

	// A resolved call site keeps its value.
	Set("pkgmap_test_host.Late", 2)
	if got, ok := member.Lookup(); !ok || got != 1 {
		t.Fatalf("Lookup() after rebinding = %v, %v, want 1, true", got, ok)
	}
}
