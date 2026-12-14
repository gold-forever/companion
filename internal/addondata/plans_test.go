package addondata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gold-forever/companion/internal/server"
)

// testdata/plans.json is the spec's example (gf docs/api/companion.openapi.yaml) and two more
// characters: a Forever one with quotes in its realm, a name outside ASCII and every optional field (madeWith on its auction steps), and
// a retail one.
func cannedPlans(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "plans.json"))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func mustParsePlans(t *testing.T, body []byte) Plans {
	t.Helper()
	p, err := ParsePlans(body)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParsePlansReadsTheContractPlans(t *testing.T) {
	p := mustParsePlans(t, cannedPlans(t))

	if len(p.List) != 3 || p.Skipped != 0 {
		t.Fatalf("ParsePlans = %d characters, %d skipped", len(p.List), p.Skipped)
	}
	g := p.List[0]
	if g.Game != "forever" || g.Realm != "" || g.Name != "Goldsmith" || g.Market != "forever-EU-normal-horde" || len(g.Professions) != 1 {
		t.Fatalf("first character %+v", g)
	}
	prof := g.Professions[0]
	if prof.SkillLine != 171 || prof.Skill != 150 || prof.ComputedAt.Unix() != 1796811300 || prof.ScannedAt == nil {
		t.Fatalf("profession %+v", prof)
	}
	if len(prof.Auction.Steps) != 2 || prof.Auction.Steps[1].Buy == nil || prof.Auction.Steps[1].Buy.Price != 1800 || len(prof.Vendor.Steps) != 1 {
		t.Fatalf("routes %+v / %+v", prof.Auction, prof.Vendor)
	}
	if got := (*Plans)(nil).in("forever"); got != nil {
		t.Errorf("no plans are none in every game: %+v", got)
	}
	if got := p.in("forever"); len(got.List) != 2 || got.List[1].Name != "Ærendil" {
		t.Errorf("the Forever plans: %+v", got)
	}
}

var malformedPlans = map[string]string{
	"not JSON":            `{"characters":[`,
	"no characters":       `{}`,
	"characters object":   `{"characters":{}}`,
	"no name":             `{"characters":[{"game":"forever","realm":"","market":"m","professions":[]}]}`,
	"no professions":      `{"characters":[{"game":"forever","realm":"","name":"N","market":"m"}]}`,
	"no vendor route":     `{"characters":[{"game":"forever","realm":"","name":"N","market":"m","professions":[{"skillLine":171,"skill":1,"computedAt":"2026-12-09T10:15:00Z","auction":{"to":300,"cost":0,"back":0,"crafts":0,"training":0,"steps":[]}}]}]}`,
	"a float of copper":   `{"characters":[{"game":"forever","realm":"","name":"N","market":"m","professions":[{"skillLine":171,"skill":1.5,"computedAt":"2026-12-09T10:15:00Z"}]}]}`,
	"a bad time":          `{"characters":[{"game":"forever","realm":"","name":"N","market":"m","professions":[{"skillLine":171,"skill":1,"computedAt":"today"}]}]}`,
	"data after it":       `{"characters":[]} {}`,
	"a sold out of enum":  "",
	"a rank with a quote": "",
	"a trainer off map":   "",
}

func TestParsePlansRefusesMalformedPlans(t *testing.T) {
	good := string(cannedPlans(t))
	malformedPlans["a sold out of enum"] = strings.Replace(good, `"sold": "week"`, `"sold": "month"`, 1)
	malformedPlans["a rank with a quote"] = strings.Replace(good, `"rank": "Artisan"`, `"rank": "Art\nisan"`, 1)
	malformedPlans["a trainer off map"] = strings.Replace(good, `"x": 55.6`, `"x": 1e300`, 1)
	for name, body := range malformedPlans {
		if body == good {
			t.Fatalf("%s: the fixture changed and the case no longer breaks it", name)
		}
		if _, err := ParsePlans([]byte(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParsePlansSkipsOnlyACharacterItCannotWrite(t *testing.T) {
	body := `{"characters":[` +
		`{"game":"classic","realm":"","name":"N","market":"m","professions":[]},` +
		`{"game":"forever","realm":"","name":"","market":"m","professions":[]},` +
		`{"game":"forever","realm":"","name":"N","market":"m","professions":[]},` +
		`{"game":"forever","realm":"","name":"N","market":"other","professions":[]}]}`
	p, err := ParsePlans([]byte(body))
	if err != nil || len(p.List) != 1 || p.List[0].Market != "m" || p.Skipped != 3 {
		t.Fatalf("ParsePlans = %+v, %v", p, err)
	}
}

func TestWriteStepWritesMadeWithOnlyWhenSent(t *testing.T) {
	step := func(s PlanStep) string {
		var b strings.Builder
		writeStep(&b, s)
		return b.String()
	}
	base := PlanStep{From: 1, To: 2, RecipeID: 3, Crafts: 4, BuyCrafts: 5, Reagents: []Reagent{{ItemID: 2840, Count: 2}}, Back: 6, Sold: "none"}
	without := `{from=1,to=2,recipeId=3,crafts=4,buyCrafts=5,reagents={{itemId=2840,count=2}},back=6,sold="none"}`
	if got := step(base); got != without {
		t.Errorf("a step without madeWith = %s, want %s", got, without)
	}
	with := base
	with.MadeWith = []MadeWith{{ItemID: 2840, Count: 356, RecipeID: 2657, SkillLine: 186, On: "Alt"}, {ItemID: 2841, Count: 12, RecipeID: 2659, SkillLine: 186, Learn: true}}
	want := strings.TrimSuffix(without, "}") + `,madeWith={{itemId=2840,count=356,recipeId=2657,skillLine=186,on="Alt"},{itemId=2841,count=12,recipeId=2659,skillLine=186,learn=true}}}`
	if got := step(with); got != want {
		t.Errorf("a step with madeWith = %s, want %s", got, want)
	}
}

func TestWriteMadeWithEscapesTheAltsName(t *testing.T) {
	var b strings.Builder
	writeMadeWith(&b, MadeWith{ItemID: 1, Count: 2, RecipeID: 3, SkillLine: 4, Learn: true, On: "\u00c6lt\"\\\n"})
	want := `{itemId=1,count=2,recipeId=3,skillLine=4,learn=true,on="\195\134lt\"\\\010"}`
	if got := b.String(); got != want {
		t.Errorf("writeMadeWith = %s, want %s", got, want)
	}
}

func TestParsePlansReadsAStepsMadeWith(t *testing.T) {
	p := mustParsePlans(t, cannedPlans(t))
	steps := p.List[1].Professions[0].Auction.Steps
	want := []MadeWith{{ItemID: 2840, Count: 356, RecipeID: 2657, SkillLine: 186, Learn: true}, {ItemID: 2841, Count: 12, RecipeID: 2659, SkillLine: 186, On: "Alt"}}
	if !slices.Equal(steps[0].MadeWith, want) || len(steps[1].MadeWith) != 1 || steps[1].MadeWith[0].Learn || steps[1].MadeWith[0].On != "" {
		t.Errorf("madeWith %+v / %+v", steps[0].MadeWith, steps[1].MadeWith)
	}
	if p.List[0].Professions[0].Auction.Steps[0].MadeWith != nil || p.List[1].Professions[0].Vendor.Steps[0].MadeWith != nil {
		t.Error("madeWith on a step the server sent none for")
	}
}

func withPlansAnswer(t *testing.T) Answer {
	t.Helper()
	a := withCharactersAnswer(t)
	p := mustParsePlans(t, cannedPlans(t))
	a.Plans = p.in("forever")
	return a
}

func TestLuaWritesTheGamesPlansBesideThePrices(t *testing.T) {
	got := Lua(withPlansAnswer(t))
	golden := filepath.Join("testdata", "plans.lua")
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
		t.Fatalf("Lua differs from testdata/plans.lua (go test -update rewrites it):\n%s", got)
	}
	without := withCharactersAnswer(t)
	if rest := bytes.Replace(got, []byte(plansPart(withPlansAnswer(t).Plans)), nil, 1); !bytes.Equal(rest, Lua(without)) {
		t.Fatalf("the plans changed the rest of Data.lua:\n%s", rest)
	}
	for _, b := range got {
		if b != '\n' && (b < 0x20 || b > 0x7e) {
			t.Fatalf("byte %#x in Data.lua", b)
		}
	}
}

// LuaJIT runs testdata/check_plans.lua, the addon reading the plans, and testdata/check.lua, an addon
// from before them that reads only the prices, on the same file.
func TestDataWithPlansLoadsInLuaJITForANewAndAnOlderAddon(t *testing.T) {
	luajit, err := exec.LookPath("luajit")
	if err != nil {
		t.Skip("no luajit here: run testdata/check_plans.lua and testdata/check.lua on testdata/plans.lua")
	}
	path := filepath.Join(t.TempDir(), "Data.lua")
	if err := os.WriteFile(path, Lua(withPlansAnswer(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, check := range []string{"check_plans.lua", "check_characters.lua", "check.lua"} {
		out, err := exec.Command(luajit, filepath.Join("testdata", check), path).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "ok" {
			t.Fatalf("luajit %s: %v\n%s", check, err, out)
		}
	}
}

// plansServer is the server's plans: body under etag, 304 to a request holding that etag, or err. It
// records the ETag each ask carried.
type plansServer struct {
	body string
	etag string
	err  error
	sent []string
}

func (s *plansServer) Plans(_ context.Context, etag string) ([]byte, string, error) {
	s.sent = append(s.sent, etag)
	switch {
	case s.err != nil:
		return nil, "", s.err
	case etag != "" && etag == s.etag:
		return nil, etag, server.ErrNotModified
	}
	return []byte(s.body), s.etag, nil
}

// withPlans is the Data.lua of the prices answer body with the Forever plans of p.
func withPlans(t *testing.T, body []byte, p *Plans) []byte {
	t.Helper()
	a := mustParse(t, body)
	a.Plans = p.in("forever")
	return Lua(a)
}

// changedPlans is the first character's plans a level of skill on.
func changedPlans(t *testing.T) string {
	return strings.Replace(string(cannedPlans(t)), `"skill": 150`, `"skill": 151`, 1)
}

func TestRefreshWritesEachGamesPlansIntoItsFiles(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	f := &fetcher{body: canned(t), etag: `"e1"`}
	r := refresher(f, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	p := &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
	r.Plans = p

	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := mustParsePlans(t, cannedPlans(t))
	got := dataLua(t, install)
	if !bytes.Equal(got, withPlans(t, canned(t), &want)) || !bytes.Contains(got, []byte("\n      [\"Goldsmith\"] = { market = ")) {
		t.Fatalf("Data.lua =\n%s", got)
	}
	if len(p.sent) != 1 || p.sent[0] != "" {
		t.Errorf("plans asked with %q, want once without an ETag", p.sent)
	}
}

func TestUnchangedPlansLeaveDataLuaAsItIs(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	state := filepath.Join(t.TempDir(), "prices.json")
	f := &fetcher{body: canned(t), etag: `"e1"`}
	p := &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
	r := refresher(f, saves, market, state)
	r.Plans = p
	_ = r.Refresh(context.Background())
	lua := filepath.Join(dataDir(install, "_forever_"), "Data.lua")
	old := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(lua, old, old); err != nil {
		t.Fatal(err)
	}
	r = refresher(f, saves, market, state) // a restart: only the state file remembers
	r.Plans = p

	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(p.sent) != 2 || p.sent[1] != `"p1"` || len(f.sent) != 2 || f.sent[1] != `"e1"` {
		t.Fatalf("plans asked with %q, prices with %q; want both under their ETags", p.sent, f.sent)
	}
	if info, err := os.Stat(lua); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("Data.lua was written for unchanged plans: %v, %v", info.ModTime(), err)
	}
}

func TestChangedPlansRewriteDataLuaWhileThePricesAre304(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	f := &fetcher{body: canned(t), etag: `"e1"`}
	r := refresher(f, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	r.Plans = &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
	_ = r.Refresh(context.Background())
	r.Plans = &plansServer{body: changedPlans(t), etag: `"p2"`}

	_ = r.Refresh(context.Background())

	want := mustParsePlans(t, []byte(changedPlans(t)))
	if len(f.sent) != 2 || f.sent[1] != `"e1"` {
		t.Fatalf("prices asked with %q; want the second under its ETag", f.sent)
	}
	if got := dataLua(t, install); !bytes.Equal(got, withPlans(t, canned(t), &want)) {
		t.Fatalf("Data.lua after a 304 and changed plans =\n%s", got)
	}
}

// A failed fetch keeps the plans last written, in this run and after a restart, and the next refresh
// asks for them under the ETag they came with.
func TestAFailedPlansFetchKeepsThePlansWritten(t *testing.T) {
	failures := map[string]error{
		"prices loading": fmt.Errorf("plans: %w", errors.New("server unavailable: status 503")),
		"not set up":     server.ErrPlansNotSetUp,
		"unauthorized":   server.ErrUnauthorized,
	}
	for name, failure := range failures {
		t.Run(name, func(t *testing.T) {
			install, saves := tree(t, map[string]int{"_forever_": 16001})
			state := filepath.Join(t.TempDir(), "prices.json")
			f := &fetcher{body: canned(t), etag: `"e1"`}
			r := refresher(f, saves, market, state)
			r.Plans = &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
			_ = r.Refresh(context.Background())
			failing := &plansServer{err: failure}

			for _, restart := range []bool{false, true} {
				if restart {
					r = refresher(f, saves, market, state)
				}
				r.Plans = failing
				if err := r.Refresh(context.Background()); !errors.Is(err, failure) {
					t.Fatalf("Refresh = %v, want the plans' failure", err)
				}
				want := mustParsePlans(t, cannedPlans(t))
				if got := dataLua(t, install); !bytes.Equal(got, withPlans(t, canned(t), &want)) {
					t.Fatalf("Data.lua after a failed plans fetch (restart %v) =\n%s", restart, got)
				}
			}
			if failing.sent[1] != `"p1"` {
				t.Errorf("plans asked with %q after the failure; want the held ETag", failing.sent)
			}
		})
	}
}

func TestPlansOutOfShapeKeepThePlansWritten(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	f := &fetcher{body: canned(t), etag: `"e1"`}
	r := refresher(f, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	r.Plans = &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
	_ = r.Refresh(context.Background())
	r.Plans = &plansServer{body: `{"characters":{}}`, etag: `"p2"`}

	_ = r.Refresh(context.Background())

	want := mustParsePlans(t, cannedPlans(t))
	if got := dataLua(t, install); !bytes.Equal(got, withPlans(t, canned(t), &want)) {
		t.Fatalf("Data.lua after plans out of shape =\n%s", got)
	}
}

func TestAServerWithoutPlansWritesNone(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	f := &fetcher{body: canned(t), etag: `"e1"`}
	r := refresher(f, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	r.Plans = &plansServer{body: string(cannedPlans(t)), etag: `"p1"`}
	_ = r.Refresh(context.Background())
	r.Plans = &plansServer{err: server.ErrNoPlans}

	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := dataLua(t, install); !bytes.Equal(got, Lua(mustParse(t, canned(t)))) {
		t.Fatalf("Data.lua from a server without plans =\n%s", got)
	}
}

// manyPlans is one character with n copies of the example's profession, a skill line each.
func manyPlans(t *testing.T, n int) string {
	t.Helper()
	var ex struct {
		Characters []map[string]any `json:"characters"`
	}
	if err := json.Unmarshal(cannedPlans(t), &ex); err != nil {
		t.Fatal(err)
	}
	c := ex.Characters[0]
	prof := c["professions"].([]any)[0].(map[string]any)
	var profs []any
	for i := range n {
		p := maps.Clone(prof)
		p["skillLine"] = i
		profs = append(profs, p)
	}
	c["professions"] = profs
	body, err := json.Marshal(map[string]any{"characters": []any{c}})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestPlansThatWouldTakeTheFileOverItsLimitDoNotHoldThePricesBack(t *testing.T) {
	install, saves := tree(t, map[string]int{"_forever_": 16001})
	f := &fetcher{body: canned(t), etag: `"e1"`}
	r := refresher(f, saves, market, filepath.Join(t.TempDir(), "prices.json"))
	var out bytes.Buffer
	r.Out = &out
	big := manyPlans(t, 2000)
	r.Plans = &plansServer{body: big, etag: `"p1"`}
	p := mustParsePlans(t, []byte(big))
	if n := len(withPlans(t, canned(t), &p)); n <= limits["forever"].data {
		t.Fatalf("fixture: %d bytes, not over the limit", n)
	}

	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := dataLua(t, install); !bytes.Equal(got, Lua(mustParse(t, canned(t)))) {
		t.Fatalf("Data.lua is not the prices without the plans:\n%.300s", got)
	}
	if !strings.Contains(out.String(), "warning: the plans would take the Data.lua") {
		t.Errorf("out = %q", out.String())
	}
}
