package addondata

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// withUnknownFields is body with a field no companion knows in every object, as a newer server may send.
func withUnknownFields(t *testing.T, body []byte) []byte {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	var add func(any)
	add = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for _, x := range v {
				add(x)
			}
			v["zzFuture"] = map[string]any{"n": json.Number("1"), "list": []any{"x"}}
		case []any:
			for _, x := range v {
				add(x)
			}
		}
	}
	add(v)
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func testdataJSON(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// Every answer the companion reads is read the same with fields it does not know in every object, and the
// Data.lua it writes is the same.
func TestEveryAnswerIgnoresFieldsItDoesNotKnow(t *testing.T) {
	prices := func(game, market string) func([]byte) (any, error) {
		return func(b []byte) (any, error) {
			a, err := Parse(b, game, market)
			return Lua(a), err
		}
	}
	for name, tc := range map[string]struct {
		body  []byte
		parse func([]byte) (any, error)
	}{
		"prices":       {testdataJSON(t, "answer.json"), prices("forever", market)},
		"markets":      {testdataJSON(t, "markets.json"), prices("forever", "")},
		"week":         {testdataJSON(t, "week.json"), prices("retail", "")},
		"units":        {testdataJSON(t, "units.json"), prices("retail", "")},
		"supply":       {testdataJSON(t, "supply.json"), prices("retail", "")},
		"day":          {testdataJSON(t, "day.json"), prices("retail", "")},
		"plans":        {testdataJSON(t, "plans.json"), func(b []byte) (any, error) { p, err := ParsePlans(b); return plansPart(&p), err }},
		"candles":      {testdataJSON(t, "candles.json"), func(b []byte) (any, error) { c, err := ParseCandles(b); return candlesPart(&c), err }},
		"shared":       {[]byte(goodShared), func(b []byte) (any, error) { s, err := ParseShared(b); return sharedPart(&s), err }},
		"characters":   {[]byte(goodCharacters), func(b []byte) (any, error) { c, err := ParseCharacters(b); return charactersPart(&c), err }},
		"names wanted": {[]byte(goodNames), func(b []byte) (any, error) { n, err := ParseNamesWanted(b, "frFR"); return namesPart(&n), err }},
	} {
		t.Run(name, func(t *testing.T) {
			want, err := tc.parse(tc.body)
			if err != nil {
				t.Fatal(err)
			}
			got, err := tc.parse(withUnknownFields(t, tc.body))
			if err != nil {
				t.Fatalf("refused with unknown fields: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("with unknown fields:\n%v\nwant\n%v", got, want)
			}
		})
	}
}
