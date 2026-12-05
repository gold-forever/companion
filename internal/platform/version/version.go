// Package version compares release versions (v1.2.3), to decide whether a download replaces the
// installed companion and whether the server's latest release is worth a notice.
package version

import (
	"strconv"
	"strings"
)

// Newer says whether a is a newer release than b. An empty b (nothing installed) and a b that is not
// a release (dev) are older than any release; an a that is not a release is never newer.
func Newer(a, b string) bool {
	x, ok := parse(a)
	if !ok {
		return false
	}
	y, ok := parse(b)
	if !ok {
		return true
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// A release ranks above its candidates, which rank rc > beta > alpha (v1.0.0-rc.1 < v1.0.0).
var stages = map[string]int{"alpha": 0, "beta": 1, "rc": 2}

const release = 3

// parse reads major.minor.patch, with an optional leading v and an optional -alpha.N, -beta.N or -rc.N;
// anything else (dev, a git describe build like v0.1.0-3-gabc123) is not a release.
func parse(v string) ([5]int, bool) {
	var out [5]int
	core, pre, hasPre := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, ok := number(p)
		if !ok {
			return out, false
		}
		out[i] = n
	}
	out[3] = release
	if !hasPre {
		return out, true
	}
	name, num, ok := strings.Cut(pre, ".")
	stage, known := stages[name]
	n, isNumber := number(num)
	if !ok || !known || !isNumber {
		return out, false
	}
	out[3], out[4] = stage, n
	return out, true
}

func number(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0
}

// IsRelease says whether v is a release or a candidate, not a development build.
func IsRelease(v string) bool {
	_, ok := parse(v)
	return ok
}

// snapshotMark separates a snapshot's tag from its build: v1.0.0-snapshot.202612051530.abc1234 is the
// main branch at commit abc1234, built at 2026-12-05 15:30 UTC after the tag v1.0.0.
const snapshotMark = "-snapshot."

// NewerBuild is Newer for the companion's own builds, which include snapshots of its main branch: a
// snapshot ranks above the tag it was built after and below the next release, and snapshots after one
// tag by their time.
func NewerBuild(a, b string) bool {
	x, ok := parseBuild(a)
	if !ok {
		return false
	}
	y, ok := parseBuild(b)
	if !ok {
		return true
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// IsSnapshot says whether v is a snapshot's version.
func IsSnapshot(v string) bool {
	k, ok := parseBuild(v)
	return ok && k[5] == 1
}

// parseBuild is parse's ranking, then whether it is a snapshot and its build time.
func parseBuild(v string) ([7]int, bool) {
	var out [7]int
	tag, build, isSnapshot := strings.Cut(v, snapshotMark)
	core, ok := parse(tag)
	if !ok {
		return out, false
	}
	copy(out[:], core[:])
	if !isSnapshot {
		return out, true
	}
	stamp, commit, ok := strings.Cut(build, ".")
	at, isTime := number(stamp)
	if !ok || !isTime || len(stamp) != len("200601021504") || !isCommit(commit) {
		return out, false
	}
	out[5], out[6] = 1, at
	return out, true
}

// isCommit says whether s is a short commit hash.
func isCommit(s string) bool {
	if len(s) < 7 || len(s) > 40 {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}
