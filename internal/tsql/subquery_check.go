// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// holdOrder keeps Msg 1033 for a nested query whose ORDER BY has neither a TOP nor an OFFSET to go with it.
func (p *parser) holdOrder(q *tds.Query) {
	if q.For != nil {
		return
	}
	for a := q; a != nil && p.orderErr == nil; a = a.Union {
		if len(a.OrderBy) > 0 && !a.LimitTop && !p.offsets[a] {
			p.orderErr = &sqlError{1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."}
		}
	}
}

// holdOneColumn keeps Msg 116 for a sub-select that answers a value or a list and names more than one column; a lone * or t.* is counted when the sub-select runs.
func (p *parser) holdOneColumn(q *tds.Query) {
	if p.colErr == nil && len(q.Select) > 1 && q.For == nil {
		p.colErr = &sqlError{116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."}
	}
}

// quantifier is the ANY, SOME or ALL that follows a comparison operator, or "".
func (p *parser) quantifier() string {
	t := p.peek()
	if t.kind != tKeyword {
		return ""
	}
	switch w := strings.ToUpper(t.text); w {
	case "ANY", "SOME", "ALL":
		return w
	}
	return ""
}

// quantifiedQuery reads the ( query ) after ANY, SOME or ALL; the query may stand in more parentheses than one.
func (p *parser) quantifiedQuery() (*tds.Query, error) {
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	sub, err := p.subquery()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	p.holdOneColumn(sub)
	return sub, nil
}

// groupedQueryAhead is whether the parenthesis just read opens a query that starts with a parenthesized query and goes on with a set operation, as ((SELECT 1) UNION (SELECT 2)) does; one parenthesized query alone is a value in parentheses.
func (p *parser) groupedQueryAhead() bool {
	if p.peek().kind != tLParen {
		return false
	}
	start := p.pos
	q, err := p.subquery()
	ok := err == nil && p.peek().kind == tRParen && (q.Union != nil || q.Select == nil && q.Table == "" && q.FromSub != nil && q.FromAlias == "")
	p.pos = start
	return ok
}

// nestedQuery reads ((query)) after the parenthesis of IN, which SQL Server takes as IN (query); IN ((query), 1) is a list.
func (p *parser) nestedQuery() (*tds.Query, bool) {
	start := p.pos
	if sub, err := p.subquery(); err == nil && p.peek().kind == tRParen {
		p.next()
		return sub, true
	}
	p.pos = start
	return nil, false
}

// quantified is `left op ANY|SOME|ALL (sub)`. `= ANY` is IN and `<> ALL` is NOT IN, which backends already read.
func quantified(col string, left *tds.ValueExpr, op tds.Op, word string, sub *tds.Query, cs bool, collate string) *tds.Expr {
	pred := &tds.Predicate{Column: col, LeftExpr: left, Sub: sub, CaseSensitive: cs, Collate: collate}
	switch {
	case word != "ALL" && op == tds.OpEq:
		pred.Op = tds.OpIn
	case word == "ALL" && op == tds.OpNe:
		pred.Op = tds.OpIn
		return &tds.Expr{Not: &tds.Expr{Pred: pred}}
	case word == "ALL":
		pred.Op, pred.Cmp = tds.OpAll, op
	default:
		pred.Op, pred.Cmp = tds.OpAny, op
	}
	return &tds.Expr{Pred: pred}
}
