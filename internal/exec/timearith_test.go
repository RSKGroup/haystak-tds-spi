// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func taCol(name string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValCol, Col: name} }

func taCols() ([]catalog.Column, map[string]int) {
	cols := []catalog.Column{
		{Name: "d", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "t", Type: types.Type{Kind: types.Time, Name: "time"}},
		{Name: "dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "sd", Type: types.Type{Kind: types.Time, Name: "smalldatetime"}},
		{Name: "n", Type: types.Type{Kind: types.Int32}},
	}
	return cols, indexCols(cols)
}

func taEnv(from func(string) (string, string, bool)) *Env {
	cols, idx := taCols()
	env := typingEnv(cols, idx)
	env.colFrom = from
	return env
}

func taClash(ve *tds.ValueExpr, env *Env) (int, string) {
	var sqlErr *sqlError
	if err := arithClash(ve, env); errors.As(err, &sqlErr) {
		return sqlErr.number, sqlErr.Error()
	}
	return 0, ""
}

func TestADateBesideANumberIsRefusedByTheTypeBeforeAnyRow(t *testing.T) {
	from := func(col string) (string, string, bool) { return "dbo.T", col, col == "dt" || col == "sd" }
	bit := tbCast("BIT", tbInt(1))
	for _, c := range []struct {
		name string
		ve   *tds.ValueExpr
		num  int
		msg  string
	}{
		{"date times int", tbArith("*", taCol("d"), tbInt(2)), 206, "Operand type clash: date is incompatible with int"},
		{"int over date", tbArith("/", tbInt(2), taCol("d")), 206, "Operand type clash: date is incompatible with int"},
		{"time times int", tbArith("*", taCol("t"), tbInt(2)), 206, "Operand type clash: time is incompatible with int"},
		{"literal datetime times int", tbArith("*", tbCast("DATETIME", tbText("2026-01-02")), tbInt(2)), 257, "Implicit conversion from data type datetime to int is not allowed. Use the CONVERT function to run this query."},
		{"literal smalldatetime over int", tbArith("/", tbCast("SMALLDATETIME", tbText("2026-01-02")), tbInt(2)), 257, "Implicit conversion from data type smalldatetime to int is not allowed. Use the CONVERT function to run this query."},
		{"stored datetime times int", tbArith("*", taCol("dt"), tbInt(2)), 260, "Disallowed implicit conversion from data type datetime to data type int, table 'dbo.T', column 'dt'. Use the CONVERT function to run this query."},
		{"int times stored smalldatetime", tbArith("*", tbInt(2), taCol("sd")), 260, "Disallowed implicit conversion from data type smalldatetime to data type int, table 'dbo.T', column 'sd'. Use the CONVERT function to run this query."},
		{"stored date times int stays 206", tbArith("*", taCol("d"), tbInt(2)), 206, "Operand type clash: date is incompatible with int"},
		{"date times money", tbArith("*", taCol("d"), tbCast("MONEY", tbInt(1))), 206, "Operand type clash: date is incompatible with money"},
		{"date times NULL", tbArith("*", taCol("d"), tbNull()), 402, "The data types date and NULL are incompatible in the multiply operator."},
		{"NULL over datetime", tbArith("/", tbNull(), taCol("dt")), 402, "The data types NULL and datetime are incompatible in the divide operator."},
		{"date times bit", tbArith("*", taCol("d"), bit), 8117, "Operand data type date is invalid for multiply operator."},
		{"bit over date", tbArith("/", bit, taCol("d")), 8117, "Operand data type bit is invalid for divide operator."},
		{"date times text", tbArith("*", taCol("d"), tbText("7")), 8117, "Operand data type date is invalid for multiply operator."},
		{"text over datetime", tbArith("/", tbText("7"), taCol("dt")), 8117, "Operand data type varchar is invalid for divide operator."},
		{"date times time", tbArith("*", taCol("d"), taCol("t")), 8117, "Operand data type date is invalid for multiply operator."},
		{"datetime over smalldatetime", tbArith("/", taCol("dt"), taCol("sd")), 8117, "Operand data type datetime is invalid for divide operator."},
		{"date plus int is not a clash", tbArith("+", taCol("d"), tbInt(2)), 0, ""},
		{"date minus text is not a clash", tbArith("-", taCol("d"), tbText("7")), 0, ""},
		{"int times int", tbArith("*", tbInt(2), tbInt(3)), 0, ""},
		{"column times int", tbArith("*", taCol("n"), tbInt(3)), 0, ""},
	} {
		got, msg := taClash(c.ve, taEnv(from))
		if got != c.num {
			t.Errorf("%s: error %d (%s), want %d", c.name, got, msg, c.num)
			continue
		}
		if c.num != 0 && msg != c.msg {
			t.Errorf("%s: message %q, want %q", c.name, msg, c.msg)
		}
	}
}

func TestATimeClashLeavesAnOperandItCannotTypeAlone(t *testing.T) {
	ve := tbArith("*", taCol("d"), tbInt(2))
	for _, c := range []struct {
		name   string
		lk, rk moduloKind
	}{
		{"left unknown", mkUnknown, mkTime},
		{"right unknown", mkTime, mkUnknown},
		{"neither a time", mkWhole, mkWhole},
	} {
		if err := timeArithClash(ve, taEnv(nil), c.lk, "date", c.rk, "int"); err != nil {
			t.Errorf("%s: got %v, want none", c.name, err)
		}
	}
	plus := tbArith("+", taCol("d"), tbInt(2))
	if err := timeArithClash(plus, taEnv(nil), mkTime, "date", mkWhole, "int"); err != nil {
		t.Errorf("plus: got %v, want none", err)
	}
}

func TestAStoredDatetimeWithNoKnownTableIsError257(t *testing.T) {
	ve := tbArith("*", taCol("dt"), tbInt(2))
	for name, env := range map[string]*Env{
		"no source":     taEnv(nil),
		"not a table":   taEnv(func(string) (string, string, bool) { return "", "", false }),
		"a nil env map": {},
	} {
		if env.srcCols == nil {
			env.srcTypes(taCols())
		}
		if got, msg := taClash(ve, env); got != 257 {
			t.Errorf("%s: error %d (%s), want 257", name, got, msg)
		}
	}
}

func TestColumnTableSeesThroughACastToTheSameType(t *testing.T) {
	env := taEnv(func(col string) (string, string, bool) { return "dbo.T", col, true })
	for _, c := range []struct {
		name  string
		ve    *tds.ValueExpr
		ok    bool
		table string
	}{
		{"the column", taCol("dt"), true, "dbo.T"},
		{"a cast to its own type", &tds.ValueExpr{Kind: tds.ValCast, Cast: "DATETIME", Left: taCol("dt")}, true, "dbo.T"},
		{"a cast to another type", &tds.ValueExpr{Kind: tds.ValCast, Cast: "DATE", Left: taCol("dt")}, false, ""},
		{"a cast of a column of another type", &tds.ValueExpr{Kind: tds.ValCast, Cast: "DATETIME", Left: taCol("d")}, false, ""},
		{"a literal", tbText("2026-01-02"), false, ""},
		{"nothing", nil, false, ""},
	} {
		table, own, ok := columnTable(c.ve, "datetime", env)
		if ok != c.ok || table != c.table || ok && own != "dt" {
			t.Errorf("%s: got %q %q %v, want %q ok=%v", c.name, table, own, ok, c.table, c.ok)
		}
	}
	if _, _, ok := columnTable(taCol("dt"), "datetime", &Env{}); ok {
		t.Error("an env with no source named a table")
	}
}

func TestATextBesideALegacyDatetimeIsReadAsThatTypeUnderPlusAndMinus(t *testing.T) {
	text, num := tbText("2026-01-02"), tbInt(2)
	for _, c := range []struct {
		name  string
		op    string
		l, r  *tds.ValueExpr
		lk    moduloKind
		ln    string
		rk    moduloKind
		rn    string
		cast  string
		right bool
	}{
		{"datetime plus text", "+", taCol("dt"), text, mkTime, "datetime", mkText, "varchar", "DATETIME", true},
		{"text minus smalldatetime", "-", text, taCol("sd"), mkText, "varchar", mkTime, "smalldatetime", "SMALLDATETIME", false},
		{"date plus text", "+", taCol("d"), text, mkTime, "date", mkText, "varchar", "", false},
		{"datetime2 plus text", "+", taCol("dt"), text, mkTime, "datetime2", mkText, "varchar", "", false},
		{"datetime plus int", "+", taCol("dt"), num, mkTime, "datetime", mkWhole, "int", "", false},
		{"datetime times text", "*", taCol("dt"), text, mkTime, "datetime", mkText, "varchar", "", false},
	} {
		l, r := timeTextCast(tbArith(c.op, c.l, c.r), c.lk, c.ln, c.rk, c.rn)
		if c.cast == "" {
			if l != nil || r != nil {
				t.Errorf("%s: rewrote the expression", c.name)
			}
			continue
		}
		got := r
		if !c.right {
			got = l
		}
		if got == nil || got.Kind != tds.ValCast || got.Cast != c.cast {
			t.Errorf("%s: no cast to %s", c.name, c.cast)
			continue
		}
		if c.right && l != c.l || !c.right && r != c.r {
			t.Errorf("%s: the other side was changed", c.name)
		}
	}
}

func TestADatetimeBesideAnUntypedNullKeepsItsTypeUnderPlusAndMinus(t *testing.T) {
	dt := types.Type{Kind: types.Time, Name: "datetime"}
	sd := types.Type{Kind: types.Time, Name: "smalldatetime"}
	d := types.Type{Kind: types.Time, Name: "date"}
	for _, c := range []struct {
		name string
		op   string
		l, r *tds.ValueExpr
		lt   types.Type
		rt   types.Type
		want types.Type
		ok   bool
	}{
		{"datetime plus NULL", "+", taCol("dt"), tbNull(), dt, types.Type{}, dt, true},
		{"NULL minus smalldatetime", "-", tbNull(), taCol("sd"), types.Type{}, sd, sd, true},
		{"date plus NULL", "+", taCol("d"), tbNull(), d, types.Type{}, types.Type{}, false},
		{"datetime plus int", "+", taCol("dt"), tbInt(1), dt, types.Type{Kind: types.Int32}, types.Type{}, false},
		{"datetime times NULL", "*", taCol("dt"), tbNull(), dt, types.Type{}, types.Type{}, false},
	} {
		got, ok := nullTimeType(tbArith(c.op, c.l, c.r), c.lt, c.rt)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("%s: got %v %v, want %v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestASourceLabelIsTheTableAsTheFromWroteIt(t *testing.T) {
	for _, c := range []struct {
		database, schema, table, current, want string
	}{
		{"", "dbo", "T", "main", "dbo.T"},
		{"", "", "T", "main", "T"},
		{"main", "dbo", "T", "main", "dbo.T"},
		{"MAIN", "dbo", "T", "main", "dbo.T"},
		{"other", "dbo", "T", "main", "other.dbo.T"},
	} {
		if got := sourceLabel(c.database, c.schema, c.table, c.current); got != c.want {
			t.Errorf("%+v: got %q, want %q", c, got, c.want)
		}
	}
}

func TestEachColumnNamesTheTableItCameFromNotItsAlias(t *testing.T) {
	cols := []catalog.Column{
		{Name: "a.dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "b.dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "s.dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "c.dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
	}
	idx := map[string]int{"a.dt": 0, "b.dt": 1, "s.dt": 2, "c.dt": 3}
	q := &tds.Query{
		Table: "items", Schema: "dbo", FromAlias: "a",
		Joins: []tds.Join{
			{Table: "orders", Schema: "sales", Alias: "b"},
			{Table: "other", Database: "elsewhere", Schema: "dbo", Alias: "c"},
			{Alias: "s", FromSub: &tds.Query{}},
		},
	}
	from := columnSource(q, cols, idx, "main")
	for _, c := range []struct{ col, table, own string }{
		{"a.dt", "dbo.items", "dt"},
		{"b.dt", "sales.orders", "dt"},
		{"c.dt", "elsewhere.dbo.other", "dt"},
		{"s.dt", "s", "dt"},
	} {
		table, own, ok := from(c.col)
		if !ok || table != c.table || own != c.own {
			t.Errorf("%s: got %q %q %v, want %q %q", c.col, table, own, ok, c.table, c.own)
		}
	}
	if _, _, ok := from("missing"); ok {
		t.Error("a column that is not in the source named a table")
	}
}

func TestAnUnqualifiedColumnOfOneTableNamesItAndOfAJoinNamesNone(t *testing.T) {
	cols := []catalog.Column{{Name: "dt", Type: types.Type{Kind: types.Time, Name: "datetime"}}}
	idx := map[string]int{"dt": 0}
	one := columnSource(&tds.Query{Table: "items", Schema: "dbo"}, cols, idx, "main")
	if table, own, ok := one("dt"); !ok || table != "dbo.items" || own != "dt" {
		t.Errorf("one table: got %q %q %v", table, own, ok)
	}
	aliased := columnSource(&tds.Query{Table: "items", Schema: "dbo", FromAlias: "x"}, cols, idx, "main")
	if table, _, ok := aliased("dt"); !ok || table != "dbo.items" {
		t.Errorf("an aliased table: got %q %v", table, ok)
	}
	joined := columnSource(&tds.Query{Table: "items", Schema: "dbo", Joins: []tds.Join{{Table: "o", Schema: "dbo"}}}, cols, idx, "main")
	if _, _, ok := joined("dt"); ok {
		t.Error("a bare column of a join named a table")
	}
	derived := columnSource(&tds.Query{FromAlias: "v", FromSub: &tds.Query{}}, cols, idx, "main")
	if table, _, ok := derived("dt"); !ok || table != "v" {
		t.Errorf("a derived table: got %q %v, want v", table, ok)
	}
	if columnSource(nil, cols, idx, "main") != nil {
		t.Error("a nil query gave a source")
	}
}

func TestASourceIsNamedByTheTextTheFromWroteForItAndByItsPartsOnlyWhereThereIsNone(t *testing.T) {
	cols := []catalog.Column{
		{Name: "a.dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "b.dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "c.dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
	}
	idx := map[string]int{"a.dt": 0, "b.dt": 1, "c.dt": 2}
	q := &tds.Query{
		Database: "main", Schema: "dbo", Table: "items", Written: "main..items", FromAlias: "a",
		Joins: []tds.Join{
			{Database: "main", Schema: "dbo", Table: "orders", Written: "MAIN.dbo.Orders", Alias: "b"},
			{Database: "main", Schema: "dbo", Table: "lines", Alias: "c"},
		},
	}
	from := columnSource(q, cols, idx, "main")
	for _, c := range []struct{ col, table string }{
		{"a.dt", "main..items"},
		{"b.dt", "MAIN.dbo.Orders"},
		{"c.dt", "dbo.lines"},
	} {
		if table, _, ok := from(c.col); !ok || table != c.table {
			t.Errorf("%s: got %q %v, want %q", c.col, table, ok, c.table)
		}
	}
}
