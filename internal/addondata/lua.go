package addondata

import (
	"fmt"
	"strings"
)

// limit is a game's Data.lua limits: over data bytes the file is refused and the last good
// one stays; a market over market bytes is written with a warning.
type limit struct{ data, market int }

// The limits are sized from the files expected, not from anything the client imposes. An item is about
// 52 bytes in Lua, 8 more with a week mean, about 21 more with sold and listed, 17 more with a day
// price and 14 with the volatile tag: 98 with all but the tag, 1 item in 10 tagged (13 if all are).
//
//	Forever, 3,012 items a market:  295 KB a market, 4 markets 1.18 MB
//	Forever, 4,000 items a market:  392 KB a market (443 KB with every item volatile: a warning)
//	Retail, a 13k-item realm group: 1.28 MB (1.44 MB with every item volatile: a warning)
//
// A full list of names wanted (5 kinds of 2,000 IDs) adds 53 KB with Forever's IDs, 70 KB at 6 digits each.
// The plans add about 9 KB a profession with 20 steps a route: 178 KB for 10 characters of two
// professions, 890 KB for 50. A file they would take over the limit is written without them.
// The candles add about 460 bytes an item with 14 full days at 5 g: 166 KB a market for the 360 items
// of the server's 150 KB of JSON, 277 KB for 600. Over the limit they lose their least relevant items.
var limits = map[string]limit{
	"forever": {data: 2 << 20, market: 400 << 10},
	"retail":  {data: 4 << 20, market: 1280 << 10},
}

// Lua writes the contract's table: one global of integers, booleans, quoted strings and keys, and the
// plans' map coordinates as decimals, nothing else.
func Lua(a Answer) []byte {
	var o chunkedOut
	o.raw("-- Written by the Gold Forever companion and replaced on every refresh: do not edit.\n")
	o.raw(fmt.Sprintf("%s = {\n  %s = %d,\n", dataGlobal, fieldVersion, formatVersion))
	o.raw(fmt.Sprintf("  %s = %d,\n", fieldAt, a.At))
	o.raw(sharedPart(a.Shared))
	o.raw(charactersPart(a.Characters))
	writePlans(&o, a.Plans)
	writeCandles(&o, a.Candles)
	o.raw(namesPart(a.Names))
	o.raw(fmt.Sprintf("  %s = {\n", fieldMarkets))
	for _, p := range a.Markets {
		writeMarket(&o, p)
	}
	o.raw("  },\n}\n")
	return o.bytes()
}

// marketPart is one market's entry in the markets table.
func marketPart(p Prices) []byte {
	var o plainOut
	writeMarket(&o, p)
	return []byte(o.String())
}

func writeMarket(o luaOut, p Prices) {
	o.raw(fmt.Sprintf("    [%s] = {\n", quote(p.Market)))
	target := fmt.Sprintf("%s.%s[%s]", dataGlobal, fieldMarkets, quote(p.Market))
	for _, it := range p.Items {
		var b strings.Builder
		fmt.Fprintf(&b, "      [%d] = { %d, %d, %d, %d", it.ID, it.Value, it.MinBuyout, it.Players, it.ScannedAt)
		if it.Week > 0 {
			fmt.Fprintf(&b, ", %d", it.Week)
		}
		if it.Thin {
			fmt.Fprintf(&b, ", %s = %d", fieldUnits, it.Units)
		}
		if it.HasSold {
			fmt.Fprintf(&b, ",%s=%d", fieldSold, it.Sold)
		}
		if it.HasListed {
			fmt.Fprintf(&b, ",%s=%d", fieldListed, it.Listed)
		}
		if it.Volatile {
			fmt.Fprintf(&b, ",%s=true", fieldVolatile)
		}
		if it.HasDayPrice {
			fmt.Fprintf(&b, ",%s=%d", fieldDayPrice, it.DayPrice)
		}
		b.WriteString(" },\n")
		o.entry(target, b.String())
	}
	o.raw("    },\n")
}

// quote writes s as a Lua string literal of printable ASCII: \\ and \" escaped, every other byte
// outside space..~ as a three-digit \ddd, so no newline, bracket trick or quote can end it early.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' || c == '"':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c > 0x7e:
			fmt.Fprintf(&b, "\\%03d", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// TOC is the data addon's table of contents for a flavour's interface number.
func TOC(iface int) []byte {
	return fmt.Appendf(nil, "## Interface: %d\n## Title: Gold Forever Data\n## Notes: Prices written by the Gold Forever companion\n\n%s\n", iface, dataFile)
}
