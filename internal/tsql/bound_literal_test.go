// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A literal between the markers of the batch layer is a variable's value, which an ORDER BY does not take for a constant; a bare variable is still the position it names, any other term holding one is an expression.
func marked(v string) string { return batch.VarOpen + v + batch.VarClose }

func boundFlags(e *tds.ValueExpr, out *[]bool) {
	if e == nil {
		return
	}
	if e.Kind == tds.ValLit {
		*out = append(*out, e.Bound)
	}
	boundFlags(e.Left, out)
	boundFlags(e.Right, out)
}

func TestALiteralBetweenMarkersIsBoundAndOneOutsideIsNot(t *testing.T) {
	o, c := batch.VarOpen, batch.VarClose
	for _, k := range []struct {
		sql  string
		want []bool
	}{
		{"SELECT a FROM t ORDER BY " + marked("1") + " + 1", []bool{true, false}},
		{"SELECT a FROM t ORDER BY 1 + " + marked("1"), []bool{false, true}},
		{"SELECT a FROM t ORDER BY " + marked("1") + " + " + marked("2"), []bool{true, true}},
		{"SELECT a FROM t ORDER BY " + marked("'x'") + " + 'y'", []bool{true, false}},
		{"SELECT a FROM t ORDER BY " + marked("NULL") + " + 1", []bool{true, false}},
		{"SELECT a FROM t ORDER BY " + marked("2.5") + " + 1", []bool{true, false}},
		{"SELECT a FROM t ORDER BY 1 + 1", []bool{false, false}},
		{"SELECT a FROM t ORDER BY /* {x} */ 1 + 1", []bool{false, false}},
		{"SELECT a FROM t ORDER BY " + c + "1 + 1", []bool{false, false}},
		{"SELECT a FROM t ORDER BY " + o + "1 + " + o + "1" + c + " + 2" + c + " + 3", []bool{true, true, true, false}},
		{"SELECT a FROM t ORDER BY " + o + "1" + c + c + " + 1", []bool{true, false}},
		{"SELECT a FROM t ORDER BY " + o + "1" + c + " + 1 + " + o + "2" + c, []bool{true, false, true}},
		{"SELECT a FROM t ORDER BY " + c + o + "1" + c + " + 1", []bool{true, false}},
	} {
		q, err := Parse(k.sql)
		if err != nil {
			t.Errorf("%s: %v", k.sql, err)
			continue
		}
		var got []bool
		boundFlags(q.OrderBy[0].Expr, &got)
		if len(got) != len(k.want) {
			t.Errorf("%s: literals bound %v, want %v", k.sql, got, k.want)
			continue
		}
		for i := range got {
			if got[i] != k.want[i] {
				t.Errorf("%s: literals bound %v, want %v", k.sql, got, k.want)
				break
			}
		}
	}
}

func TestAMinusOfABoundLiteralIsABoundLiteralAndNotAPosition(t *testing.T) {
	for _, c := range []struct {
		sql string
		lit any
	}{
		{"SELECT a FROM t ORDER BY -" + marked("0"), int64(0)},
		{"SELECT a FROM t ORDER BY -" + marked("1"), int64(-1)},
		{"SELECT a FROM t ORDER BY -" + marked("2147483648"), int64(-2147483648)},
		{"SELECT a FROM t ORDER BY (" + marked("1") + ")", int64(1)},
		{"SELECT a FROM t ORDER BY -(" + marked("1") + ")", int64(-1)},
		{"SELECT a FROM t ORDER BY -" + marked("2.5"), -2.5},
		{"SELECT a FROM t ORDER BY -" + marked("3000000000"), int64(-3000000000)},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		o := q.OrderBy[0]
		if o.Ordinal != 0 || o.Expr == nil || o.Expr.Kind != tds.ValLit || !o.Expr.Bound || o.Expr.Lit != c.lit {
			t.Errorf("%s: order = %+v (%+v), want a bound expression of %v", c.sql, o, o.Expr, c.lit)
		}
	}
}

func TestABareBoundLiteralIsStillThePositionItNames(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want int
	}{
		{"SELECT a FROM t ORDER BY " + marked("1"), 1},
		{"SELECT a FROM t ORDER BY " + marked("1") + " DESC", 1},
		{"SELECT a, b FROM t ORDER BY a, " + marked("2"), 2},
		{"SELECT a FROM t ORDER BY 1", 1},
		{"SELECT a FROM t ORDER BY -1", -1},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		o := q.OrderBy[len(q.OrderBy)-1]
		if o.Ordinal != c.want || o.Expr != nil {
			t.Errorf("%s: order = %+v, want position %d", c.sql, o, c.want)
		}
	}
}
