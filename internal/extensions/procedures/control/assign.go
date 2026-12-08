// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"context"
	"regexp"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// Deferred (documented): DECLARE @t TABLE needs a Scanner+Writer overlay backend that presents the table
// variable to the engine through the Runner seam -- its own architectural addition. GOTO needs a
// program-counter executor for non-structured jumps and is a discouraged pattern.

// assignment is one `@v = expr` item of a SELECT that sets variables.
type assignment struct{ name, expr string }

// assignQuery reads `SELECT @a = expr [, @b = expr2] [FROM ...]` as the query that answers the values and the variables they go to; false for an ordinary SELECT.
func assignQuery(sql string, sc *scope) (string, []assignment, bool) {
	s := strings.TrimSpace(sql)
	if !hasPrefixFold(s, "SELECT ") {
		return "", nil, false
	}
	list, tail := splitSelectFrom(strings.TrimSpace(s[len("SELECT "):]))
	mods, list := splitSelectModifiers(list)
	var asgs []assignment
	for _, it := range splitTopCommas(list) {
		m := assignItem.FindStringSubmatch(strings.TrimSpace(it))
		if m == nil {
			return "", nil, false // not an assignment select
		}
		name, expr := strings.ToLower(m[1]), strings.TrimSpace(m[3])
		if m[2] != "" { // @v += e is @v + (e)
			expr = "@" + m[1] + " " + m[2] + " (" + expr + ")"
		}
		asgs = append(asgs, assignment{name: name, expr: expr})
	}
	if len(asgs) == 0 {
		return "", nil, false
	}
	exprs := make([]string, len(asgs))
	for i, a := range asgs {
		exprs[i] = declaredExpr(a.expr, sc.types[a.name])
	}
	q := "SELECT " + mods + strings.Join(exprs, ", ")
	if tail != "" {
		q += " " + tail
	}
	return q, asgs, true
}

// trySelectAssign handles `SELECT @a = expr [, @b = expr2] [FROM …]`: it runs the right-hand expressions
// and binds the variables to the last row's values. Returns handled=false for an ordinary SELECT.
func trySelectAssign(ctx context.Context, sql string, sc *scope, run routines.Runner) (bool, error) {
	q, asgs, ok := assignQuery(sql, sc)
	if !ok {
		return false, nil
	}
	exec := run.Exec
	if pr, ok := run.(partialRunner); ok {
		exec = pr.ExecPartial
	}
	rows, err := exec(ctx, subst(q, sc))
	if err != nil || rows == nil {
		return true, err
	}
	defer rows.Close()
	var last []any
	var failed error
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			failed = err
			break
		}
		last = v
	}
	if failed == nil {
		failed = rows.Err()
	}
	for i, a := range asgs { // the rows read before one that fails have set the variables
		if i < len(last) {
			sc.vars[a.name] = litOf(last[i])
		}
	}
	return true, failed
}

// assignItem is one item of a select list that sets a variable: @v = e, or a compound @v += e.
var assignItem = regexp.MustCompile(`(?s)^@([A-Za-z_#$@][\w#$@]*)\s*([-+*/%&|^]?)=(.*)$`)

// splitSelectModifiers cuts DISTINCT, ALL and TOP n [PERCENT] off the front of a select list; mods is what was cut, with a trailing space.
func splitSelectModifiers(list string) (mods, rest string) {
	rest = strings.TrimSpace(list)
	cut := func(n int) {
		if n > 0 {
			mods += strings.TrimSpace(rest[:n]) + " "
		}
		rest = strings.TrimSpace(rest[n:])
	}
	word := func(s string) int { // the length of the first word of s
		for i := 0; i < len(s); i++ {
			if isSpaceByte(s[i]) || s[i] == '(' {
				return i
			}
		}
		return len(s)
	}
	if n := word(rest); strings.EqualFold(rest[:n], "DISTINCT") || strings.EqualFold(rest[:n], "ALL") {
		cut(n)
	}
	if n := word(rest); strings.EqualFold(rest[:n], "TOP") {
		cut(n)
		if strings.HasPrefix(rest, "(") {
			depth, i := 0, 0
			for ; i < len(rest); i++ {
				if rest[i] == '(' {
					depth++
				} else if rest[i] == ')' {
					if depth--; depth == 0 {
						break
					}
				}
			}
			cut(min(i+1, len(rest)))
		} else {
			cut(word(rest))
		}
		if n := word(rest); strings.EqualFold(rest[:n], "PERCENT") {
			cut(n)
		}
	}
	return mods, rest
}

// partialRunner is a runner that reads a query row by row, so that a variable takes the rows before the one that fails.
type partialRunner interface {
	ExecPartial(ctx context.Context, sql string) (tds.Rows, error)
}

// splitSelectFrom splits a select body into its select list and the FROM-onward tail at paren depth 0.
func splitSelectFrom(s string) (list, tail string) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			i = skipStr(s, i)
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && (s[i] == 'F' || s[i] == 'f') && i > 0 && isSpaceByte(s[i-1]) &&
				hasPrefixFold(s[i:], "FROM") && (i+4 >= len(s) || isSpaceByte(s[i+4])) {
				return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i:])
			}
		}
	}
	return strings.TrimSpace(s), ""
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }
