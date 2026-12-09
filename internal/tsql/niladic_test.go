// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func TestTheIdentityKeywordsAreFunctionsWhereverAnExpressionStands(t *testing.T) {
	for _, c := range []struct{ sql, want string }{
		{"SELECT a, SYSTEM_USER FROM t", "SYSTEM_USER"},
		{"SELECT 1, current_user", "CURRENT_USER"},
		{"SELECT 1 AS n, Session_User AS u", "SESSION_USER"},
		{"SELECT USER, 1", "USER"},
		{"SELECT a FROM t WHERE USER = 'x'", ""},
		{"SELECT LOWER(USER) FROM t", ""},
		{"SELECT a, CASE WHEN SYSTEM_USER = 'x' THEN 1 ELSE 0 END FROM t", ""},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if c.want == "" {
			continue
		}
		var found *tds.ValueExpr
		for _, it := range q.Select {
			if it.Expr != nil && it.Expr.Kind == tds.ValFunc && it.Expr.Func == c.want {
				found = it.Expr
			}
		}
		if found == nil {
			t.Errorf("%s: no item is the function %s: %+v", c.sql, c.want, q.Select)
		}
	}
}

func TestAnIdentityKeywordThatIsBracketedQuotedCalledOrDottedStaysAsItWas(t *testing.T) {
	for _, c := range []struct{ sql, col string }{
		{"SELECT a, [user] FROM t", "user"},
		{`SELECT a, "user" FROM t`, "user"},
		{"SELECT a, [system_user] FROM t", "system_user"},
		{"SELECT a, user.x FROM t", "user.x"},
		{"SELECT a, t.[user] FROM t", "t.user"},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if len(q.Select) != 2 || q.Select[1].Column != c.col || q.Select[1].Expr != nil && q.Select[1].Expr.Kind == tds.ValFunc {
			t.Errorf("%s: second item %+v, want the column %s", c.sql, q.Select[1], c.col)
		}
	}
	q, err := Parse("SELECT a, USER_NAME() FROM t")
	if err != nil || len(q.Select) != 2 || q.Select[1].Expr == nil || !strings.EqualFold(q.Select[1].Expr.Func, "USER_NAME") {
		t.Errorf("a call stays a call: %v %+v", err, q)
	}
	if q, err := Parse("SELECT a, USER() FROM t"); err != nil || len(q.Select) != 2 || q.Select[1].Expr == nil || q.Select[1].Expr.Func != "USER" || len(q.Select[1].Expr.Args) != 0 {
		t.Errorf("a call with parentheses is read as the call it was: %v %+v", err, q.Select)
	}
}
