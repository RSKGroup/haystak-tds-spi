// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"reflect"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func wherePred(t *testing.T, sql string) *tds.Predicate {
	t.Helper()
	q, err := Parse(sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	if q.Where == nil || q.Where.Pred == nil {
		t.Fatalf("%s: the WHERE is not one predicate: %+v", sql, q.Where)
	}
	return q.Where.Pred
}

// The cast of a whole number to the whole-number type that holds it, which is how a variable of that type is written, is the literal of that type on the right of an equality and a plain number in an IN list, so that a backend is asked for the literal it was always asked for.
func TestTheCastOfAWholeNumberAVariableIsWrittenAsIsALiteralWhereItIsPushed(t *testing.T) {
	for _, c := range []struct {
		typ      string
		num      string
		n        int64
		wantType types.Kind
	}{
		{"tinyint", "5", 5, types.Int8},
		{"tinyint", "255", 255, types.Int8},
		{"smallint", "-32768", -32768, types.Int16},
		{"smallint", "32767", 32767, types.Int16},
		{"int", "-5", -5, types.Int32},
		{"int", "2147483647", 2147483647, types.Int32},
		{"int", "-2147483648", -2147483648, types.Int32},
		{"bigint", "3000000000", 3000000000, types.Int64},
		{"bigint", "9223372036854775807", 9223372036854775807, types.Int64},
		{"BIGINT", "7", 7, types.Int64},
	} {
		eq := wherePred(t, "SELECT id FROM t WHERE id = CAST(("+c.num+") AS "+c.typ+")")
		ve, ok := eq.Value.(*tds.ValueExpr)
		if eq.Op != tds.OpEq || !ok || ve.Kind != tds.ValLit || ve.Lit != c.n || ve.LitType == nil || ve.LitType.Kind != c.wantType {
			t.Errorf("= CAST((%s) AS %s): %#v, want the literal %d of kind %v", c.num, c.typ, eq.Value, c.n, c.wantType)
		}
		in := wherePred(t, "SELECT id FROM t WHERE id IN (CAST(("+c.num+") AS "+c.typ+"), 1)")
		if want := []any{c.n, int64(1)}; in.Op != tds.OpIn || !reflect.DeepEqual(in.Value, want) {
			t.Errorf("IN (CAST((%s) AS %s), 1): %#v, want %#v", c.num, c.typ, in.Value, want)
		}
	}
}

// Any other cast is the cast: a number that does not fit its type, a number with a point, a hex or an exponent, an expression, a type that is no whole number, a cast written without the parentheses a variable has, a longer expression, and the right side of any other operator.
func TestAnyOtherCastIsKept(t *testing.T) {
	for _, text := range []string{
		"CAST(5 AS int)",
		"CAST((300) AS tinyint)",
		"CAST((-1) AS tinyint)",
		"CAST((32768) AS smallint)",
		"CAST((2147483648) AS int)",
		"CAST((5.5) AS int)",
		"CAST((0x10) AS int)",
		"CAST((1e3) AS int)",
		"CAST((5 + 1) AS int)",
		"CAST((5) AS decimal(5,1))",
		"CAST((5) AS varchar(5))",
		"CAST((5) AS bit)",
		"CAST(('5') AS int)",
		"CAST((x) AS int)",
		"CAST((NULL) AS int)",
		"CAST((5) AS int) + 1",
		"CAST((5) AS int) * CAST((2) AS int)",
	} {
		pred := wherePred(t, "SELECT id FROM t WHERE id = "+text)
		ve, ok := pred.Value.(*tds.ValueExpr)
		if !ok || ve.Kind == tds.ValLit {
			t.Errorf("= %s: %#v, want an expression", text, pred.Value)
		}
		list := wherePred2(t, "SELECT id FROM t WHERE id IN ("+text+", 1)")
		if list != nil {
			t.Errorf("IN (%s, 1): was read as a list of plain numbers: %#v", text, list.Value)
		}
	}
	for _, op := range []string{"<>", "<", ">=", "!="} {
		pred := wherePred(t, "SELECT id FROM t WHERE id "+op+" CAST((5) AS int)")
		if ve, ok := pred.Value.(*tds.ValueExpr); !ok || ve.Kind != tds.ValCast {
			t.Errorf("%s CAST((5) AS int): %#v, want the cast", op, pred.Value)
		}
	}
}

// wherePred2 is the predicate of an IN whose members are all plain numbers; nil where the list is read any other way.
func wherePred2(t *testing.T, sql string) *tds.Predicate {
	t.Helper()
	q, err := Parse(sql)
	if err != nil {
		return nil
	}
	if q.Where != nil && q.Where.Pred != nil && q.Where.Pred.Op == tds.OpIn {
		if _, plain := q.Where.Pred.Value.([]any); plain {
			return q.Where.Pred
		}
	}
	return nil
}

// A cast that is not whole is a syntax error as it always was, whichever token of the form is wrong.
func TestACastWrittenLikeAVariableButMalformedIsASyntaxError(t *testing.T) {
	for _, where := range []string{
		"id = CAST((5) AS int x)",
		"id = CAST((5) AS int, 1)",
		"id = CAST((5, AS int)",
		"id = CAST((5) int)",
		"id = CAST((5) AS)",
		"id = CAST((5) AS int",
		"id IN (CAST((5) AS int x), 1)",
		"id IN (CAST((5, AS int), 1)",
		"id IN (CAST((5) AS int, 1)",
		"id IN (CAST((5) int), 1)",
		"id IN (CAST((5) AS int x, 2)",
		"id IN (CAST((5) , int), 2)",
		"id IN (CAST x (5) AS int), 2)",
		"id IN (CAST(x 5) AS int), 2)",
	} {
		if q, err := Parse("SELECT id FROM t WHERE " + where); err == nil {
			t.Errorf("%s: parsed, want a syntax error: %+v", where, q.Where)
		}
	}
}

// A number written with an exponent is a float: in an IN list it is an expression that keeps its type and as a bound of a BETWEEN it is a literal that keeps it, where a number with a point is the decimal it was written as and stays the plain number it was.
func TestAFloatLiteralInAnInListOrABetweenIsNotAPlainNumber(t *testing.T) {
	for _, c := range []struct {
		where string
		plain bool
	}{
		{"id IN (0.1e0)", false},
		{"id IN (-0.1e0, 1)", false},
		{"id IN (1, 2e3)", false},
		{"id IN (1E-1)", false},
		{"id IN (0.1)", true},
		{"id IN (-0.1, 5)", true},
		{"id IN (1, 2)", true},
	} {
		q, err := Parse("SELECT id FROM t WHERE " + c.where)
		if err != nil {
			t.Fatalf("%s: %v", c.where, err)
		}
		plain := q.Where.Pred != nil && q.Where.Pred.Op == tds.OpIn
		if plain != c.plain {
			t.Errorf("%s: read as a list of plain numbers = %v, want %v", c.where, plain, c.plain)
		}
	}
	for _, c := range []struct {
		where string
		float bool
	}{
		{"id BETWEEN 0.1e0 AND 0.2e0", true},
		{"id BETWEEN 1 AND 2e0", true},
		{"id BETWEEN 0.1 AND 0.2", false},
		{"id BETWEEN 1 AND 2", false},
	} {
		q, err := Parse("SELECT id FROM t WHERE " + c.where)
		if err != nil {
			t.Fatalf("%s: %v", c.where, err)
		}
		ge, le := q.Where.And[0].Pred.Value, q.Where.And[1].Pred.Value
		isFloat := func(v any) bool {
			ve, ok := v.(*tds.ValueExpr)
			if !ok {
				return false
			}
			f, isF := ve.Lit.(float64)
			return isF && ve.Dec == nil && f != 0
		}
		if got := isFloat(ge) || isFloat(le); got != c.float {
			t.Errorf("%s: a float bound is held as an expression = %v, want %v (%#v %#v)", c.where, got, c.float, ge, le)
		}
		_, geExpr := ge.(*tds.ValueExpr)
		_, leExpr := le.(*tds.ValueExpr)
		if !c.float && (geExpr || leExpr) {
			t.Errorf("%s: a plain number is held as an expression (%#v %#v)", c.where, ge, le)
		}
	}
}
