package addondata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// CandlesFetcher gets the day candles of the account's items in each of its markets and their ETag,
// server.ErrNotModified when etag is still current, or server.ErrNoCandles from a server without them;
// server.Client is the real one.
type CandlesFetcher interface {
	Candles(ctx context.Context, etag string) ([]byte, string, error)
}

// Candles is the last days' day candles of the items the account cares about, per market, for the
// addon's auction house (gf#444).
type Candles struct {
	Markets []MarketCandles
}

// MarketCandles is one market's items, the most relevant first, each with a day from From on.
type MarketCandles struct {
	Market string
	From   int64 // the first day's start, 00:00 UTC, in epoch seconds
	Items  []ItemCandles
}

// ItemCandles is one item's days, oldest first; nil for a day without a candle.
type ItemCandles struct {
	ItemID int64
	Days   []*Candle
}

// Candle is one day's open, high, low and close in copper, then the units listed.
type Candle [5]int64

// The state file's entry for the account's candles, beside the games'.
const candlesKey = "candles"

// The most days an item may carry: the server sends 14, and the addon reads no more than a month.
const maxCandleDays = 31

// A day's length; each market's days start at 00:00 UTC.
const daySeconds = 86400

type rawCandles struct {
	Days    json.RawMessage    `json:"days"`
	Markets *[]rawMarketCandle `json:"markets"`
}

type rawMarketCandle struct {
	Market string           `json:"market"`
	From   json.RawMessage  `json:"from"`
	Items  *[]rawItemCandle `json:"items"`
}

type rawItemCandle struct {
	ItemID json.RawMessage   `json:"itemId"`
	D      []json.RawMessage `json:"d"`
}

// ParseCandles checks the server's candles: days, and each market's key, first day and items, each
// item with a day for each of the days, null or five integers Lua holds exactly. Anything out of shape
// refuses all of it.
func ParseCandles(body []byte) (Candles, error) {
	var raw rawCandles
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&raw); err != nil {
		return Candles{}, fmt.Errorf("not candles: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return Candles{}, errors.New("not candles: data after them")
	}
	days, err := integer(raw.Days, 1, maxCandleDays)
	if err != nil {
		return Candles{}, fmt.Errorf("candles' days: %w", err)
	}
	if raw.Markets == nil {
		return Candles{}, errors.New("candles: no markets list")
	}
	var c Candles
	seen := map[string]bool{}
	for _, rm := range *raw.Markets {
		m, err := parseMarketCandles(rm, int(days))
		if err != nil {
			return Candles{}, err
		}
		if seen[m.Market] {
			return Candles{}, fmt.Errorf("candles: market %s named twice", m.Market)
		}
		seen[m.Market] = true
		c.Markets = append(c.Markets, m)
	}
	return c, nil
}

func parseMarketCandles(rm rawMarketCandle, days int) (MarketCandles, error) {
	if !marketKey.MatchString(rm.Market) {
		return MarketCandles{}, fmt.Errorf("candles: market key %q is not one", rm.Market)
	}
	from, err := integer(rm.From, 0, maxExact)
	if err != nil || from%daySeconds != 0 {
		return MarketCandles{}, fmt.Errorf("candles of %s: from %s is not a day's start", rm.Market, rm.From)
	}
	if rm.Items == nil {
		return MarketCandles{}, fmt.Errorf("candles of %s: no items list", rm.Market)
	}
	m := MarketCandles{Market: rm.Market, From: from}
	seen := map[int64]bool{}
	for i, ri := range *rm.Items {
		it, err := parseItemCandles(ri, days)
		if err != nil {
			return MarketCandles{}, fmt.Errorf("candles of %s item %d: %w", rm.Market, i, err)
		}
		if seen[it.ItemID] {
			return MarketCandles{}, fmt.Errorf("candles of %s: item %d named twice", rm.Market, it.ItemID)
		}
		seen[it.ItemID] = true
		m.Items = append(m.Items, it)
	}
	return m, nil
}

func parseItemCandles(ri rawItemCandle, days int) (ItemCandles, error) {
	id, err := integer(ri.ItemID, 1, maxExact)
	if err != nil {
		return ItemCandles{}, fmt.Errorf("itemId: %w", err)
	}
	if len(ri.D) != days {
		return ItemCandles{}, fmt.Errorf("%d days, not %d", len(ri.D), days)
	}
	it := ItemCandles{ItemID: id, Days: make([]*Candle, days)}
	for i, d := range ri.D {
		if string(d) == "null" {
			continue
		}
		if it.Days[i], err = parseCandle(d); err != nil {
			return ItemCandles{}, fmt.Errorf("day %d: %w", i, err)
		}
	}
	return it, nil
}

// parseCandle reads [open, high, low, close, listed].
func parseCandle(d json.RawMessage) (*Candle, error) {
	var nums []json.RawMessage
	if !bytes.HasPrefix(d, []byte("[")) || json.Unmarshal(d, &nums) != nil || len(nums) != len(Candle{}) {
		return nil, fmt.Errorf("%s is not null or %d numbers", d, len(Candle{}))
	}
	var c Candle
	for i, n := range nums {
		v, err := integer(n, 0, maxExact)
		if err != nil {
			return nil, err
		}
		c[i] = v
	}
	return &c, nil
}

// in is the candles of game's markets only, empty when it has none; nil for no candles.
func (c *Candles) in(game string) *Candles {
	if c == nil {
		return nil
	}
	out := &Candles{}
	for _, m := range c.Markets {
		if strings.HasPrefix(m.Market, game+"-") {
			out.Markets = append(out.Markets, m)
		}
	}
	return out
}

// candlesPart is the candles entry of Data.lua: market, then item; empty for none.
func candlesPart(c *Candles) string {
	var o plainOut
	writeCandles(&o, c)
	return o.String()
}

func writeCandles(o luaOut, c *Candles) {
	if c == nil {
		return
	}
	o.raw(fmt.Sprintf("  %s = {\n", fieldCandles))
	for _, m := range c.Markets {
		o.raw(fmt.Sprintf("    [%s] = {\n", quote(m.Market)))
		target := fmt.Sprintf("%s.%s[%s]", dataGlobal, fieldCandles, quote(m.Market))
		for _, it := range m.Items {
			o.entry(target, itemCandlesLine(m.From, it))
		}
		o.raw("    },\n")
	}
	o.raw("  },\n")
}

// itemCandlesLine is one item's entry: its first day's start and each day, a missing one false.
func itemCandlesLine(from int64, it ItemCandles) string {
	var b strings.Builder
	fmt.Fprintf(&b, "      [%d] = { %s=%d,%s={", it.ItemID, fieldFrom, from, fieldDays)
	for i, d := range it.Days {
		if i > 0 {
			b.WriteByte(',')
		}
		if d == nil {
			b.WriteString("false")
			continue
		}
		fmt.Fprintf(&b, "{%d,%d,%d,%d,%d}", d[0], d[1], d[2], d[3], d[4])
	}
	b.WriteString("} },\n")
	return b.String()
}

// candlesDigest stands for the candles entry in the state file; empty for none.
func candlesDigest(c *Candles) string { return digest(candlesPart(c)) }

// trimmed is c without the least relevant items whose entries take at least over bytes: the last item
// of the market holding the most, one at a time, so every market keeps its most relevant. It says how
// many it left out.
func (c *Candles) trimmed(over int) (*Candles, int) {
	out := &Candles{Markets: slices.Clone(c.Markets)}
	dropped := 0
	for freed := 0; freed < over; dropped++ {
		m := fullest(out.Markets)
		if m == nil {
			break
		}
		last := m.Items[len(m.Items)-1]
		m.Items = m.Items[:len(m.Items)-1]
		freed += len(itemCandlesLine(m.From, last))
	}
	return out, dropped
}

// fullest is the first market holding the most items; nil when none holds any.
func fullest(markets []MarketCandles) *MarketCandles {
	var most *MarketCandles
	for i := range markets {
		if len(markets[i].Items) > 0 && (most == nil || len(markets[i].Items) > len(most.Items)) {
			most = &markets[i]
		}
	}
	return most
}
