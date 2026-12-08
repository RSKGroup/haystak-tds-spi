// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
)

// targetHint is one table hint of the WITH list after the target of an INSERT, an UPDATE or a DELETE.
type targetHint struct {
	name  string // as written
	lower string
	arg   bool   // a parenthesis follows it
	eq    bool   // an = and a value follow it
	value tok    // the value after =
	after string // the text of the token after it, ")" at the end of the list
}

// hintGroup is the family a locking hint belongs to and the level it stands for: two hints of one family at different levels conflict.
var hintGroup = map[string][2]string{
	"rowlock": {"grain", "row"}, "paglock": {"grain", "page"}, "tablock": {"grain", "table"}, "tablockx": {"grain", "tablex"},
	"holdlock": {"read", "serializable"}, "serializable": {"read", "serializable"}, "readcommitted": {"read", "committed"}, "readcommittedlock": {"read", "lock"}, "repeatableread": {"read", "repeatable"},
	"updlock": {"mode", "update"}, "xlock": {"mode", "exclusive"},
}

// hintNames are the table hints SQL Server reads on the target of a write, those it refuses included.
var hintNames = map[string]bool{
	"nowait": true, "readpast": true, "nolock": true, "readuncommitted": true, "forceseek": true, "forcescan": true, "index": true, "snapshot": true,
	"noexpand": true, "keepidentity": true, "keepdefaults": true, "ignore_constraints": true, "ignore_triggers": true, "spatial_window_max_cells": true,
}

// unusable are the hints a table cannot take, in the order SQL Server reports them.
var unusable = []string{"noexpand", "ignore_triggers", "ignore_constraints", "keepidentity", "keepdefaults"}

// withNotTerminated is Msg 319, which follows Msg 156 for the WITH of a table variable's target and stands alone for a DELETE.
var withNotTerminated = &numberedError{319, "Incorrect syntax near the keyword 'with'. If this statement is a common table expression, an xmlnamespaces clause or a change tracking context clause, the previous statement must be terminated with a semicolon."}

func nearError(text string) error {
	return &numberedError{102, "Incorrect syntax near '" + text + "'."}
}

// variableWith is what SQL Server says to a WITH after the target of a table variable, where it is no hint list: Msg 156 and Msg 319, and for a DELETE, which is complete before it, Msg 319 alone.
func variableWith(deleting bool) error {
	if deleting {
		return withNotTerminated
	}
	return exec.ErrorList([]error{&numberedError{156, "Incorrect syntax near the keyword 'WITH'."}, withNotTerminated})
}

// stopWords are the words that start a clause of a write, which end a hint list that has no closing parenthesis.
var stopWords = map[string]bool{"SET": true, "WHERE": true, "FROM": true, "VALUES": true, "SELECT": true, "OUTPUT": true, "DEFAULT": true, "EXEC": true, "EXECUTE": true, "OPTION": true, "JOIN": true, "INTO": true, "GROUP": true, "ORDER": true, "UNION": true}

// unclosedList is the error for a hint list whose parenthesis is never closed; rest is the text after the parenthesis: the first word that starts a clause is a keyword in the wrong place, and with none the list ends at the last token.
func unclosedList(rest string) error {
	toks := lexDDL(rest)
	for _, t := range toks {
		if t.kind == 'w' && stopWords[strings.ToUpper(t.text)] {
			return &numberedError{156, "Incorrect syntax near the keyword '" + t.text + "'."}
		}
	}
	if len(toks) == 0 {
		return nearError("(")
	}
	return nearError(tokenText(toks[len(toks)-1]))
}

// tokenText is a token as an error message gives it: a string or a quoted name without its quotes.
func tokenText(t tok) string {
	if t.kind == 's' {
		return strings.Trim(strings.TrimLeft(t.text, "Nn"), "'")
	}
	return t.text
}

// readTargetHints cuts the text between the parentheses of a WITH list into its hints, or gives the syntax error SQL Server gives: a hint is a word, may take a parenthesis or an = and a value, and is followed by a comma or by the next hint.
func readTargetHints(group string) ([]targetHint, error) {
	toks := lexDDL(group)
	if len(toks) == 0 {
		return nil, nearError(")")
	}
	var out []targetHint
	for i := 0; i < len(toks); {
		t := toks[i]
		if t.kind != 'w' {
			return nil, nearError(tokenText(t))
		}
		h := targetHint{name: t.text, lower: strings.ToLower(t.text)}
		i++
		switch {
		case i < len(toks) && toks[i].kind == 'p' && toks[i].text == "(":
			depth := 0
			for ; i < len(toks); i++ {
				if toks[i].kind == 'p' && toks[i].text == "(" {
					depth++
				} else if toks[i].kind == 'p' && toks[i].text == ")" {
					if depth--; depth == 0 {
						i++
						break
					}
				}
			}
			h.arg = true
		case i < len(toks) && toks[i].kind == 'p' && toks[i].text == "=":
			if i+1 >= len(toks) {
				return nil, nearError(")")
			}
			h.eq, h.value = true, toks[i+1]
			i += 2
		}
		switch {
		case i >= len(toks):
			h.after = ")"
		case toks[i].kind == 'p' && toks[i].text == ",":
			h.after = ","
			if i++; i >= len(toks) {
				out = append(out, h)
				return nil, nearError(")")
			}
		case toks[i].kind == 'w':
			h.after = toks[i].text
		case toks[i].kind == 'n':
			return nil, nearError(h.name)
		}
		out = append(out, h)
	}
	return out, nil
}

// parseErrors is the first error SQL Server finds as it reads the hints of a write's target in the order written: a name it does not know (Msg 321), NOLOCK and READUNCOMMITTED, FORCESEEK, FORCESCAN, an index hint, READPAST and READCOMMITTEDLOCK on an INSERT, and a hint that conflicts with one before it.
func parseErrors(hints []targetHint, insert bool) error {
	seen := map[string]string{}
	unknown := func(h targetHint) error {
		return &numberedError{321, "\"" + h.name + "\" is not a recognized table hints option."}
	}
	for _, h := range hints {
		g, locking := hintGroup[h.lower]
		switch {
		case !locking && !hintNames[h.lower]:
			return unknown(h)
		case h.lower == "index":
			if !h.arg && !h.eq {
				return nearError(h.after)
			}
			return &numberedError{1069, "Index hints are only allowed in a FROM or OPTION clause."}
		case h.lower == "spatial_window_max_cells":
			switch {
			case !h.eq || h.value.kind == 'w':
				return unknown(h)
			case h.value.kind != 'n':
				return nearError(tokenText(h.value))
			}
		case h.lower == "nolock" || h.lower == "readuncommitted":
			return &numberedError{1065, "The NOLOCK and READUNCOMMITTED lock hints are not allowed for target tables of INSERT, UPDATE, DELETE or MERGE statements."}
		case h.lower == "forceseek":
			return &numberedError{10724, "The FORCESEEK hint is not allowed for target tables of INSERT, UPDATE, or DELETE statements."}
		case h.lower == "forcescan":
			return &numberedError{10745, "The FORCESCAN hint is not allowed for target tables of INSERT, UPDATE, or DELETE statements."}
		case h.lower == "readpast" && insert:
			return &numberedError{4102, "The READPAST lock hint is only allowed on target tables of UPDATE and DELETE and on tables specified in an explicit FROM clause."}
		case h.lower == "readcommittedlock" && insert:
			return &numberedError{4140, "The READCOMMITTEDLOCK lock hint is not allowed on the target table of an INSERT statement."}
		case h.eq:
			return withState(321, "\""+h.name+"\" is not a recognized table hints option.", 21)
		case h.arg:
			return nearError(")")
		}
		if locking {
			if level, had := seen[g[0]]; had && level != g[1] {
				return &numberedError{1047, "Conflicting locking hints specified."}
			}
			seen[g[0]] = g[1]
		}
	}
	return nil
}

// boundErrors is the error SQL Server gives for the hints once it has found the table: SNAPSHOT, a hint a table cannot take (the first of unusable), and READPAST with a serializable read.
func boundErrors(hints []targetHint, written string) error {
	has := map[string]bool{}
	for _, h := range hints {
		has[h.lower] = true
	}
	if has["snapshot"] {
		return &numberedError{367, "The hint 'SNAPSHOT' is valid only with memory optimized tables."}
	}
	for _, name := range unusable {
		if has[name] {
			return &numberedError{8171, "Hint '" + name + "' on object '" + strings.Trim(written, "[]\"") + "' is invalid."}
		}
	}
	if has["readpast"] && (has["holdlock"] || has["serializable"]) {
		return &numberedError{650, "You can only specify the READPAST lock in the READ COMMITTED or REPEATABLE READ isolation levels."}
	}
	return nil
}

// refuseWith is the hints of the WITH that starts text, the text after the list, and the error SQL Server gives for it; kind is 'I' for an INSERT, 'U' for an UPDATE and 'D' for a DELETE.
func refuseWith(text string, variable bool, kind byte) (hints []targetHint, rest string, err error) {
	after := strings.TrimSpace(text[len("WITH"):])
	if variable {
		return nil, "", variableWith(kind == 'D')
	}
	if !strings.HasPrefix(after, "(") {
		return nil, text, nil // no list: batch.Split has already cut a WITH with no parenthesis from the statement
	}
	end := matchParen(after)
	if end < 0 {
		return nil, "", unclosedList(after[1:])
	}
	if hints, err = readTargetHints(after[1:end]); err != nil {
		return nil, "", err
	}
	if err = parseErrors(hints, kind == 'I'); err != nil {
		return nil, "", err
	}
	return hints, strings.TrimSpace(after[end+1:]), nil
}

// hintsRefusal is the error of the hints once the table is bound: Msg 8171 follows the Msg 207 of each name the column list lacks.
func (t *tempTable) hintsRefusal(hints []targetHint, written string, cols []string) error {
	err := boundErrors(hints, written)
	if n, ok := err.(*numberedError); ok && n.number == 8171 {
		if errs := t.unknownNames(cols); len(errs) > 0 {
			return exec.ErrorList(append(errs, err))
		}
	}
	return err
}
