package addondata

import (
	"bytes"
)

// recordOut keeps each entry a part writes, as the part writes it.
type recordOut struct{ list []string }

func (o *recordOut) raw(string)        {}
func (o *recordOut) entry(_, s string) { o.list = append(o.list, s) }

func writtenEntries(write func(luaOut)) []string {
	var o recordOut
	write(&o)
	return o.list
}

// holds says whether data holds entry s, in the main chunk or moved out of it.
func holds(data []byte, s string) bool {
	return bytes.Contains(data, []byte(moved(s))) || bytes.Contains(data, []byte(s))
}
