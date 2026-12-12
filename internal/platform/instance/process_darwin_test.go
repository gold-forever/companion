package instance

import "testing"

// procargs builds what kern.procargs2 answers: argc, then the path the process was started from,
// then its padding and arguments.
func procargs(argc byte, exe string) []byte {
	return append(append([]byte{argc, 0, 0, 0}, exe...), "\x00\x00\x00/Applications/x\x00--autostart\x00"...)
}

func TestTheStartedPathIsReadFromTheProcessArguments(t *testing.T) {
	app := "/Applications/Gold Forever Companion.app/Contents/MacOS/gold-forever-companion"
	if got, ok := startedFrom(procargs(2, app)); !ok || got != app {
		t.Errorf("startedFrom = %q, %v; want %q", got, ok, app)
	}
}

func TestAnswersTooShortToHoldAPathNameNoProgram(t *testing.T) {
	for _, buf := range [][]byte{nil, {1, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0, '/', 'b'}} {
		if got, ok := startedFrom(buf); ok {
			t.Errorf("startedFrom(%q) = %q: a truncated answer names no program", buf, got)
		}
	}
}
