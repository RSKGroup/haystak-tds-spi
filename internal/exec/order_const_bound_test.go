// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A literal that stands for a variable or an outer column makes every expression it is part of one SQL Server does not fold, however it is combined.
func TestABoundLiteralIsNotAConstantOrderExpression(t *testing.T) {
	lit := func(n int64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: n} }
	bound := func(n int64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: n, Bound: true} }
	eq := func(l, r *tds.ValueExpr) *tds.Expr {
		return &tds.Expr{Pred: &tds.Predicate{LeftExpr: l, Op: tds.OpEq, Value: r}}
	}
	for _, c := range []struct {
		name string
		ve   *tds.ValueExpr
		want bool
	}{
		{"a literal", lit(1), true},
		{"a bound literal", bound(1), false},
		{"a sum of literals", &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: lit(1), Right: lit(2)}, true},
		{"a bound literal on the left", &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: bound(1), Right: lit(2)}, false},
		{"a bound literal on the right", &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: lit(1), Right: bound(2)}, false},
		{"a cast of a literal", &tds.ValueExpr{Kind: tds.ValCast, Cast: "INT", Left: lit(1)}, true},
		{"a cast of a bound literal", &tds.ValueExpr{Kind: tds.ValCast, Cast: "INT", Left: bound(1)}, false},
		{"a function of literals", &tds.ValueExpr{Kind: tds.ValFunc, Func: "ABS", Args: []*tds.ValueExpr{lit(-1)}}, true},
		{"a function of a bound literal", &tds.ValueExpr{Kind: tds.ValFunc, Func: "ABS", Args: []*tds.ValueExpr{bound(-1)}}, false},
		{"a case with a bound result", &tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Cond: eq(lit(1), lit(1)), Result: bound(1)}}, Else: lit(2)}, false},
		{"a case with a bound condition", &tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Cond: eq(bound(1), lit(1)), Result: lit(1)}}, Else: lit(2)}, false},
		{"a case with a bound operand", &tds.ValueExpr{Kind: tds.ValCase, Operand: bound(1), Whens: []tds.CaseWhen{{Match: lit(1), Result: lit(1)}}, Else: lit(2)}, false},
		{"a case of literals", &tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Cond: eq(lit(1), lit(1)), Result: lit(1)}}, Else: lit(2)}, true},
	} {
		if got := isConstOrderExpr(c.ve, &Env{}); got != c.want {
			t.Errorf("%s: isConstOrderExpr = %v, want %v", c.name, got, c.want)
		}
	}
}
