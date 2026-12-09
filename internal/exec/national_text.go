// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/internal/units"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// nationalTextFunc is CHARINDEX, PATINDEX, REPLACE and NULLIF of texts an nvarchar is one of, which SQL Server finds equal by the Windows rules: a letter that stands for two (ae and its ligature, ss and the sharp s) is found as the two, and a match begins and ends on a whole character. ok is false for any other call and where an argument is NULL or no text, which the plain function answers. The arguments are already evaluated.
func nationalTextFunc(ve *tds.ValueExpr, args []any, env *Env) (any, bool) {
	switch ve.Func {
	case "CHARINDEX":
		if len(args) != 2 && len(args) != 3 {
			return nil, false
		}
	case "PATINDEX", "NULLIF":
		if len(args) != 2 {
			return nil, false
		}
	case "REPLACE":
		if len(args) != 3 {
			return nil, false
		}
	default:
		return nil, false
	}
	texts := make([]string, 0, 3)
	for i, a := range args {
		if ve.Func == "CHARINDEX" && i == 2 {
			break
		}
		s, ok := a.(string)
		if !ok {
			return nil, false
		}
		texts = append(texts, s)
	}
	if !isNationalType(env.typeOf(ve.Args[0])) && !isNationalType(env.typeOf(ve.Args[1])) {
		return nil, false
	}
	switch ve.Func {
	case "CHARINDEX":
		start := int64(1)
		if len(args) == 3 {
			n, ok := toInt(args[2])
			if !ok {
				return nil, false
			}
			start = n
		}
		return nationalCharIndex(texts[0], texts[1], start), true
	case "PATINDEX":
		return nationalPatIndex(texts[0], texts[1]), true
	case "REPLACE":
		return nationalReplace(texts[0], texts[1], texts[2]), true
	}
	if fold.EqualKind(texts[0], texts[1], fold.National) {
		return nil, true
	}
	return texts[0], true
}

// nationalCharIndex is CHARINDEX(find, s, start) of nvarchar texts: the 1-based position, in UTF-16 units, of the first whole characters of s from start on that weigh what find does.
func nationalCharIndex(find, s string, start int64) int64 {
	if start < 1 {
		start = 1
	}
	us := fold.Units(s)
	off, _ := units.Offset(s, int(start-1)) // start counts UTF-16 units: the search begins at the first whole character from there
	from := len(us)
	for k, u := range us {
		if u.Off >= off {
			from = k
			break
		}
	}
	first, _, ok := fold.Search(us, from, fold.Weights(fold.Units(find)))
	if !ok {
		return 0
	}
	return int64(units.Len(s[:us[first].Off])) + 1
}

// nationalReplace is REPLACE(s, find, repl) of nvarchar texts: every match of find in s, left to right and apart, is replaced by repl.
func nationalReplace(s, find, repl string) string {
	us := fold.Units(s)
	ws := fold.Weights(fold.Units(find))
	var b strings.Builder
	pos, from := 0, 0
	for {
		first, last, ok := fold.Search(us, from, ws)
		if !ok {
			break
		}
		b.WriteString(s[pos:us[first].Off])
		b.WriteString(repl)
		pos, from = us[last].End, last+1
	}
	b.WriteString(s[pos:])
	return b.String()
}

// nationalPatIndex is PATINDEX(pattern, s) of nvarchar texts: the 1-based position, in UTF-16 units, of the first character the pattern's text begins at and ends with the text's end; a pattern with no % before it begins at the first.
func nationalPatIndex(pattern, s string) int64 {
	items, _ := parseNationalLike([]rune(pattern), 0)
	anywhere := false
	for len(items) > 0 && items[0].kind == '%' {
		items, anywhere = items[1:], true
	}
	if anywhere && len(items) == 0 {
		return 1 // a pattern of % alone ends anywhere
	}
	var us []fold.Unit
	for _, u := range fold.Units(s) {
		if u.N > 0 {
			us = append(us, u)
		}
	}
	in := func(c, lo, hi rune) bool { return inRange(c, lo, hi, false, collNone, true) }
	for i := 0; i <= len(us); i++ {
		if matchNationalLike(us[i:], items, in) {
			if i == len(us) {
				return int64(units.Len(s)) + 1
			}
			return int64(units.Len(s[:us[i].Off])) + 1
		}
		if !anywhere {
			break
		}
	}
	return 0
}
