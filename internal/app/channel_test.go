package app

import (
	"errors"
	"net/http"
	"testing"

	"github.com/gold-forever/companion/internal/platform/signing"
	"github.com/gold-forever/companion/internal/server"
)

const (
	snapshotPage      = "https://github.com/gold-forever/companion/releases/tag/companion-snapshot"
	snapshotDownloads = "https://github.com/gold-forever/companion/releases/download/companion-snapshot/"
	snapshotV         = "v0.1.0-snapshot.202612051530.abc1234"
)

// channels makes the site name stable as the latest release and GitHub's companion-snapshot hold the
// snapshot version snapshot ("" for none), with its files signed for it.
func channels(t *testing.T, c *App, stable, snapshot string) *github {
	t.Helper()
	(&fakeServer{latest: func() (server.Release, error) {
		return server.Release{Version: stable, URL: releaseTag + stable}, nil
	}}).connects(c)
	g := &github{files: map[string]string{}}
	if snapshot != "" {
		companion := "the snapshot " + snapshot
		sums := sum(companion) + "  " + linuxFile + "\n"
		g.files[snapshotAPI] = `{"tag_name":"companion-snapshot","name":"Snapshot ` + snapshot + `","prerelease":true}`
		g.files[snapshotDownloads+linuxFile] = companion
		g.files[snapshotDownloads+checksums] = sums
		g.files[snapshotDownloads+signatures] = string(signing.Sign(testPrivate, snapshot, []byte(sums)))
	}
	c.releases = &http.Client{Transport: g}
	c.releaseFile, c.signingKey = linuxFile, testPublic
	c.runInstaller = func(string) error { return nil }
	return g
}

func picking(t *testing.T, c *App, channel string) {
	t.Helper()
	if err := c.SetCompanionChannel(t.Context(), channel); err != nil {
		t.Fatal(err)
	}
}

// Stable asks only the site, as before channels (design 006: no third party sees who runs the
// companion), and offers only releases: a release candidate the site names is no update.
func TestStableOffersReleasesOnlyAndAsksOnlyTheSite(t *testing.T) {
	c, _ := fixture(t)
	g := channels(t, c, "v0.2.0-rc.1", snapshotV)

	if err := c.CheckForUpdate(t.Context()); err != nil {
		t.Fatal(err)
	}

	if u := c.State().Update; u.Newer || u.Latest != "" || c.State().Notice != nil || u.Channel != "stable" {
		t.Errorf("a candidate on Stable: %+v", u)
	}
	if len(g.asked) != 0 {
		t.Errorf("Stable asked GitHub %v", g.asked)
	}

	channels(t, c, "v0.2.0", snapshotV)
	c.CheckForUpdate(t.Context())
	if u := c.State().Update; !u.Newer || u.Latest != "v0.2.0" || u.URL != releaseTag+"v0.2.0" {
		t.Errorf("a release on Stable: %+v", u)
	}
}

// Snapshot offers the newest snapshot, from GitHub, and installs it when it is signed.
func TestSnapshotOffersAndInstallsTheNewestSnapshot(t *testing.T) {
	c, _ := fixture(t)
	g := channels(t, c, "v0.1.0", snapshotV)
	var ran []string
	c.runInstaller = func(path string) error { ran = append(ran, path); return nil }
	picking(t, c, "snapshot")

	c.CheckForUpdate(t.Context())
	u := c.State().Update
	if !u.Newer || u.Latest != snapshotV || u.URL != snapshotPage || !u.CanInstall || u.Channel != "snapshot" {
		t.Fatalf("a snapshot after v0.1.0: %+v", u)
	}
	if n := c.State().Notice; n == nil || n.Version != snapshotV || n.URL != snapshotPage {
		t.Errorf("notice %+v", n)
	}

	if err := c.Update(t.Context()); err != nil || len(ran) != 1 {
		t.Fatalf("err %v, ran %v, asked %v", err, ran, g.asked)
	}
}

// The tag moves with every snapshot, so its signature names the version it was made for: one signed
// for an older snapshot is refused.
func TestASnapshotSignedAsAnotherIsRefused(t *testing.T) {
	c, _ := fixture(t)
	g := channels(t, c, "v0.1.0", snapshotV)
	g.files[snapshotDownloads+signatures] = string(signing.Sign(testPrivate, "v0.1.0-snapshot.202612011200.0000000", []byte(g.files[snapshotDownloads+checksums])))
	picking(t, c, "snapshot")
	c.CheckForUpdate(t.Context())

	if err := c.Update(t.Context()); !errors.Is(err, signing.ErrSignature) {
		t.Errorf("err = %v", err)
	}
}

// A snapshot player is offered the next release once it is newer than what they run, so leaving
// Snapshot is easy; never an older snapshot, nor the release it was built after.
func TestSnapshotOffersTheNewestOfTheSnapshotAndTheRelease(t *testing.T) {
	const running = "v0.2.0-snapshot.202612051530.abc1234"
	for _, c := range []struct {
		name, stable, snapshot, want string
	}{
		{"a newer snapshot", "v0.2.0", "v0.2.0-snapshot.202612061200.def5678", "v0.2.0-snapshot.202612061200.def5678"},
		{"the next release", "v0.2.1", running, "v0.2.1"},
		{"the next release, newer than the snapshot", "v0.3.0", "v0.2.0-snapshot.202612061200.def5678", "v0.3.0"},
		{"the release it was built after", "v0.2.0", running, ""},
		{"an older snapshot", "v0.2.0", "v0.2.0-snapshot.202612011200.0000000", ""},
		{"no snapshot", "v0.2.1", "", "v0.2.1"},
	} {
		app, _ := fixture(t)
		app.version = running
		channels(t, app, c.stable, c.snapshot)
		picking(t, app, "snapshot")

		_ = app.CheckForUpdate(t.Context())

		u := app.State().Update
		if c.want == "" && u.Newer || c.want != "" && (!u.Newer || u.Latest != c.want) {
			t.Errorf("%s: %+v", c.name, u)
		}
	}
}

// Back on Stable, a snapshot player stays on their build until the next release.
func TestStableDoesNotOfferTheReleaseASnapshotWasBuiltAfter(t *testing.T) {
	c, _ := fixture(t)
	c.version = "v0.2.0-snapshot.202612051530.abc1234"
	channels(t, c, "v0.2.0", "")
	c.CheckForUpdate(t.Context())
	if u := c.State().Update; u.Newer {
		t.Errorf("%+v", u)
	}
}

// A snapshot release whose name is not a snapshot's version offers nothing.
func TestASnapshotReleaseThatNamesNoSnapshotIsIgnored(t *testing.T) {
	c, _ := fixture(t)
	g := channels(t, c, "v0.1.0", snapshotV)
	g.files[snapshotAPI] = `{"tag_name":"companion-snapshot","name":"Snapshot v9.9.9","prerelease":true}`
	picking(t, c, "snapshot")

	if err := c.CheckForUpdate(t.Context()); err == nil {
		t.Error("the check did not fail")
	}
	if u := c.State().Update; u.Newer || u.Error == "" {
		t.Errorf("%+v", u)
	}
}

func TestTheCompanionChannelIsKeptInTheSettings(t *testing.T) {
	c, _ := fixture(t)
	channels(t, c, "v0.1.0", "")
	if err := c.SetCompanionChannel(t.Context(), "nightly"); !errors.Is(err, ErrUnknownChannel) {
		t.Errorf("an unknown channel: %v", err)
	}
	picking(t, c, "snapshot")
	if got := c.settings.Get().CompanionChannel; got != "snapshot" {
		t.Errorf("kept %q", got)
	}
	picking(t, c, "stable")
	if got := c.settings.Get().CompanionChannel; got != "" {
		t.Errorf("Stable is the default, kept as none: %q", got)
	}
}
