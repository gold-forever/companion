package addondata

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// lua51 is a real Lua 5.1, the language WoW runs: $LUA51, else lua5.1 (ubuntu's package) or lua-5.1
// on PATH. Where LUA51_REQUIRED is set, as in CI's test job, a missing one fails; elsewhere it skips.
func lua51(t *testing.T) string {
	t.Helper()
	candidates := []string{os.Getenv("LUA51"), "lua5.1", "lua-5.1"}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		path, err := exec.LookPath(c)
		if err != nil {
			continue
		}
		out, err := exec.Command(path, "-v").CombinedOutput()
		if err == nil && strings.HasPrefix(string(out), "Lua 5.1") {
			return path
		}
	}
	if os.Getenv("LUA51_REQUIRED") != "" {
		t.Fatal("no Lua 5.1, and LUA51_REQUIRED is set: install lua5.1")
	}
	t.Skip("no Lua 5.1 here: install lua5.1, or build lua-5.1.5 from lua.org and set LUA51 to its lua")
	return ""
}

// distinct hands out numbers never handed out before, so no constant is shared: the worst case for
// Lua's per-function constant table.
type distinct int64

func (d *distinct) next() int64 { *d++; return int64(*d) }

// worstCase is an answer for game at the size limit: markets of marketBytes, more candles than fit, the
// plans of planCharacters characters, a full names wanted list, shared lists and characters, every number
// distinct.
func worstCase(game string, markets, marketBytes, planCharacters int) Answer {
	n := distinct(1_000_000)
	lim := limits[game]
	a := Answer{At: n.next(), Candles: &Candles{}, Plans: &Plans{}}
	for m := range markets {
		key := fmt.Sprintf("%s-m%d", game, m)
		p := Prices{Market: key}
		for size := len(marketPart(p)); size < marketBytes-120; {
			it := Item{ID: n.next(), Value: n.next(), MinBuyout: n.next(), Players: n.next(), ScannedAt: n.next(),
				Week: n.next(), Thin: true, Units: n.next(), Sold: n.next(), HasSold: true, Listed: n.next(), HasListed: true,
				Volatile: true, DayPrice: n.next(), HasDayPrice: true}
			p.Items = append(p.Items, it)
			size += len(marketPart(Prices{Market: key, Items: []Item{it}})) - len(marketPart(Prices{Market: key}))
		}
		a.Markets = append(a.Markets, p)
		mc := MarketCandles{Market: key, From: 1796256000}
		for range lim.data / 400 / markets {
			it := ItemCandles{ItemID: n.next()}
			for range 14 {
				it.Days = append(it.Days, &Candle{n.next(), n.next(), n.next(), n.next(), n.next()})
			}
			mc.Items = append(mc.Items, it)
		}
		a.Candles.Markets = append(a.Candles.Markets, mc)
	}
	a.Plans.List = worstPlans(&n, a.Markets[0].Market, planCharacters)
	a.Names = &NamesWanted{Locale: "enUS"}
	for _, ids := range []*[]int64{&a.Names.Items, &a.Names.Recipes, &a.Names.Quests, &a.Names.Factions, &a.Names.Maps} {
		for range maxWanted {
			*ids = append(*ids, n.next())
		}
	}
	a.Shared = &Shared{At: n.next()}
	for i := range maxShared {
		a.Shared.Lists = append(a.Shared.Lists, SharedItem{ID: strconv.Itoa(i), Edited: n.next(), String: "!GF:" + strings.Repeat("x", 200)})
	}
	a.Characters = &Characters{}
	for i := range 200 {
		a.Characters.List = append(a.Characters.List, Character{Realm: "Realm", Name: fmt.Sprintf("Char%d", i)})
	}
	return a
}

// worstPlans is count characters of two professions on market, 20 steps a route, each with a material
// made with another profession.
func worstPlans(n *distinct, market string, count int) []CharacterPlans {
	route := func() *RoutePlan {
		r := &RoutePlan{To: n.next(), Cost: n.next(), Back: n.next(), Crafts: n.next(), Training: n.next()}
		for range 20 {
			r.Steps = append(r.Steps, PlanStep{From: n.next(), To: n.next(), RecipeID: n.next(), Crafts: n.next(),
				BuyCrafts: n.next(), Back: n.next(), Sold: "week",
				Reagents: []Reagent{{ItemID: n.next(), Count: n.next()}, {ItemID: n.next(), Count: n.next()}},
				MadeWith: []MadeWith{{ItemID: n.next(), Count: n.next(), RecipeID: n.next(), SkillLine: n.next(), Learn: true, On: "Alt"}}})
		}
		return r
	}
	var out []CharacterPlans
	for i := range count {
		c := CharacterPlans{Realm: market, Name: fmt.Sprintf("Plan%d", i), Market: market}
		for range 2 {
			c.Professions = append(c.Professions, ProfessionPlans{SkillLine: n.next(), Skill: n.next(),
				ComputedAt: time.Unix(n.next(), 0), Auction: route(), Vendor: route()})
		}
		out = append(out, c)
	}
	return out
}

// worstCaseFiles is the worst-case Data.lua files, as render writes them, with what Lua reads of each:
// each game's with every market at its budget, whose prices are moved out of the main chunk, and a
// Forever one of one small market, whose candles and plans are.
func worstCaseFiles(t *testing.T) map[string][2]string {
	t.Helper()
	files := map[string][2]string{}
	for _, tc := range []struct {
		name, game                           string
		markets, marketBytes, planCharacters int
	}{
		{"forever", "forever", 4, limits["forever"].market, 10},
		{"retail", "retail", 3, limits["retail"].market, 10},
		{"forever candles and plans", "forever", 1, 100 << 10, 50},
	} {
		a := worstCase(tc.game, tc.markets, tc.marketBytes, tc.planCharacters)
		var warnings strings.Builder
		data, err := (&Refresher{Out: &warnings}).render(tc.game, a)
		if err != nil {
			t.Fatal(err)
		}
		if lim := limits[tc.game].data; len(data) < lim*95/100 || strings.Contains(warnings.String(), "plans") {
			t.Fatalf("the worst case %s is %d bytes, not near the %d-byte limit with its plans\n%s", tc.name, len(data), lim, &warnings)
		}
		path := filepath.Join(t.TempDir(), strings.ReplaceAll(tc.name, " ", "-")+".lua")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("markets %d items %d candles %d plans %d\n", len(a.Markets), items(a),
			strings.Count(string(data), "from=1796256000,d="), len(a.Plans.List))
		files[tc.name] = [2]string{path, want}
	}
	return files
}

func TestTheWorstCaseDataLuaLoadsInLua51(t *testing.T) {
	lua := lua51(t)
	for game, f := range worstCaseFiles(t) {
		out, err := exec.Command(lua, filepath.Join("testdata", "check_lua51.lua"), f[0]).CombinedOutput()
		if err != nil {
			t.Fatalf("Lua 5.1 refuses the worst-case %s Data.lua: %v\n%s", game, err, out)
		}
		if string(out) != f[1] {
			t.Errorf("Lua 5.1 read %s's as %q, want %q", game, out, f[1])
		}
	}
}

func TestTheWorstCaseDataLuaLoadsInLuaJIT(t *testing.T) {
	luajit, err := exec.LookPath("luajit")
	if err != nil {
		t.Skip("no luajit here")
	}
	for game, f := range worstCaseFiles(t) {
		out, err := exec.Command(luajit, filepath.Join("testdata", "check_lua51.lua"), f[0]).CombinedOutput()
		if err != nil || string(out) != f[1] {
			t.Errorf("LuaJIT read the worst-case %s Data.lua as %q (%v), want %q", game, out, err, f[1])
		}
	}
}

// Every function of the worst-case files holds under Lua 5.1's 262,143 constants, counted without a Lua.
func TestEveryFunctionOfTheWorstCaseHoldsFewerLiteralsThanLua51Allows(t *testing.T) {
	const lua51Constants = 1<<18 - 1
	var all strings.Builder
	defer func() {
		for _, table := range []string{fieldMarkets, fieldCandles, fieldPlans} {
			if !strings.Contains(all.String(), fmt.Sprintf("end f(%s.%s[", dataGlobal, table)) {
				t.Errorf("no worst case moves the %s out of the main chunk", table)
			}
		}
	}()
	for game, f := range worstCaseFiles(t) {
		data, err := os.ReadFile(f[0])
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
		parts := strings.Split(string(data), "do local function f(t)\n")
		if len(parts) < 2 {
			t.Errorf("%s: nothing moved out of the main chunk", game)
		}
		if n := literals(parts[0]); n > lua51Constants*3/4 {
			t.Errorf("%s: the main chunk holds %d literals", game, n)
		}
		for i, part := range parts[1:] {
			// Not the local t that starts each line; the budget, and the function's end and call: end, f,
			// its table and key, end.
			if n := literals(part) - strings.Count("\n"+part, "\n  t["); n > literalBudget+5 {
				t.Errorf("%s: function %d holds %d literals, over the %d budget", game, i+1, n, literalBudget)
			}
		}
	}
}
