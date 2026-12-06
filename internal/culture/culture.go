// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package culture is the number and date data of the cultures FORMAT and PARSE take, read from SQL Server 2022: names, separators, group sizes and the standard patterns of each culture its oracle tells apart.
package culture

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

// Numbers is the number format of a culture: the separators, the sizes of the groups (the last repeats unless a 0 ends the list), the sign, and the pattern of a negative number written n, with - for the sign.
type Numbers struct {
	Dec    string `json:"dec"`
	Grp    string `json:"grp"`
	Sizes  []int  `json:"sizes"`
	Neg    string `json:"neg"`
	NegPat string `json:"negPat"`
	Digits int    `json:"digits"`
	Mille  string `json:"mille"`
}

// Amount is the currency or the percent format of a culture; its patterns are written n for the number, the symbol as it is, - for the sign.
type Amount struct {
	Digits int    `json:"digits"`
	Dec    string `json:"dec"`
	Grp    string `json:"grp"`
	Sizes  []int  `json:"sizes"`
	Sym    string `json:"sym"`
	Pos    string `json:"pos"`
	Negate string `json:"neg"`
}

// Names is what a culture calls the months and the days, its AM and PM, its separators and its era (EraAlt is a second spelling of it that a text may use); Cal names its calendar where it is not the Gregorian one (the months are the months of that calendar).
type Names struct {
	Months        []string `json:"months"`
	MonthsAbbr    []string `json:"monthsAbbr"`
	MonthsGen     []string `json:"monthsGen"`
	MonthsAbbrGen []string `json:"monthsAbbrGen"`
	Days          []string `json:"days"`
	DaysAbbr      []string `json:"daysAbbr"`
	AM            string   `json:"am"`
	PM            string   `json:"pm"`
	DateSep       string   `json:"dateSep"`
	TimeSep       string   `json:"timeSep"`
	Era           string   `json:"era"`
	EraAlt        string   `json:"eraAlt,omitempty"`
	Cal           string   `json:"cal"`
}

// Patterns are the standard date and time patterns of a culture, in .NET's custom format language.
type Patterns struct {
	ShortDate string `json:"d"`
	LongDate  string `json:"D"`
	ShortTime string `json:"t"`
	LongTime  string `json:"T"`
	MonthDay  string `json:"M"`
	YearMonth string `json:"Y"`
}

// Culture is one culture of the table.
type Culture struct {
	Name  string
	Num   Numbers
	Cur   Amount
	Pct   Amount
	Names Names
	Pat   Patterns
	Cal   Calendar
}

type table struct {
	Num         []Numbers         `json:"num"`
	Cur         []Amount          `json:"cur"`
	Pct         []Amount          `json:"pct"`
	Names       []Names           `json:"names"`
	Pat         []Patterns        `json:"pat"`
	Cultures    map[string][5]int `json:"cultures"`
	Fake        map[string][5]int `json:"fake"`
	Regions     map[string]string `json:"regions"`
	Invariant   [5]int            `json:"invariant"`
	Unsupported []string          `json:"unsupported"`
}

//go:embed cultures.json
var data []byte

var (
	once  sync.Once
	tab   table
	cache sync.Map
)

func load() {
	once.Do(func() {
		if err := json.Unmarshal(data, &tab); err != nil {
			panic("culture table: " + err.Error())
		}
	})
}

func build(name string, ix [5]int) *Culture {
	return &Culture{Name: name, Num: tab.Num[ix[0]], Cur: tab.Cur[ix[1]], Pct: tab.Pct[ix[2]], Names: tab.Names[ix[3]], Pat: tab.Pat[ix[4]], Cal: calendarOf(tab.Names[ix[3]].Cal)}
}

// Invariant is the culture of a name the table has no data for, which SQL Server answers with its invariant data.
func Invariant() *Culture {
	load()
	return build("", tab.Invariant)
}

// Default is the culture of a session in us_english, the culture of a FORMAT with no culture argument.
func Default() *Culture {
	c, _ := Lookup("en-US")
	return c
}

func isAlphanumeric(p string) bool {
	for _, r := range p {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return p != ""
}

func isLetters(p string) bool {
	for _, r := range p {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return p != ""
}

func isDigits(p string) bool {
	for _, r := range p {
		if r < '0' || r > '9' {
			return false
		}
	}
	return p != ""
}

// WellFormed is whether SQL Server takes the text as a culture name at all, as read from its answers: subtags of up to eight letters and digits, a language of two or three letters, then an optional script of four letters, an optional region of two letters or three digits, and what follows a region freely or, with no region, a letter that opens an extension with a subtag after it; a lone letter before a hyphen is a private use tag.
func WellFormed(tag string) bool {
	parts := strings.Split(tag, "-")
	for _, p := range parts {
		if len(p) > 8 || !isAlphanumeric(p) {
			return false
		}
	}
	lang := parts[0]
	if len(lang) == 1 && isLetters(lang) && len(parts) > 1 {
		return true
	}
	if len(lang) < 2 || len(lang) > 3 || !isLetters(lang) {
		return false
	}
	rest := parts[1:]
	if len(rest) > 0 && len(rest[0]) == 4 && isLetters(rest[0]) {
		rest = rest[1:]
	}
	switch {
	case len(rest) == 0:
		return true
	case len(rest[0]) == 2 && isLetters(rest[0]), len(rest[0]) == 3 && isDigits(rest[0]):
		return true
	}
	return len(rest[0]) == 1 && isLetters(rest[0]) && len(rest) > 1
}

// Lookup is the culture of a tag: the longest prefix of it the table holds, else the invariant data; ok is false for a name SQL Server refuses (error 9818) and for a culture whose calendar the table does not hold.
func Lookup(tag string) (*Culture, bool) {
	load()
	if !WellFormed(tag) {
		return nil, false
	}
	key := strings.ToLower(tag)
	if v, hit := cache.Load(key); hit {
		c, _ := v.(*Culture)
		return c, c != nil
	}
	c, ok := lookup(key)
	cache.Store(key, c)
	return c, ok
}

func isRegion(s string) bool {
	if len(s) == 3 {
		return s[0] >= '0' && s[0] <= '9'
	}
	return len(s) == 2
}

// lookup walks a tag from its whole to its language. A tag the table holds is its entry; a language and a region it does not hold together are the language's data with the region's currency symbol, as SQL Server builds a culture it has no entry for; a region it does not know leaves the symbol of no currency.
func lookup(key string) (*Culture, bool) {
	parts := strings.Split(key, "-")
	for n := len(parts); n > 0; n-- {
		k := strings.Join(parts[:n], "-")
		if slices.Contains(tab.Unsupported, k) {
			return nil, false
		}
		if ix, found := tab.Cultures[k]; found {
			return build(k, ix), true
		}
		if n > 1 && isRegion(parts[n-1]) {
			if ix, found := tab.Fake[strings.Join(parts[:n-1], "-")]; found {
				c := build(k, ix)
				if sym, known := tab.Regions[parts[n-1]]; known {
					c.Cur.Pos, c.Cur.Negate = strings.ReplaceAll(c.Cur.Pos, "¤", sym), strings.ReplaceAll(c.Cur.Negate, "¤", sym)
					c.Cur.Sym = sym
				}
				return c, true
			}
		}
	}
	return Invariant(), true
}
