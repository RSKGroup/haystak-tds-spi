// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "strings"

// itemEnds are the words that stand after a select list or after an item of one in place of a comma.
var itemEnds = map[string]bool{
	"FROM": true, "INTO": true, "WHERE": true, "GROUP": true, "ORDER": true, "HAVING": true,
	"UNION": true, "EXCEPT": true, "INTERSECT": true, "FOR": true, "OPTION": true,
}

// CastSelectItems writes each variable of types that stands by itself as an item of a select list (SELECT @d, SELECT @d AS x, SELECT @d x, SELECT x = @d, SELECT TOP 1 @d, SELECT a, @d FROM t) as CAST(@d AS type), so the column the statement answers has that type; a variable anywhere else is left as written. types is the type of each variable by its lower-case name without the at sign.
func CastSelectItems(sql string, types map[string]string) string {
	ws := words(sql)
	inList := map[int]bool{}
	var b strings.Builder
	last := 0
	for i, w := range ws {
		for d := range inList {
			if d > w.depth {
				delete(inList, d)
			}
		}
		u := strings.ToUpper(w.text)
		switch {
		case u == "SELECT":
			inList[w.depth] = true
		case itemEnds[u] || leadWords[u]:
			inList[w.depth] = false
		}
		if !strings.HasPrefix(w.text, "@") || !inList[w.depth] {
			continue
		}
		typ := types[strings.ToLower(w.text[1:])]
		if typ == "" || !startsItem(sql, ws, i) || !endsItem(sql, ws, i) {
			continue
		}
		b.WriteString(sql[last:w.at])
		b.WriteString("CAST(" + w.text + " AS " + typ + ")")
		last = w.end
	}
	b.WriteString(sql[last:])
	return b.String()
}

// startsItem is whether ws[i] follows the word that opens a select list, the count of its TOP, a comma of it, or the name an item is given with an equals sign.
func startsItem(sql string, ws []word, i int) bool {
	if ws[i].comma || followsTop(ws, i) {
		return true
	}
	switch strings.ToUpper(ws[i-1].text) {
	case "SELECT", "DISTINCT", "ALL":
		return true
	}
	return namesItem(sql, ws, i)
}

// followsTop is whether ws[i] follows TOP and its count, which is a number or an expression in parentheses.
func followsTop(ws []word, i int) bool {
	k := i - 1
	for k > 0 && ws[k].depth > ws[i].depth {
		k--
	}
	if k < i-1 {
		return strings.EqualFold(ws[k].text, "TOP")
	}
	return k >= 1 && strings.Trim(ws[k].text, "0123456789") == "" && strings.EqualFold(ws[k-1].text, "TOP")
}

// namesItem is whether ws[i] follows a name and an equals sign that start an item (asof = @p).
func namesItem(sql string, ws []word, i int) bool {
	name := ws[i-1]
	if c := name.text[0]; c != '[' && c != '_' && !isLetter(c) {
		return false
	}
	return strings.TrimSpace(sql[name.end:ws[i].at]) == "=" && startsItem(sql, ws, i-1)
}

// endsItem is whether nothing but a name, a comma, a closing parenthesis or the end of the select list follows ws[i].
func endsItem(sql string, ws []word, i int) bool {
	end := aliasEnd(sql, ws[i].end)
	j := i + 1
	for j < len(ws) && ws[j].at < end {
		j++
	}
	if j >= len(ws) {
		return strings.Trim(sql[end:], " \t\r\n,);") == ""
	}
	gap := sql[end:ws[j].at]
	if strings.Trim(gap, " \t\r\n,);") != "" {
		return false
	}
	u := strings.ToUpper(ws[j].text)
	return strings.ContainsAny(gap, ",);") || itemEnds[u] || leadWords[u]
}

// aliasEnd is where the name given to the item that ends at pos ends, whether it is given with AS or not and whether it is bare, in brackets or in quotes; pos when the item has none.
func aliasEnd(sql string, pos int) int {
	p := skipSpace(sql, pos)
	given := false
	if q := p + 2; q <= len(sql) && strings.EqualFold(sql[p:q], "AS") && (q == len(sql) || !isNamePart(sql[q])) {
		p, given = skipSpace(sql, q), true
	}
	if p >= len(sql) {
		return pos
	}
	switch c := sql[p]; {
	case c == '\'':
		return skipString(sql, p)
	case c == '"':
		if j := strings.IndexByte(sql[p+1:], '"'); j >= 0 {
			return p + j + 2
		}
	case c == '[':
		return skipBracket(sql, p)
	case c == '_' || isLetter(c):
		q := p
		for q < len(sql) && isNamePart(sql[q]) {
			q++
		}
		if u := strings.ToUpper(sql[p:q]); given || (!itemEnds[u] && !leadWords[u]) {
			return q
		}
	}
	return pos
}
