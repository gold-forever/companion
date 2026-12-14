package addondata

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// PlansFetcher gets each of the account's characters' levelling plans and their ETag,
// server.ErrNotModified when etag is still current, or server.ErrNoPlans from a server without them;
// server.Client is the real one.
type PlansFetcher interface {
	Plans(ctx context.Context, etag string) ([]byte, string, error)
}

// Plans is each of the account's characters' own levelling plans, both routes, for the addon's Path tab
// (gf design 018 decisions 9–11), in the server's order. Skipped counts the characters left out: of a
// game the companion does not know, with a name it cannot write, or named twice.
type Plans struct {
	List    []CharacterPlans
	Skipped int
}

// CharacterPlans is one character's plans, a profession each, priced on its market.
type CharacterPlans struct {
	Game        string            `json:"game"`
	Realm       string            `json:"realm"`
	Name        string            `json:"name"`
	Market      string            `json:"market"`
	Professions []ProfessionPlans `json:"professions"`
}

// ProfessionPlans is one profession's path from the character's skill, on the auction and the vendor
// route.
type ProfessionPlans struct {
	SkillLine  int64      `json:"skillLine"`
	Skill      int64      `json:"skill"`
	ComputedAt time.Time  `json:"computedAt"`
	ScannedAt  *time.Time `json:"scannedAt"`
	Auction    *RoutePlan `json:"auction"`
	Vendor     *RoutePlan `json:"vendor"`
}

// RoutePlan is one route's path; copper as whole numbers.
type RoutePlan struct {
	To            int64      `json:"to"`
	Cost          int64      `json:"cost"`
	Back          int64      `json:"back"`
	Crafts        int64      `json:"crafts"`
	Training      int64      `json:"training"`
	UnpricedSteps *int64     `json:"unpricedSteps"`
	Gaps          []SkillGap `json:"gaps"`
	Steps         []PlanStep `json:"steps"`
	Ranks         []PlanRank `json:"ranks"`
	RecipesToBuy  []PlanBuy  `json:"recipesToBuy"`
	Trainers      []Trainer  `json:"trainers"`
}

// SkillGap is a skill range no recipe covers.
type SkillGap struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// PlanStep is one recipe crafted over a skill range.
type PlanStep struct {
	From         int64      `json:"from"`
	To           int64      `json:"to"`
	RecipeID     int64      `json:"recipeId"`
	ItemID       *int64     `json:"itemId"`
	Crafts       int64      `json:"crafts"`
	BuyCrafts    int64      `json:"buyCrafts"`
	Reagents     []Reagent  `json:"reagents"`
	Cost         *int64     `json:"cost"`
	Back         int64      `json:"back"`
	Sold         string     `json:"sold"`
	PerWeek      *int64     `json:"perWeek"`
	Learn        bool       `json:"learn"`
	TrainingCost *int64     `json:"trainingCost"`
	Buy          *Purchase  `json:"buy"`
	Tool         bool       `json:"tool"`
	BuyTools     []Purchase `json:"buyTools"`
	MadeWith     []MadeWith `json:"madeWith"`
}

// Reagent is one craft's need of an item.
type Reagent struct {
	ItemID int64 `json:"itemId"`
	Count  int64 `json:"count"`
}

// MadeWith is a step's material made with another profession: Count whole units for the step's
// buyCrafts, made by recipe RecipeID of profession SkillLine, by the alt On of the same realm or, when
// On is "", by the character itself, and learned from a trainer first when Learn.
type MadeWith struct {
	ItemID    int64  `json:"itemId"`
	Count     int64  `json:"count"`
	RecipeID  int64  `json:"recipeId"`
	SkillLine int64  `json:"skillLine"`
	Learn     bool   `json:"learn"`
	On        string `json:"on"`
}

// Purchase is a recipe or tool bought, from a vendor or on the auction house.
type Purchase struct {
	ItemID int64 `json:"itemId"`
	Price  int64 `json:"price"`
	Vendor bool  `json:"vendor"`
}

// PlanRank is a rank to train on the way.
type PlanRank struct {
	Rank  string `json:"rank"`
	At    int64  `json:"at"`
	Cost  *int64 `json:"cost"`
	Level *int64 `json:"level"`
}

// PlanBuy is a recipe the path buys rather than trains.
type PlanBuy struct {
	RecipeID int64 `json:"recipeId"`
	At       int64 `json:"at"`
	ItemID   int64 `json:"itemId"`
	Price    int64 `json:"price"`
	Vendor   bool  `json:"vendor"`
}

// Trainer is a profession trainer, at x and y percent of UI map Map when they are known.
type Trainer struct {
	NPCID int64    `json:"npcId"`
	Map   *int64   `json:"map"`
	X     *float64 `json:"x"`
	Y     *float64 `json:"y"`
}

// The state file's entry for the account's plans, beside the games'.
const plansKey = "plans"

// The most characters the plans may hold, as the list of characters.
const maxPlanCharacters = maxCharacters

// The longest rank or market key to write, in bytes.
const maxWordBytes = 64

// The values a step's sold takes.
var soldValues = []string{"week", "part", "none"}

type rawPlans struct {
	Characters json.RawMessage `json:"characters"`
}

// ParsePlans checks the server's plans: an array of at most maxPlanCharacters characters, each with a
// string game, realm, name and market and an array of professions, each with both routes. Any field
// out of shape refuses all of it; a character of another game, with a name it cannot write, or named
// twice is only skipped.
func ParsePlans(body []byte) (Plans, error) {
	var raw rawPlans
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&raw); err != nil {
		return Plans{}, fmt.Errorf("not plans: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return Plans{}, errors.New("not plans: data after them")
	}
	var items []json.RawMessage
	if !bytes.HasPrefix(raw.Characters, []byte("[")) || json.Unmarshal(raw.Characters, &items) != nil {
		return Plans{}, errors.New("plans: characters not an array")
	}
	if len(items) > maxPlanCharacters {
		return Plans{}, fmt.Errorf("plans: %d characters, over %d", len(items), maxPlanCharacters)
	}
	var p Plans
	for i, item := range items {
		c, err := parseCharacterPlans(item)
		if err != nil {
			return Plans{}, fmt.Errorf("plans of character %d: %w", i, err)
		}
		switch {
		case !slices.Contains(games, c.Game) || !writable(c.Name) || !realmWritable(c.Realm) || p.holds(c):
			p.Skipped++
		default:
			p.List = append(p.List, c)
		}
	}
	return p, nil
}

// parseCharacterPlans reads one character's plans and checks what Data.lua writes of them as text.
func parseCharacterPlans(item json.RawMessage) (CharacterPlans, error) {
	var c CharacterPlans
	present := struct {
		Game, Realm, Name, Market *string
		Professions               *json.RawMessage
	}{}
	if !bytes.HasPrefix(item, []byte("{")) || json.Unmarshal(item, &present) != nil ||
		present.Game == nil || present.Realm == nil || present.Name == nil || present.Market == nil || present.Professions == nil {
		return c, errors.New("not an object of a game, realm, name, market and professions")
	}
	if err := json.Unmarshal(item, &c); err != nil {
		return c, err
	}
	if !word(c.Market) {
		return c, errors.New("a market key it cannot write")
	}
	for _, prof := range c.Professions {
		if err := prof.check(); err != nil {
			return c, fmt.Errorf("skill line %d: %w", prof.SkillLine, err)
		}
	}
	return c, nil
}

func (prof ProfessionPlans) check() error {
	if prof.ComputedAt.IsZero() || prof.Auction == nil || prof.Vendor == nil {
		return errors.New("no computedAt or not both routes")
	}
	return errors.Join(prof.Auction.check(), prof.Vendor.check())
}

func (r *RoutePlan) check() error {
	for _, s := range r.Steps {
		if !slices.Contains(soldValues, s.Sold) {
			return fmt.Errorf("a step sold %q", s.Sold)
		}
	}
	for _, rk := range r.Ranks {
		if !word(rk.Rank) {
			return fmt.Errorf("a rank %q", rk.Rank)
		}
	}
	for _, t := range r.Trainers {
		if !onMap(t.X) || !onMap(t.Y) {
			return fmt.Errorf("trainer %d off its map", t.NPCID)
		}
	}
	return nil
}

// word says whether s is a short printable ASCII word: a market key or a rank.
func word(s string) bool {
	return s != "" && len(s) <= maxWordBytes && !strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII || unicode.IsControl(r) })
}

// realmWritable is writable, but a Forever realm is "".
func realmWritable(s string) bool { return s == "" || writable(s) }

// onMap says whether a coordinate is absent or a percent of the map.
func onMap(v *float64) bool { return v == nil || (*v >= 0 && *v <= 100) }

func (p *Plans) holds(c CharacterPlans) bool {
	return slices.ContainsFunc(p.List, func(h CharacterPlans) bool {
		return h.Game == c.Game && h.Realm == c.Realm && h.Name == c.Name
	})
}

// note is what the companion's log says once of plans received with characters left out.
func (p Plans) note() string {
	if p.Skipped == 0 {
		return ""
	}
	return fmt.Sprintf("left out the plans of %d character(s) of another game, with an unusable name, or named twice", p.Skipped)
}

// in is the plans of game's characters only, empty when it has none; nil for no plans.
func (p *Plans) in(game string) *Plans {
	if p == nil {
		return nil
	}
	out := &Plans{}
	for _, c := range p.List {
		if c.Game == game {
			out.List = append(out.List, c)
		}
	}
	return out
}

// plansPart is the plans entry of Data.lua: realm, then name, then skill line; empty for none.
func plansPart(p *Plans) string {
	var o plainOut
	writePlans(&o, p)
	return o.String()
}

func writePlans(o luaOut, p *Plans) {
	if p == nil {
		return
	}
	o.raw(fmt.Sprintf("  %s = {\n", fieldPlans))
	var realms []string
	for _, c := range p.List {
		if !slices.Contains(realms, c.Realm) {
			realms = append(realms, c.Realm)
		}
	}
	for _, realm := range realms {
		o.raw(fmt.Sprintf("    [%s] = {\n", quote(realm)))
		target := fmt.Sprintf("%s.%s[%s]", dataGlobal, fieldPlans, quote(realm))
		for _, c := range p.List {
			if c.Realm == realm {
				var b strings.Builder
				writeCharacterPlans(&b, c)
				o.entry(target, b.String())
			}
		}
		o.raw("    },\n")
	}
	o.raw("  },\n")
}

func writeCharacterPlans(b *strings.Builder, c CharacterPlans) {
	fmt.Fprintf(b, "      [%s] = { %s = %s, %s = {\n", quote(c.Name), fieldMarket, quote(c.Market), fieldProfessions)
	for _, prof := range c.Professions {
		fmt.Fprintf(b, "        [%d] = { skill=%d,computedAt=%d", prof.SkillLine, prof.Skill, prof.ComputedAt.Unix())
		if prof.ScannedAt != nil {
			fmt.Fprintf(b, ",scannedAt=%d", prof.ScannedAt.Unix())
		}
		b.WriteString(",\n")
		writeRoute(b, "auction", prof.Auction)
		writeRoute(b, "vendor", prof.Vendor)
		b.WriteString("        },\n")
	}
	b.WriteString("      } },\n")
}

// writeRoute writes a route's totals on one line, then each step on its own.
func writeRoute(b *strings.Builder, name string, r *RoutePlan) {
	fmt.Fprintf(b, "          %s = { to=%d,cost=%d,back=%d,crafts=%d,training=%d", name, r.To, r.Cost, r.Back, r.Crafts, r.Training)
	optInt(b, "unpricedSteps", r.UnpricedSteps)
	if r.Gaps != nil {
		luaList(b, "gaps", r.Gaps, func(b *strings.Builder, g SkillGap) { fmt.Fprintf(b, "{from=%d,to=%d}", g.From, g.To) })
	}
	if r.Ranks != nil {
		luaList(b, "ranks", r.Ranks, writeRank)
	}
	if r.RecipesToBuy != nil {
		luaList(b, "recipesToBuy", r.RecipesToBuy, writeRecipeToBuy)
	}
	if r.Trainers != nil {
		luaList(b, "trainers", r.Trainers, writeTrainer)
	}
	b.WriteString(",steps={\n")
	for _, s := range r.Steps {
		b.WriteString("            ")
		writeStep(b, s)
		b.WriteString(",\n")
	}
	b.WriteString("          } },\n")
}

func writeStep(b *strings.Builder, s PlanStep) {
	fmt.Fprintf(b, "{from=%d,to=%d,recipeId=%d", s.From, s.To, s.RecipeID)
	optInt(b, "itemId", s.ItemID)
	fmt.Fprintf(b, ",crafts=%d,buyCrafts=%d", s.Crafts, s.BuyCrafts)
	luaList(b, "reagents", s.Reagents, func(b *strings.Builder, r Reagent) { fmt.Fprintf(b, "{itemId=%d,count=%d}", r.ItemID, r.Count) })
	optInt(b, "cost", s.Cost)
	fmt.Fprintf(b, ",back=%d,sold=%s", s.Back, quote(s.Sold))
	optInt(b, "perWeek", s.PerWeek)
	optTrue(b, "learn", s.Learn)
	optInt(b, "trainingCost", s.TrainingCost)
	if s.Buy != nil {
		b.WriteString(",buy=")
		writePurchase(b, *s.Buy)
	}
	optTrue(b, "tool", s.Tool)
	if s.BuyTools != nil {
		luaList(b, "buyTools", s.BuyTools, writePurchase)
	}
	if s.MadeWith != nil {
		luaList(b, "madeWith", s.MadeWith, writeMadeWith)
	}
	b.WriteString("}")
}

func writeMadeWith(b *strings.Builder, m MadeWith) {
	fmt.Fprintf(b, "{itemId=%d,count=%d,recipeId=%d,skillLine=%d", m.ItemID, m.Count, m.RecipeID, m.SkillLine)
	optTrue(b, "learn", m.Learn)
	if m.On != "" {
		b.WriteString(",on=" + quote(m.On))
	}
	b.WriteString("}")
}

func writePurchase(b *strings.Builder, p Purchase) {
	fmt.Fprintf(b, "{itemId=%d,price=%d", p.ItemID, p.Price)
	optTrue(b, "vendor", p.Vendor)
	b.WriteString("}")
}

func writeRank(b *strings.Builder, r PlanRank) {
	fmt.Fprintf(b, "{rank=%s,at=%d", quote(r.Rank), r.At)
	optInt(b, "cost", r.Cost)
	optInt(b, "level", r.Level)
	b.WriteString("}")
}

func writeRecipeToBuy(b *strings.Builder, r PlanBuy) {
	fmt.Fprintf(b, "{recipeId=%d,at=%d,itemId=%d,price=%d", r.RecipeID, r.At, r.ItemID, r.Price)
	optTrue(b, "vendor", r.Vendor)
	b.WriteString("}")
}

func writeTrainer(b *strings.Builder, t Trainer) {
	fmt.Fprintf(b, "{npcId=%d", t.NPCID)
	optInt(b, "map", t.Map)
	optFloat(b, "x", t.X)
	optFloat(b, "y", t.Y)
	b.WriteString("}")
}

// luaList writes ",key={a,b,...}" with each element written by one.
func luaList[T any](b *strings.Builder, key string, items []T, one func(*strings.Builder, T)) {
	fmt.Fprintf(b, ",%s={", key)
	for i, it := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		one(b, it)
	}
	b.WriteString("}")
}

func optInt(b *strings.Builder, key string, v *int64) {
	if v != nil {
		fmt.Fprintf(b, ",%s=%d", key, *v)
	}
}

func optTrue(b *strings.Builder, key string, v bool) {
	if v {
		fmt.Fprintf(b, ",%s=true", key)
	}
}

// optFloat writes a map coordinate in its shortest decimal form, which Lua reads back as the same number.
func optFloat(b *strings.Builder, key string, v *float64) {
	if v != nil && !math.IsNaN(*v) {
		fmt.Fprintf(b, ",%s=%s", key, strconv.FormatFloat(*v, 'f', -1, 64))
	}
}

// plansDigest stands for the plans entry in the state file, which would otherwise hold it whole; empty
// for none.
func plansDigest(p *Plans) string { return digest(plansPart(p)) }

// digest stands for a part of Data.lua in the state file; empty for an empty part, one not written.
func digest(part string) string {
	if part == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(part))
	return hex.EncodeToString(sum[:])
}
