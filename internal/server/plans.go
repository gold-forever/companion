package server

import (
	"context"
	"errors"
)

// ErrNoPlans means the server does not work out the characters' plans (404, a server from before
// them): the data file goes without them.
var ErrNoPlans = errors.New("the server does not work out the characters' plans")

// ErrPlansNotSetUp means the server has no planner (503 "not set up", a development run): the plans
// held stay, and asking again sooner does not help.
var ErrPlansNotSetUp = errors.New("the server has no planner")

// The largest set of plans to trust: about 10 KB of JSON a profession, for a few hundred characters.
const plansLimit = 8 << 20

// statusNotSetUp is the 503's status from a server without a planner.
const statusNotSetUp = "not set up"

// Plans fetches each of the account's characters' levelling plans as the server sent them, with their
// ETag; internal/addondata checks them. With the ETag of the plans already held, unchanged ones are
// ErrNotModified.
func (c *Client) Plans(ctx context.Context, etag string) ([]byte, string, error) {
	body, etag, err := c.conditionalGet(ctx, "/api/v1/companion/plans", etag, plansLimit)
	var unavailable *unavailableError
	switch {
	case notFound(err):
		return nil, "", ErrNoPlans
	case errors.As(err, &unavailable) && unavailable.status == statusNotSetUp:
		return nil, "", ErrPlansNotSetUp
	}
	return body, etag, err
}
