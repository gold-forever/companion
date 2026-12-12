package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gold-forever/companion/internal/platform/install"
	"github.com/gold-forever/companion/internal/platform/instance"
	"github.com/gold-forever/companion/internal/platform/signing"
	"github.com/gold-forever/companion/internal/server"
)

const (
	newerTag  = "https://github.com/gold-forever/companion/releases/tag/v0.2.0"
	downloads = "https://github.com/gold-forever/companion/releases/download/v0.2.0/"
	linuxFile = "gold-forever-companion-linux-amd64"
)

// github serves a release's files from files, by their address, and counts what it was asked.
type github struct {
	files map[string]string
	asked []string
}

func (g *github) RoundTrip(r *http.Request) (*http.Response, error) {
	g.asked = append(g.asked, r.URL.String())
	body, ok := g.files[r.URL.String()]
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// The test's signing key, which stands in for the owner's.
var testPublic, testPrivate, _ = ed25519.GenerateKey(rand.Reader)

// releasing makes c find release v0.2.0 at its GitHub page, with files at its downloads and its
// SHA256SUMS signed with the test's key, which c trusts, and records what c runs instead of running it.
func releasing(t *testing.T, c *App, files map[string]string) (*github, *[]string) {
	t.Helper()
	(&fakeServer{latest: func() (server.Release, error) {
		return server.Release{Version: "v0.2.0", URL: newerTag}, nil
	}}).connects(c)
	g := &github{files: map[string]string{}}
	for name, body := range files {
		g.files[downloads+name] = body
	}
	if sums, ok := files[checksums]; ok {
		g.files[downloads+signatures] = string(signing.Sign(testPrivate, "v0.2.0", []byte(sums)))
	}
	c.signingKey = testPublic
	c.releases = &http.Client{Transport: g}
	c.releaseFile = linuxFile
	var ran []string
	c.runInstaller = func(path string) error { ran = append(ran, path); return nil }
	return g, &ran
}

func TestUpToDateShowsTheLatestReleaseAndNothingToInstall(t *testing.T) {
	c, _ := fixture(t)
	(&fakeServer{latest: func() (server.Release, error) {
		return server.Release{Version: "v0.1.0", URL: "https://github.com/gold-forever/companion/releases/tag/v0.1.0"}, nil
	}}).connects(c)

	if err := c.CheckForUpdate(t.Context()); err != nil {
		t.Fatal(err)
	}

	u := c.State().Update
	if u.Latest != "v0.1.0" || u.Newer || u.Error != "" {
		t.Errorf("up to date: %+v", u)
	}
	if c.UpdateVersion() != "" {
		t.Error("the tray offers Update now while up to date")
	}
}

func TestANewerReleaseIsDownloadedCheckedAndRun(t *testing.T) {
	c, _ := fixture(t)
	companion := "the new companion"
	_, ran := releasing(t, c, map[string]string{
		linuxFile:    companion,
		"SHA256SUMS": sum("other") + "  GoldForever-Companion.exe\n" + sum(companion) + "  " + linuxFile + "\n",
	})
	if err := c.CheckForUpdate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if u := c.State().Update; !u.Newer || !u.CanInstall || u.Latest != "v0.2.0" || u.URL != newerTag {
		t.Fatalf("a newer release: %+v", u)
	}

	if err := c.Update(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(*ran) != 1 {
		t.Fatalf("ran %v", *ran)
	}
	if got, _ := os.ReadFile((*ran)[0]); string(got) != companion {
		t.Errorf("ran %q", got)
	}
	if info, _ := os.Stat((*ran)[0]); info.Mode().Perm()&0o100 == 0 {
		t.Error("the download is not executable")
	}
}

func TestADownloadThatDoesNotMatchItsChecksumIsNeverRun(t *testing.T) {
	c, _ := fixture(t)
	_, ran := releasing(t, c, map[string]string{
		linuxFile:    "something else",
		"SHA256SUMS": sum("the new companion") + "  " + linuxFile + "\n",
	})
	c.CheckForUpdate(t.Context())

	err := c.Update(t.Context())

	if !errors.Is(err, ErrChecksum) {
		t.Errorf("err = %v", err)
	}
	if len(*ran) != 0 {
		t.Errorf("ran %v", *ran)
	}
	if _, err := os.Stat(c.downloadPath()); !os.IsNotExist(err) {
		t.Error("the download that did not match is kept")
	}
	if u := c.State().Update; !strings.Contains(u.Error, "checksum") || u.URL != newerTag {
		t.Errorf("the page must say so and link the release: %+v", u)
	}
}

func TestAReleaseThatListsNoChecksumForThisSystemIsNotDownloaded(t *testing.T) {
	c, _ := fixture(t)
	g, ran := releasing(t, c, map[string]string{linuxFile: "the new companion", "SHA256SUMS": sum("x") + "  GoldForever-Companion.exe\n"})
	c.CheckForUpdate(t.Context())

	if err := c.Update(t.Context()); !errors.Is(err, ErrChecksum) {
		t.Errorf("err = %v", err)
	}
	if len(*ran) != 0 || len(g.asked) != 2 {
		t.Errorf("asked %v, ran %v", g.asked, *ran)
	}
}

func TestAFailedDownloadSaysSoAndLinksTheRelease(t *testing.T) {
	c, _ := fixture(t)
	_, ran := releasing(t, c, map[string]string{"SHA256SUMS": sum("x") + "  " + linuxFile + "\n"})
	c.CheckForUpdate(t.Context())

	if err := c.Update(t.Context()); err == nil {
		t.Fatal("a download answered 404")
	}
	if u := c.State().Update; u.Error == "" || u.URL != newerTag || len(*ran) != 0 {
		t.Errorf("%+v, ran %v", u, *ran)
	}
}

func TestAFailedCheckSaysSo(t *testing.T) {
	c, _ := fixture(t)
	(&fakeServer{latest: func() (server.Release, error) { return server.Release{}, errors.New("no network") }}).connects(c)

	if err := c.CheckForUpdate(t.Context()); err == nil {
		t.Fatal("the check failed")
	}

	if u := c.State().Update; !strings.Contains(u.Error, "no network") {
		t.Errorf("%+v", u)
	}
}

// Only a release on the companion's GitHub page has files to download; a page of the site, a system no
// release has a file for, or a build that carries no signing key has the player download it themselves.
func TestUpdateInstallsOnlyAGitHubReleaseWhereTheCompanionInstallsItself(t *testing.T) {
	for name, edit := range map[string]func(c *App){
		"a page of the site": func(c *App) {
			(&fakeServer{latest: func() (server.Release, error) {
				return server.Release{Version: "v0.2.0", URL: "https://gold-forever.example/companion"}, nil
			}}).connects(c)
		},
		"a system without a release file": func(c *App) { c.releaseFile = "" },
		"a build with no signing key":     func(c *App) { c.signingKey = nil },
		"a Mac app run from its disk image": func(c *App) {
			c.layout = install.For(install.Env{GOOS: "darwin", Home: t.TempDir()})
			c.releaseFile, c.running = macFile, "/Volumes/Gold Forever Companion/Gold Forever Companion.app/Contents/MacOS/gold-forever-companion"
		},
	} {
		c, _ := fixture(t)
		g, ran := releasing(t, c, map[string]string{linuxFile: "x", "SHA256SUMS": sum("x") + "  " + linuxFile + "\n"})
		edit(c)
		c.CheckForUpdate(t.Context())

		if u, n := c.State().Update, c.State().Notice; !u.Newer || u.CanInstall || n == nil || n.URL != u.URL {
			t.Errorf("%s: %+v, notice %+v", name, u, n)
		}
		if err := c.Update(t.Context()); err == nil || len(g.asked) != 0 || len(*ran) != 0 {
			t.Errorf("%s: err %v, asked %v, ran %v", name, err, g.asked, *ran)
		}
	}
}

func TestUpdateWithNothingNewerInstallsNothing(t *testing.T) {
	c, _ := fixture(t)
	g, ran := releasing(t, c, nil)

	if err := c.Update(t.Context()); err == nil || len(g.asked) != 0 || len(*ran) != 0 {
		t.Errorf("before any check: err %v, asked %v, ran %v", err, g.asked, *ran)
	}
}

func TestEachSystemUpdatesFromItsOwnReleaseFile(t *testing.T) {
	for system, file := range map[[2]string]string{
		{"windows", "amd64"}: "GoldForever-Companion.exe",
		{"windows", "arm64"}: "GoldForever-Companion-arm64.exe",
		{"linux", "amd64"}:   "gold-forever-companion-linux-amd64",
		{"linux", "arm64"}:   "gold-forever-companion-linux-arm64",
		{"darwin", "arm64"}:  "gold-forever-companion-macos-universal",
		{"darwin", "amd64"}:  "gold-forever-companion-macos-universal",
		{"linux", "386"}:     "",
	} {
		if got := releaseFile(system[0], system[1]); got != file {
			t.Errorf("%v: %q", system, got)
		}
	}
}

// The tray's Update now does what Settings' Update does; where it cannot, or when it fails, it opens a
// page that says why.
func TestUpdateNowInstallsOrOpensThePageThatSaysWhy(t *testing.T) {
	c, _ := fixture(t)
	companion := "the new companion"
	_, ran := releasing(t, c, map[string]string{linuxFile: companion, "SHA256SUMS": sum(companion) + "  " + linuxFile + "\n"})
	var opened []string
	c.openURL = func(url string) { opened = append(opened, url) }
	c.pageURL = "http://127.0.0.1:1/?s=secret"
	if c.UpdateVersion() != "" {
		t.Error("Update now before any check")
	}
	c.CheckForUpdate(t.Context())
	if c.UpdateVersion() != "v0.2.0" {
		t.Fatalf("Update now names %q", c.UpdateVersion())
	}

	c.UpdateNow()
	waitForOwned(t, c)
	if len(*ran) != 1 || len(opened) != 0 {
		t.Errorf("installable: ran %v, opened %v", *ran, opened)
	}

	c, _ = fixture(t)
	_, ran = releasing(t, c, map[string]string{linuxFile: "tampered", "SHA256SUMS": sum(companion) + "  " + linuxFile + "\n"})
	opened = nil
	c.openURL = func(url string) { opened = append(opened, url) }
	c.pageURL = "http://127.0.0.1:1/?s=secret"
	c.CheckForUpdate(t.Context())
	c.UpdateNow()
	waitForOwned(t, c)
	if len(*ran) != 0 || len(opened) != 1 || opened[0] != c.pageURL {
		t.Errorf("failed: ran %v, opened %v", *ran, opened)
	}

	c, _ = fixture(t)
	releasing(t, c, nil)
	c.releaseFile = ""
	opened = nil
	c.openURL = func(url string) { opened = append(opened, url) }
	c.CheckForUpdate(t.Context())
	c.UpdateNow()
	waitForOwned(t, c)
	if len(opened) != 1 || opened[0] != newerTag {
		t.Errorf("not installable here: opened %v", opened)
	}
}

// The banner on top of the page shows while a newer release is known, and not while up to date.
func TestTheBannerShowsWhileANewerReleaseIsKnownAndNotWhileUpToDate(t *testing.T) {
	c, _ := fixture(t)
	latest := "v0.2.0"
	(&fakeServer{latest: func() (server.Release, error) {
		return server.Release{Version: latest, URL: releaseTag + latest}, nil
	}}).connects(c)
	if n := c.State().Notice; n != nil {
		t.Errorf("a banner before any check: %+v", n)
	}

	c.CheckForUpdate(t.Context())
	if n := c.State().Notice; n == nil || n.Version != "v0.2.0" || n.URL != newerTag {
		t.Errorf("a newer release: %+v", n)
	}

	latest = "v0.1.0" // the newer release was withdrawn
	c.CheckForUpdate(t.Context())
	if n := c.State().Notice; n != nil {
		t.Errorf("a banner while up to date: %+v", n)
	}
}

// An update asked for from the page leaves the page's port and secret for the new copy, which carries
// on in the same tab; the tray's leaves none, and neither does an update that fails.
func TestAnUpdateFromThePageHandsItsTabToTheNewCopy(t *testing.T) {
	companion := "the new companion"
	files := map[string]string{linuxFile: companion, "SHA256SUMS": sum(companion) + "  " + linuxFile + "\n"}
	tab := instance.Info{Port: 50123, Secret: "0123456789abcdef"}

	c, _ := fixture(t)
	_, ran := releasing(t, c, files)
	c.tab = tab
	var handed instance.Info
	c.runInstaller = func(path string) error {
		*ran = append(*ran, path)
		handed, _ = takeTab(c.dataDir, time.Now())
		return nil
	}
	c.CheckForUpdate(t.Context())
	if err := c.Update(t.Context()); err != nil {
		t.Fatal(err)
	}
	if handed.Port != tab.Port || handed.Secret != tab.Secret {
		t.Errorf("from the page, the new copy finds %+v", handed)
	}

	c, _ = fixture(t)
	releasing(t, c, files)
	c.tab = tab
	c.CheckForUpdate(t.Context())
	c.UpdateNow()
	waitForOwned(t, c)
	if got, ok := takeTab(c.dataDir, time.Now()); ok {
		t.Errorf("from the tray, the new copy finds %+v", got)
	}

	c, _ = fixture(t)
	releasing(t, c, map[string]string{linuxFile: "tampered", "SHA256SUMS": sum(companion) + "  " + linuxFile + "\n"})
	c.tab = tab
	c.CheckForUpdate(t.Context())
	c.Update(t.Context())
	if got, ok := takeTab(c.dataDir, time.Now()); ok {
		t.Errorf("after a failed download, a new copy finds %+v", got)
	}

	c, _ = fixture(t)
	releasing(t, c, files)
	c.tab = tab
	c.runInstaller = func(string) error { return errors.New("not started") }
	c.CheckForUpdate(t.Context())
	c.Update(t.Context())
	if got, ok := takeTab(c.dataDir, time.Now()); ok {
		t.Errorf("after the new copy failed to start, a later one finds %+v", got)
	}
}

// A tab left more than a few minutes ago is no longer waiting: a later start opens its own.
func TestATabLeftLongAgoIsNotTakenOver(t *testing.T) {
	dir := t.TempDir()
	if err := keepTab(dir, instance.Info{Port: 50123, Secret: "s"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := takeTab(dir, time.Now().Add(tabWaits+time.Second)); ok {
		t.Error("a stale tab was taken over")
	}
	if _, ok := takeTab(dir, time.Now()); ok {
		t.Error("a tab was taken over twice")
	}
}

// An answer the same as the last one still says when it came, so the page shows that it checked.
func TestEveryCheckSaysWhenItChecked(t *testing.T) {
	c, _ := fixture(t)
	answer := func() (server.Release, error) { return server.Release{Version: "v0.1.0", URL: newerTag}, nil }
	(&fakeServer{latest: func() (server.Release, error) { return answer() }}).connects(c)
	first := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return first }
	if err := c.CheckForUpdate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if u := c.State().Update; u.Checked == nil || !u.Checked.Equal(first) {
		t.Errorf("checked at %v, want %v", u.Checked, first)
	}

	second := first.Add(time.Minute)
	c.now = func() time.Time { return second }
	answer = func() (server.Release, error) { return server.Release{}, errors.New("no network") }
	_ = c.CheckForUpdate(t.Context())
	if u := c.State().Update; u.Checked == nil || !u.Checked.Equal(second) {
		t.Errorf("a failed check: checked at %v, want %v", u.Checked, second)
	}
}

// A release the owner's key has not signed is never installed, however good its checksums: the page
// says why and links the release, and the banner stays.
func TestAnUnsignedOrBadlySignedReleaseIsNeverInstalled(t *testing.T) {
	companion := "the new companion"
	sums := sum(companion) + "  " + linuxFile + "\n"
	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	for name, sig := range map[string]*string{
		"no signature":                nil,
		"signed by another key":       ptr(string(signing.Sign(otherKey, "v0.2.0", []byte(sums)))),
		"signed as another version":   ptr(string(signing.Sign(testPrivate, "v0.1.9", []byte(sums)))),
		"signed for other checksums":  ptr(string(signing.Sign(testPrivate, "v0.2.0", []byte(sum("x")+"  "+linuxFile+"\n")))),
		"a signature that is not one": ptr("gold-forever-companion v0.2.0\nnot base64\n"),
	} {
		c, _ := fixture(t)
		g, ran := releasing(t, c, map[string]string{linuxFile: companion, checksums: sums})
		delete(g.files, downloads+signatures)
		if sig != nil {
			g.files[downloads+signatures] = *sig
		}
		c.CheckForUpdate(t.Context())

		err := c.Update(t.Context())

		if !errors.Is(err, signing.ErrSignature) || len(*ran) != 0 {
			t.Errorf("%s: err %v, ran %v", name, err, *ran)
		}
		if slices.Contains(g.asked, downloads+linuxFile) {
			t.Errorf("%s: downloaded the companion before its signature was good", name)
		}
		u, n := c.State().Update, c.State().Notice
		if !strings.Contains(u.Error, "signed") || u.URL != newerTag || u.Installing || n == nil || n.URL != newerTag {
			t.Errorf("%s: the page must say so and link the release: %+v, notice %+v", name, u, n)
		}
	}
}

func ptr(s string) *string { return &s }

const macFile = "gold-forever-companion-macos-universal"

// macApp is a .app in a folder of its own as the v1.0.1 .dmg installed it, Info.plist and all, and its
// binary's path.
func macApp(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "Applications", "Gold Forever Companion.app", "Contents", "MacOS", "gold-forever-companion")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("the running companion"), 0o755)
	os.WriteFile(infoPlist(exe), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Gold Forever Companion</string>
<key>CFBundleExecutable</key><string>gold-forever-companion</string>
<key>CFBundleShortVersionString</key><string>1.0.1</string>
<key>CFBundleVersion</key><string>1.0.1</string>
</dict></plist>
`), 0o644)
	return exe
}

func infoPlist(exe string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(exe)), "Info.plist")
}

// On a Mac the .app stays where the player put it: its binary is replaced in place, the app re-signed
// so its seal holds again, and started, and the new copy stops this one and takes over its tab.
func TestOnAMacTheAppsBinaryIsReplacedAndRestarted(t *testing.T) {
	c, _ := fixture(t)
	companion := "the new universal companion"
	releasing(t, c, map[string]string{macFile: companion, checksums: sum(companion) + "  " + macFile + "\n"})
	app := macApp(t)
	c.layout = install.For(install.Env{GOOS: "darwin", Home: t.TempDir()})
	c.releaseFile, c.running = macFile, app
	c.tab = instance.Info{Port: 50123, Secret: "0123456789abcdef"}
	var restarted, resigned []string
	var handed instance.Info
	c.resign = func(exe string) error {
		if got, _ := os.ReadFile(exe); string(got) != companion {
			t.Errorf("re-signed before the new binary was in place: %q", got)
		}
		if plist, _ := os.ReadFile(infoPlist(exe)); !strings.Contains(string(plist), "<string>0.2.0</string>") {
			t.Errorf("re-signed before the new version was in Info.plist:\n%s", plist)
		}
		resigned = append(resigned, exe)
		return nil
	}
	c.restart = func(exe string) error {
		if len(resigned) == 0 {
			t.Error("restarted before the app was re-signed")
		}
		restarted = append(restarted, exe)
		handed, _ = takeTab(c.dataDir, time.Now())
		return nil
	}
	c.CheckForUpdate(t.Context())
	if u := c.State().Update; !u.CanInstall {
		t.Fatalf("a Mac app in Applications: %+v", u)
	}

	if err := c.Update(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(app); string(got) != companion {
		t.Errorf("the app's binary is %q", got)
	}
	if info, _ := os.Stat(app); info.Mode().Perm()&0o100 == 0 {
		t.Error("the new binary is not executable")
	}
	if len(resigned) != 1 || resigned[0] != app {
		t.Errorf("re-signed %v", resigned)
	}
	if len(restarted) != 1 || restarted[0] != app || handed.Port != 50123 {
		t.Errorf("restarted %v, handed %+v", restarted, handed)
	}
	if entries, _ := os.ReadDir(filepath.Dir(app)); len(entries) != 1 {
		t.Errorf("left beside the binary: %v", entries)
	}
	plist, _ := os.ReadFile(infoPlist(app))
	for _, key := range []string{"CFBundleShortVersionString", "CFBundleVersion"} {
		if !strings.Contains(string(plist), "<key>"+key+"</key><string>0.2.0</string>") {
			t.Errorf("Finder would show %s from:\n%s", key, plist)
		}
	}
	if entries, _ := os.ReadDir(filepath.Dir(infoPlist(app))); len(entries) != 2 {
		t.Errorf("left beside Info.plist: %v", entries)
	}
}

// A Mac app whose new binary fails its checks, or whose release is not signed, keeps its own binary and
// its own Info.plist.
func TestOnAMacABadDownloadLeavesTheAppAlone(t *testing.T) {
	for name, want := range map[string]error{"tampered": ErrChecksum, "unsigned": signing.ErrSignature} {
		c, _ := fixture(t)
		g, _ := releasing(t, c, map[string]string{macFile: "tampered", checksums: sum("the new one") + "  " + macFile + "\n"})
		if name == "unsigned" {
			g.files[downloads+macFile] = "the new one"
			delete(g.files, downloads+signatures)
		}
		app := macApp(t)
		plist, _ := os.ReadFile(infoPlist(app))
		c.layout = install.For(install.Env{GOOS: "darwin", Home: t.TempDir()})
		c.releaseFile, c.running = macFile, app
		c.restart = func(string) error { t.Error("restarted"); return nil }
		c.resign = func(string) error { t.Error("re-signed"); return nil }
		c.CheckForUpdate(t.Context())

		if err := c.Update(t.Context()); !errors.Is(err, want) {
			t.Errorf("%s: err = %v", name, err)
		}
		if got, _ := os.ReadFile(app); string(got) != "the running companion" {
			t.Errorf("%s: the app's binary is %q", name, got)
		}
		if got, _ := os.ReadFile(infoPlist(app)); string(got) != string(plist) {
			t.Errorf("%s: Info.plist is\n%s", name, got)
		}
		if entries, _ := os.ReadDir(filepath.Dir(infoPlist(app))); len(entries) != 2 {
			t.Errorf("%s: left in the app: %v", name, entries)
		}
	}
}

// An update that cannot write the app's new Info.plist moves nothing in: the app keeps its binary and
// its version, with nothing half-written left in it.
func TestOnAMacAFailedWriteLeavesTheAppWhole(t *testing.T) {
	c, _ := fixture(t)
	companion := "the new universal companion"
	releasing(t, c, map[string]string{macFile: companion, checksums: sum(companion) + "  " + macFile + "\n"})
	app := macApp(t)
	plist, _ := os.ReadFile(infoPlist(app))
	os.Mkdir(infoPlist(app)+".new", 0o755)
	os.WriteFile(filepath.Join(infoPlist(app)+".new", "in the way"), nil, 0o644)
	c.layout = install.For(install.Env{GOOS: "darwin", Home: t.TempDir()})
	c.releaseFile, c.running = macFile, app
	c.restart = func(string) error { t.Error("restarted"); return nil }
	c.resign = func(string) error { t.Error("re-signed"); return nil }
	c.CheckForUpdate(t.Context())

	if err := c.Update(t.Context()); err == nil {
		t.Error("the update went through")
	}
	if got, _ := os.ReadFile(app); string(got) != "the running companion" {
		t.Errorf("the app's binary is %q", got)
	}
	if got, _ := os.ReadFile(infoPlist(app)); string(got) != string(plist) {
		t.Errorf("Info.plist is\n%s", got)
	}
	if entries, _ := os.ReadDir(filepath.Dir(app)); len(entries) != 1 {
		t.Errorf("left beside the binary: %v", entries)
	}
}
