package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gold-forever/companion/internal/platform/install"
	"github.com/gold-forever/companion/internal/platform/signing"
	release "github.com/gold-forever/companion/internal/platform/version"
	"github.com/gold-forever/companion/internal/server"
	"github.com/gold-forever/companion/internal/ui/page"
)

// releaseAsker says which release of the companion is the latest.
type releaseAsker interface {
	Latest(ctx context.Context) (server.Release, error)
}

const (
	checkVersionEvery = 24 * time.Hour
	// A release's page and its files on GitHub, followed by its tag; the release workflow publishes
	// SHA256SUMS beside the files.
	releaseTag       = "https://github.com/gold-forever/companion/releases/tag/"
	releaseDownloads = "https://github.com/gold-forever/companion/releases/download/"
	checksums        = "SHA256SUMS"
	maxChecksums     = 64 << 10
	// signatures is SHA256SUMS's offline signature (internal/platform/signing), which the owner adds.
	signatures     = "SHA256SUMS.sig"
	maxSignature   = 4 << 10
	maxReleaseFile = 256 << 20
	// updateDir, in the data folder, holds the downloaded companion while it installs itself.
	updateDir = "update"
)

var (
	ErrNothingNewer = refusal("no newer release to install: check for updates first")
	ErrNotHere      = refusal("this release cannot be installed from here: download it from its page")
	ErrUpdating     = refusal("an update is already under way")
	// ErrChecksum is a download the release's published checksum does not vouch for; it never runs.
	ErrChecksum = errors.New("the download does not match the checksum the release publishes, so nothing was run")
)

// releaseFile is the file a release publishes for goos on goarch, as the Makefile names it: "" where
// none is built. A Mac takes the bare universal binary the release publishes beside the .dmg.
func releaseFile(goos, goarch string) string {
	switch {
	case goos == "darwin":
		return "gold-forever-companion-macos-universal"
	case goos == "windows" && goarch == "amd64":
		return "GoldForever-Companion.exe"
	case goos == "windows" && goarch == "arm64":
		return "GoldForever-Companion-arm64.exe"
	case goos == "linux" && (goarch == "amd64" || goarch == "arm64"):
		return "gold-forever-companion-linux-" + goarch
	}
	return ""
}

// checkVersion checks for an update once a day.
func (c *App) checkVersion(ctx context.Context) {
	asker := c.connect("")
	for {
		_ = c.checkForUpdate(ctx, asker)
		c.remindOfUpdate(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(checkVersionEvery):
		}
	}
}

// CheckForUpdate asks the server whether a newer release exists, for the page's notice and update
// section, and has the addon checked now.
func (c *App) CheckForUpdate(ctx context.Context) error {
	c.wakeAddon()
	return c.checkForUpdate(ctx, c.connect(""))
}

func (c *App) checkForUpdate(ctx context.Context, asker releaseAsker) error {
	channel := c.channel()
	found, err := c.builds(ctx, asker, channel)
	checked := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(found) == 0 && err != nil {
		c.update.Error, c.update.Checked, c.update.Channel = "Checking for updates failed: "+err.Error(), &checked, channel
		return err
	}
	best := newest(found)
	newer := release.NewerBuild(best.Version, c.version)
	c.update = page.Update{
		Latest: best.Version, URL: best.URL, Newer: newer, Installing: c.update.Installing,
		CanInstall: newer && c.canInstall(best),
		Checked:    &checked, Channel: channel,
	}
	if err != nil {
		c.update.Error = "Checking for updates failed: " + err.Error()
	}
	c.updateTag = best.Tag
	c.notice = nil
	if newer {
		c.notice = &page.Notice{Version: best.Version, URL: best.URL}
	}
	return err
}

// canInstall says whether the companion can install b itself: a build on its GitHub page with a file
// for this system, a signing key built in to check it with, and a place it can be put. A Mac app run
// from its disk image is replaced there no longer once ejected.
func (c *App) canInstall(b build) bool {
	return c.releaseFile != "" && c.signingKey != nil && b.URL == releaseTag+b.Tag && !c.layout.Transient(c.running)
}

// Update is the page's update: the tab that asked for it carries on with the new copy.
func (c *App) Update(ctx context.Context) error { return c.updateFrom(ctx, true) }

// updateFrom downloads the newer release the last check found, checks it against the release's
// published checksum and runs it: like a double-click on a newer download, it stops this copy, installs
// itself over it and starts again. From the page, it leaves the page's tab for the new copy.
func (c *App) updateFrom(ctx context.Context, fromPage bool) error {
	c.mu.Lock()
	u := c.update
	switch {
	case !u.Newer:
		c.mu.Unlock()
		return ErrNothingNewer
	case !u.CanInstall:
		c.mu.Unlock()
		return ErrNotHere
	case u.Installing:
		c.mu.Unlock()
		return ErrUpdating
	}
	c.update.Installing, c.update.Error = true, ""
	tag := c.updateTag
	c.mu.Unlock()

	err := c.install(ctx, releaseDownloads+tag+"/", u.Latest, fromPage)
	if err != nil {
		c.mu.Lock()
		c.update.Installing, c.update.Error = false, "Updating failed: "+err.Error()+"."
		c.mu.Unlock()
	}
	return err
}

// install downloads version's file from downloads and installs it, once SHA256SUMS is signed for
// version and vouches for the file. Windows and Linux run the download, which installs itself over this
// copy as a double-click on it would; a Mac replaces the app's binary and its Info.plist's version where
// it is, re-signs the app and starts it.
func (c *App) install(ctx context.Context, downloads, version string, fromPage bool) error {
	sums, err := c.download(ctx, downloads+checksums, maxChecksums)
	if err != nil {
		return err
	}
	sig, err := c.download(ctx, downloads+signatures, maxSignature)
	if err != nil {
		return fmt.Errorf("%w (%v)", signing.ErrSignature, err)
	}
	if err := signing.Verify(c.signingKey, version, sums, sig); err != nil {
		return err
	}
	want, ok := checksumOf(sums, c.releaseFile)
	if !ok {
		return ErrChecksum
	}
	data, err := c.download(ctx, downloads+c.releaseFile, maxReleaseFile)
	if err != nil {
		return err
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != want {
		return ErrChecksum
	}
	path, start := c.downloadPath(), c.runInstaller
	files := []file{{path, data, 0o755}}
	if c.layout.Exe == "" {
		path, start = c.running, c.restart
		files[0].path = path
		// Finder shows the app's version from its Info.plist: it is ready before anything is replaced.
		plistPath, plist, err := install.VersionedInfo(path, version)
		if err != nil {
			return err
		}
		if plistPath != "" {
			files = append(files, file{plistPath, plist, 0o644})
		}
	}
	if err := writeFiles(files); err != nil {
		return err
	}
	if c.layout.Exe == "" {
		// Best effort: the new binary runs either way, and an app whose seal no longer holds only costs
		// the player macOS's privacy prompts once more.
		_ = c.resign(path)
	}
	if fromPage {
		if err := keepTab(c.dataDir, c.tab); err != nil {
			return err
		}
	}
	if err := start(path); err != nil {
		_ = os.Remove(tabPath(c.dataDir))
		return err
	}
	return nil
}

func (c *App) downloadPath() string { return filepath.Join(c.dataDir, updateDir, c.releaseFile) }

func (c *App) download(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.releases.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s answered %d", url, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = fmt.Errorf("%s is larger than any release", url)
	}
	return data, err
}

// checksumOf finds file's SHA-256 in a sha256sum listing.
func checksumOf(sums []byte, file string) (string, bool) {
	lines := bufio.NewScanner(bytes.NewReader(sums))
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == file {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
}

// file is one file an update writes.
type file struct {
	path string
	data []byte
	perm os.FileMode
}

// writeFiles writes every file beside its place first and only then moves them in, so a half-written
// one never runs and a failed write leaves every file as it was.
func writeFiles(files []file) error {
	for i, f := range files {
		err := os.MkdirAll(filepath.Dir(f.path), 0o700)
		if err == nil {
			err = os.WriteFile(f.path+".new", f.data, f.perm)
		}
		if err != nil {
			for _, written := range files[:i+1] {
				_ = os.Remove(written.path + ".new")
			}
			return err
		}
	}
	for _, f := range files {
		if err := os.Rename(f.path+".new", f.path); err != nil {
			return err
		}
	}
	return nil
}
