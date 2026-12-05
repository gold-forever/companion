package version

import "testing"

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.1.1", "v0.1.0", true},
		{"v0.2.0", "v0.1.9", true},
		{"v1.0.0", "v0.99.99", true},
		{"0.1.10", "v0.1.9", true}, // the leading v is optional, and numbers compare as numbers
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.1.1", false},
		{"v0.1.0", "", true},                  // nothing installed yet: any release is newer
		{"dev", "v0.1.0", false},              // a local build never replaces a release
		{"v0.1.0", "dev", true},               // and a release replaces a local build
		{"v0.1.0-3-gabc123", "v0.1.0", false}, // a build between tags is not a newer release
		{"v0.1.0-rc.3", "v0.1.0-rc.2", true},  // release candidates update each other
		{"v0.1.0-rc.10", "v0.1.0-rc.9", true}, // and their numbers compare as numbers
		{"v0.1.0", "v0.1.0-rc.2", true},       // the release replaces its candidates
		{"v0.1.0-rc.2", "v0.1.0", false},      // and no candidate replaces the release
		{"v0.1.0-rc.1", "v0.0.9", true},       // a candidate is still newer than the release before
		{"v0.1.0-beta.1", "v0.1.0-rc.1", false},
		{"v0.1.0-rc.3-local", "v0.1.0-rc.2", false}, // anything else after the version is not a release
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// The companion's own builds: a snapshot of main ranks above the tag it was built after and below the
// next release, and snapshots of one tag by their time.
func TestNewerBuild(t *testing.T) {
	const (
		snap1   = "v1.0.0-snapshot.202612051530.abc1234"
		snap2   = "v1.0.0-snapshot.202612061200.def5678"
		rcSnap  = "v0.2.0-rc.15-snapshot.202612051530.abc1234"
		release = "v1.0.0"
	)
	cases := []struct {
		a, b string
		want bool
	}{
		{snap1, release, true},  // built after v1.0.0
		{release, snap1, false}, // so v1.0.0 does not replace it
		{"v1.0.1", snap1, true}, // the next release does
		{snap2, snap1, true},    // a later snapshot replaces an earlier one
		{snap1, snap2, false},
		{snap1, snap1, false},
		{rcSnap, "v0.2.0-rc.15", true}, // a snapshot after a candidate
		{release, rcSnap, true},
		{snap1, "v0.2.0-rc.15", true},
		{"v1.0.1", "v1.0.0", true}, // releases as Newer orders them
		{"v1.0.0-rc.2", "v1.0.0-rc.1", true},
		{snap1, "dev", true},
		{"v1.0.0-snapshot.20261205.abc1234x", "dev", false},      // a commit that is not hex
		{"v1.0.0-snapshot.notatime.abc1234", "dev", false},       // a time that is not one
		{"v1.0.0-snapshot.202612051530", "dev", false},           // no commit
		{"v1.0.0-snapshot.202612051530.abc1234-x", "dev", false}, // anything after it
	}
	for _, c := range cases {
		if got := NewerBuild(c.a, c.b); got != c.want {
			t.Errorf("NewerBuild(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestIsSnapshot(t *testing.T) {
	for v, want := range map[string]bool{
		"v1.0.0-snapshot.202612051530.abc1234":       true,
		"v0.2.0-rc.15-snapshot.202612051530.abc1234": true,
		"v1.0.0":             false,
		"v1.0.0-rc.1":        false,
		"companion-snapshot": false,
		"v1.0.0-snapshot.202612051530.abc1234.extra": false,
	} {
		if got := IsSnapshot(v); got != want {
			t.Errorf("IsSnapshot(%q) = %v", v, got)
		}
	}
}
