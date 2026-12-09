package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A self-update replaces only the app's binary, which breaks the seal codesign put around the app;
// Resign seals it again under the identifier its Info.plist names.
func TestResignSealsAnAppWhoseBinaryAnUpdateReplaced(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("codesign is macOS's")
	}
	app := filepath.Join(t.TempDir(), appName+".app")
	exe := filepath.Join(app, "Contents", "MacOS", fileName)
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>`+agentID+`</string>
<key>CFBundleExecutable</key><string>`+fileName+`</string>
<key>CFBundlePackageType</key><string>APPL</string>
</dict></plist>`), 0o644)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copyTo := func() {
		data, _ := os.ReadFile(binary)
		if err := os.WriteFile(exe, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	copyTo()
	if out, err := exec.Command("codesign", "--force", "--sign", "-", app).CombinedOutput(); err != nil {
		t.Fatalf("signing the app: %v\n%s", err, out)
	}
	copyTo()
	if exec.Command("codesign", "--verify", "--deep", "--strict", app).Run() == nil {
		t.Fatal("the app still verifies with its binary replaced: the fixture does not break the seal")
	}

	if err := Resign(exe); err != nil {
		t.Fatal(err)
	}

	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", app).CombinedOutput(); err != nil {
		t.Errorf("the re-signed app does not verify: %v\n%s", err, out)
	}
	out, _ := exec.Command("codesign", "-d", "--verbose=2", app).CombinedOutput()
	if !strings.Contains(string(out), "\nIdentifier="+agentID+"\n") || !strings.Contains(string(out), "\nInfo.plist entries=") {
		t.Errorf("the app is signed as:\n%s", out)
	}
}

// A binary run outside an app has no seal to keep: Resign leaves it alone.
func TestResignLeavesABinaryOutsideAnAppAlone(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "MacOS", fileName)
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("not a program"), 0o755)

	if err := Resign(exe); err != nil {
		t.Errorf("err = %v", err)
	}
}
