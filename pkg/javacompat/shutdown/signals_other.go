//go:build !unix && !windows

package shutdown

import "os"

// Platforms without POSIX signals (js, wasip1) deliver nothing; the
// terminator still registers so the API behaves uniformly.
var terminationSignals = []os.Signal{os.Interrupt}

func signalNumber(sig os.Signal) int { return 2 }
