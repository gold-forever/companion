package addondata

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gold-forever/companion/internal/server"
)

// testdata/candles.json is the spec's example (gf docs/api/companion.openapi.yaml, getCompanionCandles)
// with an item on every day but the last at the edges of the numbers, a second Forever market and a
// retail one.
func cannedCandles(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "candles.json"))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func mustParseCandles(t *testing.T, body []byte) Candles {
	t.Helper()
	c, err := ParseCandles(body)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestParseCandlesReadsTheContractCandles(t *testing.T) {
	c := mustParseCandles(t, cannedCandles(t))

	if len(c.Markets) != 3 {
		t.Fatalf("ParseCandles = %d markets", len(c.Markets))
	}
	horde := c.Markets[0]
	if horde.Market != "forever-EU-normal-horde" || horde.From != 1796256000 || len(horde.Items) != 2 {
		t.Fatalf("first market %+v", horde)
	}
	first := horde.Items[0]
	if first.ItemID != 2589 || len(first.Days) != 14 || first.Days[1] != nil {
		t.Fatalf("first item %+v", first)
	}
	if got := *first.Days[0]; got != (Candle{120, 150, 110, 140, 340}) {
		t.Errorf("its first day %v", got)
	}
	if got := *first.Days[13]; got != (Candle{155, 155, 140, 150, 310}) {
		t.Errorf("its last day %v", got)
	}
	if got := c.in("forever"); len(got.Markets) != 2 || got.Markets[1].Market != "forever-EU-normal-alliance" {
		t.Errorf("the Forever candles: %+v", got)
	}
	if got := (*Candles)(nil).in("forever"); got != nil {
		t.Errorf("no candles are none in every game: %+v", got)
	}
}

var malformedCandles = map[string]string{
	"not JSON":           `{"days":14,"markets":[`,
	"no days":            `{"markets":[]}`,
	"no markets":         `{"days":14}`,
	"markets object":     `{"days":14,"markets":{}}`,
	"no days at all":     `{"days":0,"markets":[]}`,
	"data after it":      `{"days":14,"markets":[]} {}`,
	"a bad market key":   `{"days":1,"markets":[{"market":"a\"b","from":86400,"items":[]}]}`,
	"a market twice":     `{"days":1,"markets":[{"market":"m","from":86400,"items":[]},{"market":"m","from":86400,"items":[]}]}`,
	"from not a day":     `{"days":1,"markets":[{"market":"m","from":86401,"items":[]}]}`,
	"no items":           `{"days":1,"markets":[{"market":"m","from":86400}]}`,
	"an item twice":      `{"days":1,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[null]},{"itemId":1,"d":[null]}]}]}`,
	"no item ID":         `{"days":1,"markets":[{"market":"m","from":86400,"items":[{"d":[null]}]}]}`,
	"too few days":       `{"days":2,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[null]}]}]}`,
	"four numbers a day": `{"days":1,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[[1,2,3,4]]}]}]}`,
	"a sold count":       `{"days":1,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[[1,2,3,4,5,6]]}]}]}`,
	"a float of copper":  `{"days":1,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[[1.5,2,3,4,5]]}]}]}`,
	"negative copper":    `{"days":1,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[[-1,2,3,4,5]]}]}]}`,
	"over 2^53":          `{"days":1,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[[9007199254740992,2,3,4,5]]}]}]}`,
	"a day as an object": `{"days":1,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[{}]}]}]}`,
}

func TestParseCandlesRefusesMalformedCandles(t *testing.T) {
	for name, body := range malformedCandles {
		if _, err := ParseCandles([]byte(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ParseCandles([]byte(strings.ReplaceAll(`{"days":1,"markets":[{"market":"m","from":86400,"items":[{"itemId":1,"d":[[1,2,3,4,5]]}]}]}`, " ", ""))); err != nil {
		t.Errorf("the smallest good candles refused: %v", err)
	}
}

func withCandlesAnswer(t *testing.T) Answer {
	t.Helper()
	a := mustParse(t, canned(t))
	c := mustParseCandles(t, cannedCandles(t))
	a.Candles = c.in("forever")
	return a
}

func TestLuaWritesTheGamesCandlesBesideThePrices(t *testing.T) {
	got := Lua(withCandlesAnswer(t))
	golden := filepath.Join("testdata", "candles.lua")
	if *update {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Lua differs from testdata/candles.lua (go test -update rewrites it):\n%s", got)
	}
	if rest := bytes.Replace(got, []byte(candlesPart(withCandlesAnswer(t).Candles)), nil, 1); !bytes.Equal(rest, Lua(mustParse(t, canned(t)))) {
		t.Fatalf("the candles changed the rest of Data.lua:\n%s", rest)
	}
}

// LuaJIT runs testdata/check_candles.lua, the addon reading the candles, and testdata/check.lua, an
// addon from before them that reads only the prices, on the same file.
func TestDataWithCandlesLoadsInLuaJITForANewAndAnOlderAddon(t *testing.T) {
	luajit, err := exec.LookPath("luajit")
	if err != nil {
		t.Skip("no luajit here: run testdata/check_candles.lua and testdata/check.lua on testdata/candles.lua")
	}
	path := filepath.Join(t.TempDir(), "Data.lua")
	if err := os.WriteFile(path, Lua(withCandlesAnswer(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, check := range []string{"check_candles.lua", "check.lua"} {
		out, err := exec.Command(luajit, filepath.Join("testdata", check), path).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "ok" {
			t.Fatalf("luajit %s: %v\n%s", check, err, out)
		}
	}
}

// candlesServer is the server's candles: body under etag, 304 to a request holding that etag, or err.
// It records the ETag each ask carried.
type candlesServer struct {
	body string
	etag string
	err  error
	sent []string
}

func (s *candlesServer) Candles(_ context.Context, etag string) ([]byte, string, error) {
	s.sent = append(s.sent, etag)
	switch {
	case s.err != nil:
		return nil, "", s.err
	case etag != "" && etag == s.etag:
		return nil, etag, server.ErrNotModified
	}
	return []byte(s.body), s.etag, nil
}

// withCandles is the Data.lua of the prices answer body with the Forever candles of c.
func withCandles(t *testing.T, body []byte, c *Candles) []byte {
	t.Helper()
	a := mustParse(t, body)
	a.Candles = c.in("forever")
	return Lua(a)
}

func TestRefreshWritesEachGamesCandlesIntoItsFiles(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	r := refresher(&fetcher{body: canned(t), etag: `"e1"`}, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	c := &candlesServer{body: string(cannedCandles(t)), etag: `"c1"`}
	r.Candles = c

	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := mustParseCandles(t, cannedCandles(t))
	if got := dataLua(t, install); !bytes.Equal(got, withCandles(t, canned(t), &want)) {
		t.Fatalf("Data.lua =\n%s", got)
	}
	if len(c.sent) != 1 || c.sent[0] != "" {
		t.Errorf("candles asked with %q, want once without an ETag", c.sent)
	}
}

func TestUnchangedCandlesLeaveDataLuaAsItIs(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	state := filepath.Join(t.TempDir(), "prices.json")
	f := &fetcher{body: canned(t), etag: `"e1"`}
	c := &candlesServer{body: string(cannedCandles(t)), etag: `"c1"`}
	r := refresher(f, saves, market, state)
	r.Candles = c
	_ = r.Refresh(context.Background())
	lua := filepath.Join(dataDir(install, "_forever_"), "Data.lua")
	old := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(lua, old, old); err != nil {
		t.Fatal(err)
	}
	r = refresher(f, saves, market, state) // a restart: only the state file remembers
	r.Candles = c

	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(c.sent) != 2 || c.sent[1] != `"c1"` || len(f.sent) != 2 || f.sent[1] != `"e1"` {
		t.Fatalf("candles asked with %q, prices with %q; want both under their ETags", c.sent, f.sent)
	}
	if info, err := os.Stat(lua); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("Data.lua was written for unchanged candles: %v, %v", info.ModTime(), err)
	}
}

func TestChangedCandlesRewriteDataLuaWhileThePricesAre304(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	f := &fetcher{body: canned(t), etag: `"e1"`}
	r := refresher(f, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	r.Candles = &candlesServer{body: string(cannedCandles(t)), etag: `"c1"`}
	_ = r.Refresh(context.Background())
	changed := strings.Replace(string(cannedCandles(t)), "[155, 155, 140, 150, 310]", "[155, 170, 140, 165, 300]", 1)
	r.Candles = &candlesServer{body: changed, etag: `"c2"`}

	_ = r.Refresh(context.Background())

	want := mustParseCandles(t, []byte(changed))
	if len(f.sent) != 2 || f.sent[1] != `"e1"` {
		t.Fatalf("prices asked with %q; want the second under its ETag", f.sent)
	}
	if got := dataLua(t, install); !bytes.Equal(got, withCandles(t, canned(t), &want)) {
		t.Fatalf("Data.lua after a 304 and changed candles =\n%s", got)
	}
}

// A failed fetch keeps the candles last written, in this run and after a restart, with the rest of
// Data.lua; the next refresh asks for them under the ETag they came with.
func TestAFailedCandlesFetchKeepsTheRestOfDataLua(t *testing.T) {
	failures := map[string]error{
		"prices loading": fmt.Errorf("candles: %w", errors.New("server unavailable: status 503")),
		"unauthorized":   server.ErrUnauthorized,
	}
	for name, failure := range failures {
		t.Run(name, func(t *testing.T) {
			install, saves := tree(t, map[string]int{"_forever_": 16001})
			state := filepath.Join(t.TempDir(), "prices.json")
			f := &fetcher{body: canned(t), etag: `"e1"`}
			r := refresher(f, saves, market, state)
			r.Plans = &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
			r.Candles = &candlesServer{body: string(cannedCandles(t)), etag: `"c1"`}
			_ = r.Refresh(context.Background())
			failing := &candlesServer{err: failure}

			for _, restart := range []bool{false, true} {
				if restart {
					r = refresher(f, saves, market, state)
					r.Plans = &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
				}
				r.Candles = failing
				if err := r.Refresh(context.Background()); !errors.Is(err, failure) {
					t.Fatalf("Refresh = %v, want the candles' failure", err)
				}
				a := mustParse(t, canned(t))
				p, c := mustParsePlans(t, cannedPlans(t)), mustParseCandles(t, cannedCandles(t))
				a.Plans, a.Candles = p.in("forever"), c.in("forever")
				if got := dataLua(t, install); !bytes.Equal(got, Lua(a)) {
					t.Fatalf("Data.lua after a failed candles fetch (restart %v) =\n%s", restart, got)
				}
			}
			if failing.sent[1] != `"c1"` {
				t.Errorf("candles asked with %q after the failure; want the held ETag", failing.sent)
			}
		})
	}
}

// An older server answers 404: the refresh writes the prices and the plans, and no candles.
func TestAServerWithoutCandlesWritesTheRestWithoutThem(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	f := &fetcher{body: canned(t), etag: `"e1"`}
	r := refresher(f, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	r.Plans = &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
	r.Candles = &candlesServer{body: string(cannedCandles(t)), etag: `"c1"`}
	_ = r.Refresh(context.Background())
	r.Candles = &candlesServer{err: server.ErrNoCandles}

	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	p := mustParsePlans(t, cannedPlans(t))
	if got := dataLua(t, install); !bytes.Equal(got, withPlans(t, canned(t), &p)) {
		t.Fatalf("Data.lua from a server without candles =\n%s", got)
	}
}

func TestCandlesOutOfShapeKeepTheCandlesWritten(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	r := refresher(&fetcher{body: canned(t), etag: `"e1"`}, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	r.Candles = &candlesServer{body: string(cannedCandles(t)), etag: `"c1"`}
	_ = r.Refresh(context.Background())
	r.Candles = &candlesServer{body: `{"days":14,"markets":{}}`, etag: `"c2"`}

	_ = r.Refresh(context.Background())

	want := mustParseCandles(t, cannedCandles(t))
	if got := dataLua(t, install); !bytes.Equal(got, withCandles(t, canned(t), &want)) {
		t.Fatalf("Data.lua after candles out of shape =\n%s", got)
	}
}

// manyCandles is markets' candles of n items each, every day with 9-digit copper: about 760 bytes an
// item in Lua. Each market's item IDs are its own, so that an item's line names its market.
func manyCandles(markets []string, n int) string {
	day := "[123456789,123456789,123456789,123456789,12345]"
	days := strings.TrimSuffix(strings.Repeat(day+",", 14), ",")
	var ms []string
	for i, m := range markets {
		var items []string
		for id := i*100_000 + 1; id <= i*100_000+n; id++ {
			items = append(items, fmt.Sprintf(`{"itemId":%d,"d":[%s]}`, id, days))
		}
		ms = append(ms, fmt.Sprintf(`{"market":%q,"from":1796256000,"items":[%s]}`, m, strings.Join(items, ",")))
	}
	return fmt.Sprintf(`{"days":14,"markets":[%s]}`, strings.Join(ms, ","))
}

// Candles over the file's limit lose their least relevant items, the last of each market, the fullest
// market first, until the file fits; the prices and the plans stay whole.
func TestCandlesOverTheFileLimitLoseTheirLeastRelevantItems(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	r := refresher(&fetcher{body: canned(t), etag: `"e1"`}, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	var out bytes.Buffer
	r.Out = &out
	r.Plans = &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
	big := manyCandles([]string{"forever-EU-normal-horde", "forever-EU-normal-alliance"}, 2000)
	r.Candles = &candlesServer{body: big, etag: `"c1"`}
	lim := limits["forever"].data
	all := mustParseCandles(t, []byte(big))
	if n := len(withCandles(t, canned(t), &all)); n <= lim {
		t.Fatalf("fixture: %d bytes, not over the limit", n)
	}

	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	got := dataLua(t, install)
	if len(got) > lim {
		t.Fatalf("Data.lua is %d bytes, over the %d-byte limit", len(got), lim)
	}
	p := mustParsePlans(t, cannedPlans(t))
	whole := append(writtenEntries(func(o luaOut) { writeMarket(o, mustParse(t, canned(t)).Markets[0]) }),
		writtenEntries(func(o luaOut) { writePlans(o, p.in("forever")) })...)
	for _, e := range whole {
		if !holds(got, e) {
			t.Fatalf("the prices or the plans did not stay whole: no %.200s", e)
		}
	}
	lines := map[string]bool{}
	for _, l := range strings.Split(string(got), "\n") {
		lines[l+"\n"] = true
	}
	held := func(line string) bool { return lines[line] || lines[moved(line)] }
	kept := map[string]int{}
	for _, m := range all.Markets {
		for _, it := range m.Items {
			if !held(itemCandlesLine(m.From, it)) {
				break
			}
			kept[m.Market]++
		}
		if last := m.Items[len(m.Items)-1]; kept[m.Market] < len(m.Items) && held(itemCandlesLine(m.From, last)) {
			t.Fatalf("%s: its last item kept after one left out", m.Market)
		}
	}
	horde, alliance := kept["forever-EU-normal-horde"], kept["forever-EU-normal-alliance"]
	if horde < 1000 || horde-alliance < -1 || horde-alliance > 1 {
		t.Fatalf("kept %d and %d items; want the markets evenly trimmed", horde, alliance)
	}
	line := itemCandlesLine(all.Markets[1].From, all.Markets[1].Items[alliance])
	if len(got)+len(moved(line)) <= lim {
		t.Errorf("%d bytes and the next item, %d more, would still fit", len(got), len(line))
	}
	if !strings.Contains(out.String(), fmt.Sprintf("warning: the candles would take the Data.lua to %d bytes", len(withCandlesAndPlans(t, &all, &p)))) ||
		!strings.Contains(out.String(), fmt.Sprintf("left out the candles of %d item(s)", 4000-horde-alliance)) {
		t.Errorf("out = %q", out.String())
	}
}

func withCandlesAndPlans(t *testing.T, c *Candles, p *Plans) []byte {
	t.Helper()
	a := mustParse(t, canned(t))
	a.Candles, a.Plans = c.in("forever"), p.in("forever")
	return Lua(a)
}
