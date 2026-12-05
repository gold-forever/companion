package app

import (
	"strings"
	"testing"
)

// A goroutine caught on its way out counts as gone: CI caught waitForOwned's own goroutine at goexit, just after it
// closed its channel, and failed a test whose companion had stopped cleanly (run 47527315063, 2026-12-05).
func TestAGoroutineOnItsWayOutIsNotStillRunning(t *testing.T) {
	exiting := `goroutine 202 [runnable]:
runtime.goexit1()
	/opt/hostedtoolcache/go/1.27.4/x64/src/runtime/proc.go:4490 +0xe6
runtime.goexit({})
	/opt/hostedtoolcache/go/1.27.4/x64/src/runtime/asm_amd64.s:1265 +0x6
created by github.com/gold-forever/companion/internal/app.waitForOwned in goroutine 215
	/home/runner/work/companion/companion/internal/app/app_test.go:282 +0x105`
	waiting := `goroutine 77 [chan receive]:
github.com/gold-forever/companion/internal/app.(*App).link(0xc000123456)
	/home/runner/work/companion/companion/internal/app/link.go:40 +0x55
created by github.com/gold-forever/companion/internal/app.(*App).StartDeviceLink in goroutine 12
	/home/runner/work/companion/companion/internal/app/link.go:20 +0x99`
	caller := "goroutine 1 [running]:\nmain.main()"
	if left := leftRunning(strings.Join([]string{caller, exiting}, "\n\n")); left != "" {
		t.Errorf("an exiting goroutine counted as running:\n%s", left)
	}
	if left := leftRunning(strings.Join([]string{caller, waiting, exiting}, "\n\n")); left != waiting {
		t.Errorf("want only the waiting goroutine, got:\n%s", left)
	}
}
