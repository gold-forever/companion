package server

import (
	"context"
	"errors"
)

// ErrNoCandles means the server does not send the items' day candles (404, a server from before them,
// gf#444): the data file goes without them.
var ErrNoCandles = errors.New("the server does not send the items' candles")

// The largest candles answer to trust: the server keeps each market's to about 150 KB of JSON.
const candlesLimit = 4 << 20

// Candles fetches the day candles of the account's items in each of its Forever markets as the server
// sent them, with their ETag; internal/addondata checks them. With the ETag of the candles already
// held, unchanged ones are ErrNotModified.
func (c *Client) Candles(ctx context.Context, etag string) ([]byte, string, error) {
	body, etag, err := c.conditionalGet(ctx, "/api/v1/companion/candles", etag, candlesLimit)
	if notFound(err) {
		return nil, "", ErrNoCandles
	}
	return body, etag, err
}
