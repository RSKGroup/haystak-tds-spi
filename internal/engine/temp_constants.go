// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// branchWords make a value depend on which branch a NULL put for a column takes, so a value with one is read only when it names no column.
var branchWords = map[string]bool{"CASE": true, "IIF": true, "CHOOSE": true, "COALESCE": true, "NULLIF": true}

// nullOf is a NULL of the type of column k.
func (t *tempTable) nullOf(k int) string {
	decl := declAt(t, k)
	if decl == "" {
		decl = castable(declOf(t.cols[k].Type))
	}
	return "CAST(NULL AS " + decl + ")"
}

// blanked is the text of a SET value with a NULL of its type put for each column of the table it changes, and whether it can be read that way: a subquery, a column of another source and a branch on a column cannot.
func (t *tempTable) blanked(value, qual string) (string, bool) {
	toks := lexDDL(value)
	var sb strings.Builder
	at, columns, branch := 0, false, false
	for i := 0; i < len(toks); i++ {
		tk := toks[i]
		if tk.kind != 'w' && tk.kind != 'q' {
			continue
		}
		word := strings.ToUpper(tk.text)
		if tk.kind == 'w' {
			if word == "SELECT" {
				return "", false
			}
			branch = branch || branchWords[word]
		}
		qualified := i+2 < len(toks) && toks[i+1].kind == 'p' && toks[i+1].text == "." && (toks[i+2].kind == 'w' || toks[i+2].kind == 'q')
		switch {
		case qualified:
			k := t.columnAt(toks[i+2].text)
			if !strings.EqualFold(tk.text, qual) || k < 0 {
				return "", false
			}
			sb.WriteString(value[at:tk.at] + t.nullOf(k))
			at, columns = toks[i+2].end, true
			i += 2
		case tk.kind == 'w' && i+1 < len(toks) && toks[i+1].kind == 'p' && toks[i+1].text == "(":
		case typeOrPart(toks, i):
		case t.columnAt(tk.text) >= 0:
			sb.WriteString(value[at:tk.at] + t.nullOf(t.columnAt(tk.text)))
			at, columns = tk.end, true
		}
	}
	if columns && branch {
		return "", false
	}
	return sb.String() + value[at:], true
}

// partFuncs are the functions whose first argument is a name of a part of a date or of a type, not a column.
var partFuncs = map[string]bool{"DATEPART": true, "DATEADD": true, "DATEDIFF": true, "DATEDIFF_BIG": true, "DATENAME": true, "DATETRUNC": true, "DATE_BUCKET": true, "CONVERT": true, "TRY_CONVERT": true}

// typeOrPart is whether the word at i names a type (after AS) or the part or type a function takes first, which a column of the same name does not replace.
func typeOrPart(toks []tok, i int) bool {
	if toks[i].kind != 'w' || i == 0 {
		return false
	}
	prev := toks[i-1]
	if prev.kind == 'w' && strings.EqualFold(prev.text, "AS") {
		return true
	}
	return i > 1 && prev.kind == 'p' && prev.text == "(" && toks[i-2].kind == 'w' && partFuncs[strings.ToUpper(toks[i-2].text)]
}

// litWords are the words a condition may hold and still be read without any table.
var litWords = map[string]bool{"NOT": true, "NULL": true, "IS": true, "LIKE": true, "IN": true, "BETWEEN": true, "AND": true, "OR": true}

// splitTop cuts a condition at each word at the top level, outside any parenthesis.
func splitTop(cond string, toks []tok, word string) []string {
	var parts []string
	depth, from := 0, 0
	for i := 0; i <= len(toks); i++ {
		if i < len(toks) && toks[i].kind == 'p' {
			switch toks[i].text {
			case "(":
				depth++
			case ")":
				depth--
			}
		}
		if i == len(toks) || (depth == 0 && toks[i].kind == 'w' && strings.EqualFold(toks[i].text, word)) {
			if from < i {
				parts = append(parts, cond[toks[from].at:toks[i-1].end])
			}
			from = i + 1
		}
	}
	return parts
}

// neverTrue is whether a condition is false or unknown whatever the rows are: SQL Server drops a statement with such a condition from its plan, so nothing in it is read. The terms of an AND need one that is, the terms of an OR all of them.
func neverTrue(ctx context.Context, b tds.Backend, cond string) bool {
	toks := lexDDL(cond)
	if parts := splitTop(cond, toks, "OR"); len(parts) > 1 {
		for _, p := range parts {
			if !neverTrue(ctx, b, p) {
				return false
			}
		}
		return true
	}
	if parts := splitTop(cond, toks, "AND"); len(parts) > 1 {
		for _, p := range parts {
			if neverTrue(ctx, b, p) {
				return true
			}
		}
		return false
	}
	term := strings.TrimSpace(cond)
	if strings.HasPrefix(term, "(") && matchParen(term) == len(term)-1 {
		return neverTrue(ctx, b, term[1:len(term)-1])
	}
	for _, tk := range toks {
		if tk.kind == 'w' && !litWords[strings.ToUpper(tk.text)] {
			return false
		}
	}
	rs, err := selectQuery(ctx, b, "SELECT CASE WHEN ("+term+") THEN 1 ELSE 0 END")
	if err != nil {
		return false
	}
	_, rows, err := materialize(rs)
	return err == nil && len(rows) == 1 && len(rows[0]) == 1 && rows[0][0] == int64(0)
}

// joinWords end the condition of a JOIN in a FROM list.
var joinWords = map[string]bool{"JOIN": true, "INNER": true, "LEFT": true, "RIGHT": true, "FULL": true, "CROSS": true, "OUTER": true}

// joinConditions are the conditions after ON of the inner joins in a FROM list that no RIGHT or FULL join follows: a row that fails one of them reaches nothing after it.
func joinConditions(from string) []string {
	toks := lexDDL(from)
	var out []string
	depth, outer := 0, false
	for i, tk := range toks {
		if tk.kind == 'p' {
			switch tk.text {
			case "(":
				depth++
			case ")":
				depth--
			}
		}
		if tk.kind != 'w' || depth != 0 {
			continue
		}
		switch word := strings.ToUpper(tk.text); {
		case word == "RIGHT" || word == "FULL":
			out = nil
		case word == "JOIN":
			kind := ""
			if i > 0 && toks[i-1].kind == 'w' {
				kind = strings.ToUpper(toks[i-1].text)
			}
			outer = kind == "LEFT" || kind == "RIGHT" || kind == "FULL" || kind == "OUTER"
		case word == "ON":
			end, d := len(toks), 0
			for j := i + 1; j < len(toks) && end == len(toks); j++ {
				switch u := strings.ToUpper(toks[j].text); {
				case toks[j].kind == 'p' && u == "(":
					d++
				case toks[j].kind == 'p' && u == ")":
					d--
				case d == 0 && toks[j].kind == 'p' && u == ",":
					end = j
				case d == 0 && toks[j].kind == 'w' && joinWords[u]:
					end = j
				}
			}
			if end > i+1 && !outer {
				out = append(out, from[toks[i+1].at:toks[end-1].end])
			}
		}
	}
	return out
}

// valueErrors are the errors SQL Server gives for a value that cannot be taken: an overflow, a conversion that fails, a division by zero.
var valueErrors = map[int]bool{220: true, 232: true, 241: true, 242: true, 245: true, 248: true, 8115: true, 8134: true, 8169: true}

// valueFailure is err when it is one SQL Server gives for a value it cannot take, and nil for any other: a value read with NULL for its columns that fails some other way is read here and nowhere else.
func valueFailure(err error) error {
	for _, e := range exec.SplitErrors(err) {
		var num interface{ SQLNumber() int }
		if errors.As(e, &num) && valueErrors[num.SQLNumber()] {
			return err
		}
	}
	return nil
}

// refuseConstants is what SQL Server does when it compiles an UPDATE: the values the SET gives are converted whether or not a row is there to take them, so a constant the column cannot take stops the statement. A value is read with a NULL for each column of the table it reads; the statement is left alone when it has TOP (a row is read for it) and when its WHERE or an inner join holds a condition that is not true by itself.
func (t *tempTable) refuseConstants(ctx context.Context, b tds.Backend, m *batch.Modify, targets []int, values []string, qual string) error {
	if m.Top != "" && !m.Percent {
		return nil
	}
	var items, raws []string
	var rawFor []int
	off := ansiWarnOffOf(ctx)
	for k, v := range values {
		text, ok := t.blanked(v, qual)
		if !ok {
			continue
		}
		item := "(" + text + ")"
		if decl := declAt(t, targets[k]); decl != "" {
			item = "CAST(" + item + " AS " + decl + ")"
			if !off {
				raws, rawFor = append(raws, "("+text+")"), append(rawFor, k)
			}
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil
	}
	if m.Where != "" && neverTrue(ctx, b, m.Where) {
		return nil
	}
	for _, c := range joinConditions(m.From) {
		if neverTrue(ctx, b, c) {
			return nil
		}
	}
	rs, err := selectQuery(ctx, b, "SELECT "+strings.Join(append(items, raws...), ", "))
	if err != nil {
		return valueFailure(err)
	}
	_, rows, err := materialize(rs)
	if err != nil || len(rows) != 1 {
		return valueFailure(err)
	}
	for j, k := range rawFor {
		if err := t.truncation(targets[k], rows[0][len(items)+j]); err != nil {
			return err
		}
	}
	return nil
}
