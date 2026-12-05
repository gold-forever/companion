package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gold-forever/companion/internal/account/config"
	release "github.com/gold-forever/companion/internal/platform/version"
)

// The companion's channels: Stable offers releases, as the site names them; Snapshot offers as well the
// rolling pre-release CI publishes from every push to main, which it asks GitHub for itself.
const (
	ChannelStable   = "stable"
	ChannelSnapshot = "snapshot"
	snapshotTag     = "companion-snapshot"
	snapshotAPI     = "https://api.github.com/repos/gold-forever/companion/releases/tags/" + snapshotTag
	// snapshotTitle starts the snapshot release's title, which goes on with its version.
	snapshotTitle = "Snapshot "
	maxAnswer     = 1 << 20
)

var ErrUnknownChannel = refusal("unknown channel: pick stable or snapshot")

// build is a build of the companion a check found: its version, its page, and the tag its files are under.
type build struct{ Version, URL, Tag string }

// SetCompanionChannel picks which builds of the companion it offers itself: stable or snapshot.
func (c *App) SetCompanionChannel(_ context.Context, channel string) error {
	if channel != ChannelStable && channel != ChannelSnapshot {
		return ErrUnknownChannel
	}
	return c.settings.Update(func(cfg *config.Config) error {
		cfg.CompanionChannel = strings.TrimPrefix(channel, ChannelStable)
		return nil
	})
}

func (c *App) channel() string {
	if c.settings.Get().CompanionChannel == ChannelSnapshot {
		return ChannelSnapshot
	}
	return ChannelStable
}

// builds is every build the channel offers: the release the site names, unless it is a pre-release, and
// on Snapshot the snapshot. The error is every question that failed.
func (c *App) builds(ctx context.Context, asker releaseAsker, channel string) ([]build, error) {
	var found []build
	var errs []error
	latest, err := asker.Latest(ctx)
	switch {
	case err != nil:
		errs = append(errs, err)
	case !strings.Contains(latest.Version, "-"):
		found = append(found, build{latest.Version, latest.URL, latest.Version})
	}
	if channel == ChannelSnapshot {
		snapshot, err := c.snapshot(ctx)
		if err != nil {
			errs = append(errs, err)
		} else {
			found = append(found, snapshot)
		}
	}
	return found, errors.Join(errs...)
}

// snapshot is the build the companion-snapshot release holds, named by its title.
func (c *App) snapshot(ctx context.Context) (build, error) {
	body, err := c.download(ctx, snapshotAPI, maxAnswer)
	if err != nil {
		return build{}, err
	}
	var r struct {
		Tag  string `json:"tag_name"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return build{}, fmt.Errorf("the companion's snapshot could not be read: %w", err)
	}
	version, ok := strings.CutPrefix(r.Name, snapshotTitle)
	if r.Tag != snapshotTag || !ok || !release.IsSnapshot(version) {
		return build{}, fmt.Errorf("the companion's snapshot names no snapshot version: %q", r.Name)
	}
	return build{version, releaseTag + snapshotTag, snapshotTag}, nil
}

// newest is the newest of builds; none for none.
func newest(builds []build) build {
	var best build
	for _, b := range builds {
		if release.NewerBuild(b.Version, best.Version) {
			best = b
		}
	}
	return best
}
