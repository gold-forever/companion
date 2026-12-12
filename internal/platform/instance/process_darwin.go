package instance

import (
	"bytes"
	"syscall"

	"golang.org/x/sys/unix"
)

// isCompanion says whether pid runs a binary named as the companion, replaced since or not: the path
// a process was started from stays in its arguments after a self-update replaces the file. Only this
// user's processes answer; tests replace it.
var isCompanion = func(pid int) bool {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return false
	}
	exe, ok := startedFrom(buf)
	return ok && companionName(exe)
}

// startedFrom reads the path a process was started from out of kern.procargs2's answer: its argument
// count (4 bytes), then that path, ended by a NUL.
func startedFrom(buf []byte) (string, bool) {
	const argc = 4
	if len(buf) <= argc {
		return "", false
	}
	path, _, ok := bytes.Cut(buf[argc:], []byte{0})
	return string(path), ok && len(path) > 0
}

// stop interrupts pid, which every release takes as Quit: its upload finishes first.
func stop(pid int) error { return syscall.Kill(pid, syscall.SIGINT) }
