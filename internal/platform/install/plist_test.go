package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Info.plist every release's .dmg has carried since v0.1.0, as the Makefile's macos target writes it.
const releasedPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Gold Forever Companion</string>
<key>CFBundleIdentifier</key><string>app.gold-forever.companion</string>
<key>CFBundleExecutable</key><string>gold-forever-companion</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>1.0.1</string>
<key>CFBundleVersion</key><string>1.0.1</string>
<key>LSMinimumSystemVersion</key><string>11.0</string>
<key>LSUIElement</key><true/>
</dict></plist>
`

func appWithPlist(t *testing.T, plist string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), appName+".app", "Contents", "MacOS", fileName)
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(filepath.Join(exe, "..", "..", "Info.plist"), []byte(plist), 0o644)
	return exe
}

// An update brings the app's Info.plist to the new release's version, as the .dmg's would have it, and
// leaves every other entry as the installer wrote it.
func TestVersionedInfoGivesTheAppsPlistTheNewVersion(t *testing.T) {
	exe := appWithPlist(t, releasedPlist)

	path, plist, err := VersionedInfo(exe, "v1.1.0-rc.2")

	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(filepath.Dir(filepath.Dir(exe)), "Info.plist"); path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
	want := strings.ReplaceAll(releasedPlist, "<string>1.0.1</string>", "<string>1.1.0-rc.2</string>")
	if string(plist) != want {
		t.Errorf("plist =\n%s\nwant\n%s", plist, want)
	}
}

// An Info.plist without the version keys gets them.
func TestVersionedInfoAddsMissingVersions(t *testing.T) {
	exe := appWithPlist(t, `<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>gold-forever-companion</string>
</dict></plist>`)

	_, plist, err := VersionedInfo(exe, "v1.1.0")

	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"CFBundleShortVersionString", "CFBundleVersion"} {
		if !strings.Contains(string(plist), "<key>"+key+"</key><string>1.1.0</string>") {
			t.Errorf("%s missing:\n%s", key, plist)
		}
	}
	if !strings.HasSuffix(string(plist), "</dict></plist>") {
		t.Errorf("not closed:\n%s", plist)
	}
}

// A file that is no XML property list is not rewritten: the update stops before it changes anything.
func TestVersionedInfoRefusesAPlistItCannotRead(t *testing.T) {
	exe := appWithPlist(t, "bplist00 binary")

	if _, _, err := VersionedInfo(exe, "v1.1.0"); err == nil {
		t.Error("rewrote a plist it cannot read")
	}
}

// A binary outside an app has no Info.plist to bring along.
func TestVersionedInfoLeavesABinaryOutsideAnAppAlone(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "bin", fileName)

	path, plist, err := VersionedInfo(exe, "v1.1.0")

	if path != "" || plist != nil || err != nil {
		t.Errorf("got %q, %q, %v", path, plist, err)
	}
}
