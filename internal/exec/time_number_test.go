// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func timeNumberEnv() *Env {
	cols := []catalog.Column{
		{Name: "n", Type: types.Type{Kind: types.Int32}},
		{Name: "dd", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "x3", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 3}},
		{Name: "tx", Type: types.Type{Kind: types.Time, Name: "timestamp"}},
	}
	return typingEnv(cols, indexCols(cols))
}

func TestADateBesideANumberAPredicateHoldsAsItIsIsError206(t *testing.T) {
	env := timeNumberEnv()
	clash := "Operand type clash: "
	dec, _ := sqlvalue.ParseDecimal("2.5")
	cases := []struct {
		name string
		p    *tds.Predicate
		want string
	}{
		{"a whole number", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: int64(300)}, clash + "date is incompatible with smallint"},
		{"a float read as the decimal it was written from", &tds.Predicate{Column: "dd", Op: tds.OpLt, Value: 2.5}, clash + "date is incompatible with numeric"},
		{"a decimal", &tds.Predicate{Column: "dd", Op: tds.OpGe, Value: dec}, clash + "date is incompatible with numeric"},
		{"a column reference", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: tds.ColRef{Name: "n"}}, clash + "date is incompatible with int"},
		{"a column reference on the left of a number column", &tds.Predicate{Column: "n", Op: tds.OpEq, Value: tds.ColRef{Name: "dd"}}, clash + "date is incompatible with int"},
		{"an IN list that names the last member", &tds.Predicate{Column: "dd", Op: tds.OpIn, Value: []any{int64(1), 2.5}}, clash + "date is incompatible with numeric"},
		{"an IN list whose last member is no number", &tds.Predicate{Column: "dd", Op: tds.OpIn, Value: []any{int64(1), "2026-03-06"}}, clash + "date is incompatible with tinyint"},
		{"an IN list of numbers beside a number", &tds.Predicate{Column: "n", Op: tds.OpIn, Value: []any{int64(1), 2.5}}, ""},
		{"a NULL", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: nil}, ""},
		{"a text", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: "2026-03-06"}, ""},
		{"a binary", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: []byte{1}}, ""},
		{"a LIKE", &tds.Predicate{Column: "dd", Op: tds.OpLike, Value: int64(1)}, ""},
		{"an IS NULL", &tds.Predicate{Column: "dd", Op: tds.OpIsNull}, ""},
		{"a datetime2 beside a date", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: colOf("x3")}, ""},
		{"a date of a type SQL Server has no name for", &tds.Predicate{Column: "tx", Op: tds.OpEq, Value: int64(1)}, ""},
	}
	for _, c := range cases {
		err := timeNumberClash(c.p, env)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestADateBesideANumberIsLeftAloneWhereTheEngineCannotTypeIt(t *testing.T) {
	p := &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: int64(1)}
	if err := timeNumberClash(p, nil); err != nil {
		t.Errorf("no env: %v", err)
	}
	if err := timeNumberClash(p, &Env{}); err != nil {
		t.Errorf("an env that types nothing: %v", err)
	}
	if err := timeNumberClash(&tds.Predicate{Op: tds.OpEq, Value: int64(1)}, timeNumberEnv()); err != nil {
		t.Errorf("no left side: %v", err)
	}
}
