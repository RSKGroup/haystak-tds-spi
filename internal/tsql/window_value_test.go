// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A window function that is the whole select item stays the item's Window, as every backend reads it; one inside an expression is a ValWindow node.
func TestAWindowFunctionIsAValueInAnExpression(t *testing.T) {
	q, err := Parse("SELECT ROW_NUMBER() OVER (ORDER BY x), x * 100.0 / SUM(x) OVER () AS p, CAST(MAX(d) OVER (PARTITION BY g) AS varchar(30)), CASE WHEN COUNT(*) OVER () > 1 THEN 1 END, SUM(SUM(x)) OVER () - 1 FROM t")
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Select) != 5 {
		t.Fatalf("%d select items, want 5", len(q.Select))
	}
	if w := q.Select[0].Window; w == nil || w.Func != "ROW_NUMBER" || q.Select[0].Expr != nil {
		t.Errorf("a bare window is %+v, want the item's Window", q.Select[0])
	}
	div := q.Select[1].Expr
	if div == nil || div.Kind != tds.ValBinary || div.Op != "/" || div.Right.Kind != tds.ValWindow || div.Right.Window.Func != "SUM" {
		t.Errorf("x * 100.0 / SUM(x) OVER () is %+v, want a division whose right side is a ValWindow", div)
	}
	cast := q.Select[2].Expr
	if cast == nil || cast.Kind != tds.ValCast || cast.Left.Kind != tds.ValWindow || cast.Left.Window.Func != "MAX" || len(cast.Left.Window.PartitionBy) != 1 {
		t.Errorf("CAST(MAX(d) OVER (PARTITION BY g) ...) is %+v", cast)
	}
	cs := q.Select[3].Expr
	if cs == nil || cs.Kind != tds.ValCase || cs.Whens[0].Cond.Pred.LeftExpr.Kind != tds.ValWindow || len(cs.Whens[0].Cond.Pred.LeftExpr.Window.Args) != 0 {
		t.Errorf("CASE WHEN COUNT(*) OVER () > 1 is %+v, want a window with no arguments in the condition", cs)
	}
	sub := q.Select[4].Expr
	if sub == nil || sub.Kind != tds.ValBinary || sub.Op != "-" || sub.Left.Kind != tds.ValWindow || len(sub.Left.Window.Args) != 1 || sub.Left.Window.Args[0].Kind != tds.ValFunc {
		t.Errorf("SUM(SUM(x)) OVER () - 1 is %+v, want a window over the aggregate call SUM(x)", sub)
	}
}

func TestAWindowFunctionIsReadInOrderByAndWithinGroup(t *testing.T) {
	q, err := Parse("SELECT a FROM t ORDER BY SUM(x) OVER () - a, ROW_NUMBER() OVER (ORDER BY a)")
	if err != nil {
		t.Fatal(err)
	}
	if len(q.OrderBy) != 2 || q.OrderBy[0].Expr == nil || q.OrderBy[0].Expr.Kind != tds.ValBinary || q.OrderBy[1].Expr == nil || q.OrderBy[1].Expr.Kind != tds.ValWindow {
		t.Errorf("ORDER BY terms are %+v, want an expression holding a window and a window", q.OrderBy)
	}
	q, err = Parse("SELECT PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) * 2 FROM t")
	if err != nil {
		t.Fatal(err)
	}
	e := q.Select[0].Expr
	if e == nil || e.Left.Kind != tds.ValWindow || len(e.Left.Window.WithinGroup) != 1 || len(e.Left.Window.PartitionBy) != 1 {
		t.Errorf("a PERCENTILE_CONT window inside arithmetic is %+v", e)
	}
}

func TestADistinctAggregateOverIsRefused(t *testing.T) {
	if _, err := Parse("SELECT COUNT(DISTINCT x) OVER () + 1 FROM t"); err == nil {
		t.Error("COUNT(DISTINCT x) OVER () inside an expression parsed, want an error")
	}
}

func TestAnOverClauseAfterAnOperatorCallKeepsTheOperator(t *testing.T) {
	for _, sql := range []string{
		"SELECT SUM(x) OVER () - x FROM t",
		"SELECT COUNT(*) OVER (PARTITION BY g ORDER BY a) * 2 FROM t",
		"SELECT SUM(x) OVER (ORDER BY a) % 3 AS m FROM t",
		"SELECT MAX(x) OVER () FROM t",
		"SELECT MAX(x) OVER () AS m, 1 FROM t",
	} {
		if _, err := Parse(sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
}
