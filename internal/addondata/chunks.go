package addondata

import (
	"fmt"
	"strings"
)

// Lua 5.1, which WoW runs, refuses a function of more than 262,143 constants, and a Data.lua at its
// byte limit holds more distinct numbers than that. So the main chunk holds the table up to
// literalBudget literals, and the keyed entries past it are assigned in functions of their own, each
// under the budget, leaving the same table:
//
//	do local function f(t)
//	  t[2589] = { 1234, 1100, 7, 1796256000 }
//	end f(GoldForever_Prices.markets["forever-EU-normal-horde"]) end
//
// A literal is counted wherever written, shared or not, so the count only overstates. The entries never
// moved (shared, characters, namesWanted) are bounded at about 25,000 literals, which leaves the main
// chunk far under Lua's limit; LuaJIT's are higher.
const literalBudget = 1 << 16

// luaOut takes Data.lua's text: raw for the table's frame, entry for one keyed entry, "[key] = value"
// indented and ended with ",\n", of the table that the Lua expression target names.
type luaOut interface {
	raw(s string)
	entry(target, s string)
}

// plainOut writes every entry in place: a part as one constructor, as its size and digest are taken.
type plainOut struct{ strings.Builder }

func (o *plainOut) raw(s string)      { o.WriteString(s) }
func (o *plainOut) entry(_, s string) { o.WriteString(s) }

// chunkedOut writes the main chunk's table into head until it holds literalBudget literals, then every
// later entry into tail: one function per run of entries of a table, of literalBudget literals at most.
type chunkedOut struct {
	head, tail strings.Builder
	headLits   int
	moving     bool
	target     string // the open function's table; "" for none open
	tailLits   int
}

func (o *chunkedOut) raw(s string) {
	o.headLits += literals(s)
	o.head.WriteString(s)
}

func (o *chunkedOut) entry(target, s string) {
	n := literals(s)
	if !o.moving && o.headLits+n <= literalBudget {
		o.raw(s)
		return
	}
	o.moving = true
	if o.target != target || o.tailLits+n > literalBudget {
		o.close()
		o.target, o.tailLits = target, 0
		o.tail.WriteString("do local function f(t)\n")
	}
	o.tailLits += n
	o.tail.WriteString(moved(s))
}

// moved is entry s as a function's assignment to its table t.
func moved(s string) string {
	return "  t" + strings.TrimSuffix(strings.TrimLeft(s, " "), ",\n") + "\n"
}

// close ends the open function and calls it on its table.
func (o *chunkedOut) close() {
	if o.target != "" {
		fmt.Fprintf(&o.tail, "end f(%s) end\n", o.target)
	}
	o.target = ""
}

// bytes is the whole file: the main chunk's table, then the functions that fill it further.
func (o *chunkedOut) bytes() []byte {
	o.close()
	return []byte(o.head.String() + o.tail.String())
}

// literals counts s's numbers, quoted strings and names, each a constant at most.
func literals(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' {
					i++
				}
			}
			n++
		case isWordByte(c):
			for i+1 < len(s) && isWordByte(s[i+1]) {
				i++
			}
			n++
		}
	}
	return n
}

func isWordByte(c byte) bool {
	return c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
