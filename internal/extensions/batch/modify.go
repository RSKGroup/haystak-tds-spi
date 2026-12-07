// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "strings"

// Modify is an UPDATE or a DELETE cut at its clauses, each clause as it was written.
type Modify struct {
	Update  bool
	Top     string   // the count of TOP, "" for none
	Percent bool     // TOP counts percent of the rows
	Target  string   // the table or alias the statement changes
	Sets    []string // each `column = value` of the SET of an UPDATE
	From    string   // the FROM clause that lists the sources, "" for none
	Where   string   // the condition, "" for none
}

// ParseModify cuts an UPDATE or a DELETE, its comments blanked, at its TOP, target, SET, FROM and WHERE; false for any other statement, for a statement with an OUTPUT clause and for one it cannot cut. An OPTION clause is dropped.
func ParseModify(sql string) (Modify, bool) {
	s := strings.TrimSpace(strings.TrimSuffix(stripComments(sql), ";"))
	ws := words(s)
	var m Modify
	if len(ws) == 0 {
		return m, false
	}
	switch strings.ToUpper(ws[0].text) {
	case "UPDATE":
		m.Update = true
	case "DELETE":
	default:
		return m, false
	}
	is := func(k int, w string) bool { return k < len(ws) && strings.EqualFold(ws[k].text, w) }
	pastGroup := func(k int) (next int, group string, ok bool) {
		p := skipBlank(s, ws[k].end)
		if p >= len(s) || s[p] != '(' {
			return k, "", false
		}
		e := groupEnd(s, p)
		if e < 0 {
			return k, "", false
		}
		next = k + 1
		for next < len(ws) && ws[next].at < e {
			next++
		}
		return next, strings.TrimSpace(s[p+1 : e-1]), true
	}
	i := 1
	if is(i, "TOP") {
		if next, group, ok := pastGroup(i); ok {
			m.Top, i = group, next
		} else if i+1 < len(ws) {
			m.Top, i = ws[i+1].text, i+2
		} else {
			return Modify{}, false
		}
		if is(i, "PERCENT") {
			m.Percent = true
			i++
		}
	}
	if !m.Update && is(i, "FROM") {
		i++
	}
	if i >= len(ws) {
		return Modify{}, false
	}
	m.Target = ws[i].text
	i++
	if is(i, "WITH") {
		if next, _, ok := pastGroup(i); ok {
			i = next
		}
	}
	setAt := -1
	if m.Update {
		if !is(i, "SET") {
			return Modify{}, false
		}
		setAt = ws[i].end
		i++
	}
	fromWord, whereWord, optionWord := -1, -1, -1
	for k := i; k < len(ws); k++ {
		if ws[k].depth != 0 {
			continue
		}
		switch strings.ToUpper(ws[k].text) {
		case "OUTPUT":
			return Modify{}, false
		case "FROM":
			if fromWord < 0 {
				fromWord = k
			}
		case "WHERE":
			if whereWord < 0 {
				whereWord = k
			}
		case "OPTION":
			if optionWord < 0 {
				optionWord = k
			}
		}
	}
	stop := func(after ...int) int {
		for _, k := range after {
			if k >= 0 {
				return ws[k].at
			}
		}
		return len(s)
	}
	if m.Update {
		for _, set := range SplitTopCommas(s[setAt:stop(fromWord, whereWord, optionWord)]) {
			if set = strings.TrimSpace(set); set == "" {
				return Modify{}, false
			}
			m.Sets = append(m.Sets, set)
		}
	}
	if fromWord >= 0 {
		m.From = strings.TrimSpace(s[ws[fromWord].end:stop(whereWord, optionWord)])
	}
	if whereWord >= 0 {
		m.Where = strings.TrimSpace(s[ws[whereWord].end:stop(optionWord)])
	}
	return m, true
}

// FromTable is the table that a name of a FROM list stands for: the name itself when the list has it as a table, or the table that the list gives it as its alias.
func FromTable(from, name string) (string, bool) {
	ws := words(from)
	for k, w := range ws {
		if w.depth != 0 || !strings.EqualFold(w.text, name) {
			continue
		}
		prev := ""
		if k > 0 && !w.comma {
			prev = ws[k-1].text
		}
		switch {
		case prev == "" || listWord(prev):
			return w.text, true
		case strings.EqualFold(prev, "AS") && k >= 2:
			return ws[k-2].text, true
		}
		return prev, true
	}
	return "", false
}

// listWord is a word after which a source of a FROM list starts.
func listWord(s string) bool {
	switch strings.ToUpper(s) {
	case "JOIN", "APPLY", "FROM":
		return true
	}
	return false
}

// SplitAssignment cuts one `column = value` of a SET into the column as written, the operator of a compound assignment (`+` of `+=`, "" for `=`) and the value; false for a text with no column or no value.
func SplitAssignment(set string) (col, op, value string, ok bool) {
	eq := topIndex(set, '=')
	if eq <= 0 {
		return "", "", "", false
	}
	left := set[:eq]
	if last := left[len(left)-1]; strings.IndexByte("+-*/%&|^", last) >= 0 {
		op, left = string(last), left[:len(left)-1]
	}
	col, value = strings.TrimSpace(left), strings.TrimSpace(set[eq+1:])
	if col == "" || value == "" {
		return "", "", "", false
	}
	return col, op, value, true
}

// FromAlias is the name a FROM list gives the table: its alias, or the table's own name where it has none.
func FromAlias(from, table string) string {
	ws := words(from)
	for k, w := range ws {
		if w.depth != 0 || !strings.EqualFold(w.text, table) {
			continue
		}
		if k+1 < len(ws) && !ws[k+1].comma {
			switch next := ws[k+1].text; {
			case strings.EqualFold(next, "AS") && k+2 < len(ws):
				return ws[k+2].text
			case !fromKeyword(next):
				return next
			}
		}
		return w.text
	}
	return table
}

// fromKeyword is a word that follows a table of a FROM list and is no alias of it.
func fromKeyword(s string) bool {
	switch strings.ToUpper(s) {
	case "JOIN", "INNER", "LEFT", "RIGHT", "FULL", "CROSS", "OUTER", "ON", "WITH", "TABLESAMPLE", "FOR":
		return true
	}
	return false
}
