//go:build linux || darwin

package instance

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// standIn, set in a sleeper's environment, makes this test binary wait to be stopped instead of testing.
const standIn = "INSTANCE_TEST_STAND_IN"

func TestMain(m *testing.M) {
	if os.Getenv(standIn) != "" {
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// sleeper starts a program named as the companion is, which runs until stopped: a copy of this test
// binary, since macOS kills a renamed copy of its own /bin/sleep.
func sleeper(t *testing.T) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "gold-forever-companion")
	if err := os.WriteFile(exe, data, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), standIn+"=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return cmd
}

func TestACopysProcessRunsUntilItHasExited(t *testing.T) {
	cmd := sleeper(t)
	info := Info{PID: cmd.Process.Pid}
	if !Running(info) {
		t.Fatal("a running companion process was not seen")
	}
	cmd.Process.Kill()
	cmd.Wait()
	if Running(info) {
		t.Error("an exited process was taken for running")
	}
}

// After a crash the PID may be another program's: only a process named as the companion counts.
func TestAProcessNotNamedAsTheCompanionIsNotACopy(t *testing.T) {
	if Running(Info{PID: os.Getpid()}) {
		t.Error("the test binary was taken for a companion")
	}
	if Running(Info{}) {
		t.Error("a file without a PID names no process")
	}
}

func TestClosingACopyStopsItsProcess(t *testing.T) {
	cmd := sleeper(t)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	if err := Close(Info{PID: cmd.Process.Pid}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("the copy still runs after Close")
	}
}

func TestClosingRefusesAProcessThatIsNotACopy(t *testing.T) {
	if err := Close(Info{PID: os.Getpid()}); err == nil {
		t.Error("Close would stop a process not named as the companion")
	}
}
