// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "strings"

// itemEnds are the words that stand after a select list or after an item of one in place of a comma.
var itemEnds = map[string]bool{
	"FROM": true, "INTO": true, "WHERE": true, "GROUP": true, "ORDER": true, "HAVING": true,
	"UNION": true, "EXCEPT": true, "INTERSECT": true, "FOR": true, "OPTION": true,
}

// CastSelectItems writes each variable of types that stands by itself as an item of a select list (SELECT @d, SELECT @d AS x, SELECT a, @d FROM t) as CAST(@d AS type), so the column the statement answers has that type; a variable anywhere else is left as written. types is the type of each variable by its lower-case name without the at sign.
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
		if typ == "" || !startsItem(ws, i) || !endsItem(sql, ws, i) {
			continue
		}
		b.WriteString(sql[last:w.at])
		b.WriteString("CAST(" + w.text + " AS " + typ + ")")
		last = w.end
	}
	b.WriteString(sql[last:])
	return b.String()
}

// startsItem is whether ws[i] follows the word that opens a select list or a comma of it.
func startsItem(ws []word, i int) bool {
	if ws[i].comma {
		return true
	}
	switch strings.ToUpper(ws[i-1].text) {
	case "SELECT", "DISTINCT", "ALL":
		return true
	}
	return false
}

// endsItem is whether nothing but a name given with AS, a comma, a closing parenthesis or the end of the select list follows ws[i].
func endsItem(sql string, ws []word, i int) bool {
	if i+2 < len(ws) && strings.EqualFold(ws[i+1].text, "AS") {
		i += 2
	}
	if i+1 >= len(ws) {
		return strings.Trim(sql[ws[i].end:], " \t\r\n,);") == ""
	}
	gap := sql[ws[i].end:ws[i+1].at]
	if strings.Trim(gap, " \t\r\n,);") != "" {
		return false
	}
	u := strings.ToUpper(ws[i+1].text)
	return strings.ContainsAny(gap, ",);") || itemEnds[u] || leadWords[u]
}
