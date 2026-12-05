package app

import (
	"runtime"
	"slices"
	"strings"
)

// stillRunning is the stack of every other goroutine inside the app, the upload loop or the price loop,
// or started by one of them: "" when none is. A test's own frames do not count.
func stillRunning() string {
	buf := make([]byte, 1<<20)
	return leftRunning(string(buf[:runtime.Stack(buf, true)]))
}

// leftRunning is stillRunning over a dump of every goroutine's stack, the caller's first.
func leftRunning(dump string) string {
	var left []string
	for i, g := range strings.Split(dump, "\n\n") {
		if i > 0 && !exiting(g) && slices.ContainsFunc(strings.Split(g, "\n"), inTheCompanion) { // 0 is the caller's own
			left = append(left, g)
		}
	}
	return strings.Join(left, "\n\n")
}

// exiting says the goroutine g is on its way out: its top frame is the runtime ending it, with nothing of its own
// left to run (a goroutine that has just closed the channel a test waits on is caught like this).
func exiting(g string) bool {
	lines := strings.Split(g, "\n")
	return len(lines) > 1 && strings.HasPrefix(lines[1], "runtime.goexit")
}

func inTheCompanion(frame string) bool {
	if strings.Contains(frame, "companion/internal/app.Test") {
		return false
	}
	for _, pkg := range []string{"companion/internal/app.", "companion/internal/addondata.", "companion/internal/upload/core."} {
		if strings.Contains(frame, pkg) {
			return true
		}
	}
	return false
}
