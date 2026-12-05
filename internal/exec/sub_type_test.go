// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func subTypeEnv() *Env {
	cols := []catalog.Column{
		{Name: "n", Type: types.Type{Kind: types.Int32}},
		{Name: "dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "sm", Type: types.Type{Kind: types.Time, Name: "smalldatetime"}},
		{Name: "nv", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 10}},
		{Name: "vb", Type: types.Type{Kind: types.Bytes, MaxLen: 20}},
		{Name: "rl", Type: types.Type{Kind: types.Float64, Name: "real"}},
		{Name: "fl", Type: types.Type{Kind: types.Float64}},
	}
	return typingEnv(cols, indexCols(cols))
}

func typeOfSub(t types.Type) *types.Type { return &t }

func TestTheTypeOfTheColumnOfASubSelectIsTheOneTheEngineKeptOrTheProbeAnswers(t *testing.T) {
	env := subTypeEnv()
	kept := &tds.Predicate{Op: tds.OpIn, SubType: typeOfSub(types.Type{Kind: types.Time, Name: "datetime"})}
	if got, ok := subListType(env, kept); !ok || got.Name != "datetime" {
		t.Errorf("a type the engine kept: %v %v", got, ok)
	}
	if got, ok := subListType(nil, kept); !ok || got.Name != "datetime" {
		t.Errorf("a type the engine kept needs no env: %v %v", got, ok)
	}
	probes := 0
	env.SubType = func([]catalog.Column, map[string]int, *tds.Query) (types.Type, bool) {
		probes++
		return types.Type{Kind: types.Int64}, true
	}
	probed := &tds.Predicate{Op: tds.OpIn, Sub: &tds.Query{}}
	for i := 0; i < 3; i++ {
		if got, ok := subListType(env, probed); !ok || got.Kind != types.Int64 {
			t.Errorf("a probed type: %v %v", got, ok)
		}
	}
	if probes != 1 {
		t.Errorf("the probe ran %d times, want once for a sub-select", probes)
	}
	for name, p := range map[string]*tds.Predicate{
		"a list written out": {Op: tds.OpIn, Value: []any{int64(1)}},
		"a comparison":       {Op: tds.OpEq, Value: int64(1)},
	} {
		if _, ok := subListType(env, p); ok {
			t.Errorf("%s has no sub-select type", name)
		}
	}
	if _, ok := subListType(&Env{}, probed); ok {
		t.Error("an env that cannot probe knows no type")
	}
	if _, ok := subListType(&Env{SubType: env.SubType}, probed); ok {
		t.Error("an env that has no plans to keep the answer in knows no type")
	}
	if _, ok := subListType(nil, probed); ok {
		t.Error("no env knows no type")
	}
	if isSubList(&tds.Predicate{Op: tds.OpIn}) || !isSubList(probed) || !isSubList(kept) {
		t.Error("a sub list is a predicate that holds a sub-select or the type of one")
	}
}

func TestTheItemsASubSelectComparisonStandsFor(t *testing.T) {
	env := subTypeEnv()
	dt := typeOfSub(types.Type{Kind: types.Time, Name: "datetime"})
	cases := []struct {
		name  string
		p     *tds.Predicate
		count int
		ok    bool
	}{
		{"a comparison", &tds.Predicate{Op: tds.OpEq, Value: int64(1)}, 1, true},
		{"a literal list", &tds.Predicate{Op: tds.OpIn, Value: []any{int64(1), int64(2)}}, 2, true},
		{"a sub-select list", &tds.Predicate{Op: tds.OpIn, Value: []any{int64(1), int64(2), int64(3)}, SubType: dt}, 1, true},
		{"ANY", &tds.Predicate{Op: tds.OpAny, Cmp: tds.OpEq, Value: []any{int64(1)}, SubType: dt}, 1, true},
		{"ALL", &tds.Predicate{Op: tds.OpAll, Cmp: tds.OpLt, Value: []any{}, SubType: dt}, 1, true},
		{"ANY of a type that is not known", &tds.Predicate{Op: tds.OpAny, Cmp: tds.OpEq, Sub: &tds.Query{}}, 0, false},
		{"ANY of no sub-select", &tds.Predicate{Op: tds.OpAny, Cmp: tds.OpEq, Value: []any{int64(1)}}, 0, false},
		{"a LIKE", &tds.Predicate{Op: tds.OpLike, Value: "a"}, 0, false},
		{"an IS NULL", &tds.Predicate{Op: tds.OpIsNull}, 0, false},
	}
	for _, c := range cases {
		items, ok := predItems(c.p, env)
		if ok != c.ok || len(items) != c.count {
			t.Errorf("%s: %d items, ok %v; want %d, %v", c.name, len(items), ok, c.count, c.ok)
		}
	}
	items, _ := predItems(cases[2].p, env)
	stand := items[0].(*tds.ValueExpr)
	if stand.Kind != tds.ValSubquery || stand.SubType == nil || stand.SubType.Name != "datetime" || !stand.SubType.Nullable {
		t.Errorf("the stand-in is an operand of the column type, which may be NULL: %+v", stand)
	}
	if got := env.typeOf(stand); got.Kind != types.Time || got.Name != "datetime" {
		t.Errorf("the stand-in is typed %v", got)
	}
	if dt.Nullable {
		t.Error("the type the engine kept is not changed")
	}
}

func TestTheTypeOfTheRightSideOfAPredicateIsThatOfAColumnOfASubSelectOnlyBesideAnyOrAll(t *testing.T) {
	env := subTypeEnv()
	nv := typeOfSub(types.Type{Kind: types.String, Name: "nvarchar"})
	cases := []struct {
		name string
		p    *tds.Predicate
		kind types.Kind
	}{
		{"an expression", &tds.Predicate{Op: tds.OpEq, Value: colOf("dt")}, types.Time},
		{"a column", &tds.Predicate{Op: tds.OpEq, Value: tds.ColRef{Name: "vb"}}, types.Bytes},
		{"ANY of a sub-select", &tds.Predicate{Op: tds.OpAny, Cmp: tds.OpEq, SubType: nv}, types.String},
		{"ALL of a sub-select", &tds.Predicate{Op: tds.OpAll, Cmp: tds.OpEq, SubType: nv}, types.String},
		{"IN reads its list", &tds.Predicate{Op: tds.OpIn, SubType: nv, Value: []any{"a"}}, types.Unknown},
		{"a bare number", &tds.Predicate{Op: tds.OpEq, Value: int64(1)}, types.Unknown},
		{"ANY of a list", &tds.Predicate{Op: tds.OpAny, Value: []any{"a"}}, types.Unknown},
	}
	for _, c := range cases {
		if got := rightTypeOf(env, c.p); got.Kind != c.kind {
			t.Errorf("%s: %v, want kind %v", c.name, got, c.kind)
		}
	}
	if got := predValueType(env, &tds.Predicate{Op: tds.OpEq, Value: int64(1)}); got.Kind != types.Int32 {
		t.Errorf("a bare whole number is an int: %v", got)
	}
	if got := predValueType(env, &tds.Predicate{Op: tds.OpAny, SubType: nv}); got.Kind != types.String {
		t.Errorf("the column of a sub-select: %v", got)
	}
}

func TestAMemberOfAListIsAnNvarcharWhereItWasWrittenSoOrItsSubSelectIsOne(t *testing.T) {
	env := subTypeEnv()
	nv := typeOfSub(types.Type{Kind: types.String, Name: "nvarchar"})
	vc := typeOfSub(types.Type{Kind: types.String, Name: "varchar"})
	cases := []struct {
		name string
		p    *tds.Predicate
		i    int
		want bool
	}{
		{"written N", &tds.Predicate{Op: tds.OpIn, ValueNational: []bool{false, true}}, 1, true},
		{"written plain", &tds.Predicate{Op: tds.OpIn, ValueNational: []bool{false, true}}, 0, false},
		{"past the marks", &tds.Predicate{Op: tds.OpIn, ValueNational: []bool{true}}, 5, false},
		{"no marks", &tds.Predicate{Op: tds.OpIn}, 0, false},
		{"an nvarchar column", &tds.Predicate{Op: tds.OpIn, SubType: nv}, 3, true},
		{"a varchar column", &tds.Predicate{Op: tds.OpIn, SubType: vc}, 3, false},
	}
	for _, c := range cases {
		if got := memberNational(env, c.p, c.i); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if _, national := subNationalList(env, &tds.Predicate{Op: tds.OpIn, SubType: nv}); !national {
		t.Error("an nvarchar column is national")
	}
	if _, national := subNationalList(env, &tds.Predicate{Op: tds.OpIn, SubType: vc}); national {
		t.Error("a varchar column is not")
	}
	if _, national := subNationalList(env, &tds.Predicate{Op: tds.OpIn, ValueNational: []bool{true}}); national {
		t.Error("a list written out is no sub-select")
	}
}

func TestADecimalIsANumericWhereALiteralOrACastToNumericGivesItsNameAndAnyOtherIsADecimal(t *testing.T) {
	dec := types.Type{Kind: types.Decimal, Precision: 5, Scale: 2}
	lit := &tds.ValueExpr{Kind: tds.ValLit, Lit: 1.5, Dec: &sqlvalue.Decimal{}}
	whole := wholeLit(1)
	castOf := func(name string, of *tds.ValueExpr) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValCast, Cast: name, Left: of}
	}
	sumOf := func(l, r *tds.ValueExpr) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: l, Right: r}
	}
	one := func(ve *tds.ValueExpr) *tds.Query { return &tds.Query{Select: []tds.SelectItem{{Expr: ve}}} }
	cases := []struct {
		name string
		q    *tds.Query
		in   types.Type
		want string
	}{
		{"a decimal literal", one(lit), dec, "numeric"},
		{"a whole literal past an int", one(wholeLit(2147483648)), dec, "numeric"},
		{"a whole literal below an int", one(wholeLit(-2147483649)), dec, "numeric"},
		{"a whole literal of an int", one(wholeLit(2147483647)), dec, ""},
		{"the least int", one(wholeLit(-2147483648)), dec, ""},
		{"a sum of a decimal literal", one(sumOf(colOf("price"), lit)), dec, "numeric"},
		{"a sum with the literal on the left", one(sumOf(lit, colOf("price"))), dec, "numeric"},
		{"a cast to numeric of a column", one(castOf("NUMERIC", colOf("price"))), dec, "numeric"},
		{"a cast to numeric of a literal", one(castOf("NUMERIC", lit)), dec, "numeric"},
		{"a cast to decimal", one(castOf("DECIMAL", lit)), dec, ""},
		{"a cast to decimal and a whole number", one(sumOf(castOf("DECIMAL", colOf("price")), whole)), dec, ""},
		{"a cast to decimal and a decimal literal", one(sumOf(castOf("DECIMAL", colOf("price")), lit)), dec, "numeric"},
		{"a column", one(colOf("price")), dec, ""},
		{"a column and a whole number", one(sumOf(colOf("price"), whole)), dec, ""},
		{"a function of a decimal literal", one(&tds.ValueExpr{Kind: tds.ValFunc, Func: "ROUND", Args: []*tds.ValueExpr{lit, whole}}), dec, "numeric"},
		{"a function of a decimal", one(&tds.ValueExpr{Kind: tds.ValFunc, Func: "ABS", Args: []*tds.ValueExpr{colOf("price")}}), dec, ""},
		{"a case with a decimal literal in a branch", one(&tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Result: lit}}, Else: colOf("price")}), dec, "numeric"},
		{"a case with a decimal literal in the else", one(&tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Result: colOf("price")}}, Else: lit}), dec, "numeric"},
		{"a case of decimals", one(&tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Result: colOf("price")}}, Else: colOf("price")}), dec, ""},
		{"an aggregate of a cast to numeric", &tds.Query{Select: []tds.SelectItem{{Agg: tds.AggMax, ArgExpr: castOf("NUMERIC", colOf("price"))}}}, dec, "numeric"},
		{"an aggregate of a column", &tds.Query{Select: []tds.SelectItem{{Agg: tds.AggMax, ArgExpr: colOf("price")}}}, dec, ""},
		{"a plain column", &tds.Query{Select: []tds.SelectItem{{Column: "price"}}}, dec, ""},
		{"two columns", &tds.Query{Select: []tds.SelectItem{{Expr: lit}, {Expr: lit}}}, dec, ""},
		{"no column", &tds.Query{}, dec, ""},
		{"a type that has a name", one(lit), types.Type{Kind: types.Decimal, Name: "money"}, "money"},
		{"not a decimal", one(lit), types.Type{Kind: types.Float64}, ""},
	}
	for _, c := range cases {
		if got := SubSelectType(c.q, c.in); got.Name != c.want {
			t.Errorf("%s: named %q, want %q", c.name, got.Name, c.want)
		}
	}
}

func TestANumberBesideTheValuesOfASubSelectOfDatetimesIsReadAsTheDaysItCounts(t *testing.T) {
	env := subTypeEnv()
	dt := typeOfSub(types.Type{Kind: types.Time, Name: "datetime"})
	sm := typeOfSub(types.Type{Kind: types.Time, Name: "smalldatetime"})
	noon := time.Date(1900, 1, 2, 12, 0, 0, 0, time.UTC)
	list := []any{noon}
	if got, err := timeNumberLeft(env, &tds.Predicate{Op: tds.OpIn, SubType: dt}, 1.5, list); err != nil || got != noon {
		t.Errorf("a float: %v %v", got, err)
	}
	if got, err := timeNumberLeft(env, &tds.Predicate{Op: tds.OpIn, SubType: dt}, int64(1), list); err != nil || got != time.Date(1900, 1, 2, 0, 0, 0, 0, time.UTC) {
		t.Errorf("a whole number: %v %v", got, err)
	}
	if _, err := timeNumberLeft(env, &tds.Predicate{Op: tds.OpIn, SubType: dt}, int64(3000000), list); err == nil || err.Error() != overflowDatetime {
		t.Errorf("past the type: %v", err)
	}
	if _, err := timeNumberLeft(env, &tds.Predicate{Op: tds.OpIn, SubType: sm}, int64(65536), list); err == nil || err.Error() != "Arithmetic overflow error converting expression to data type smalldatetime." {
		t.Errorf("past a smalldatetime: %v", err)
	}
	if got, err := timeNumberLeft(env, &tds.Predicate{Op: tds.OpIn, SubType: sm}, int64(65535), list); err != nil || got == int64(65535) {
		t.Errorf("a smalldatetime in range: %v %v", got, err)
	}
	for name, c := range map[string]struct {
		p    *tds.Predicate
		v    any
		list []any
	}{
		"a sub-select that answered no value":   {&tds.Predicate{Op: tds.OpIn, SubType: dt}, int64(3000000), nil},
		"a sub-select that answered only NULLs": {&tds.Predicate{Op: tds.OpIn, SubType: dt}, int64(3000000), []any{nil, nil}},
		"a list written out":                    {&tds.Predicate{Op: tds.OpIn}, int64(3000000), list},
		"a sub-select of numbers":               {&tds.Predicate{Op: tds.OpIn, SubType: typeOfSub(types.Type{Kind: types.Int32})}, int64(3000000), list},
		"a sub-select of dates":                 {&tds.Predicate{Op: tds.OpIn, SubType: typeOfSub(types.Type{Kind: types.Time, Name: "date"})}, int64(3000000), list},
		"a text":                                {&tds.Predicate{Op: tds.OpIn, SubType: dt}, "abc", list},
		"a NULL":                                {&tds.Predicate{Op: tds.OpIn, SubType: dt}, nil, list},
		"a type that is not known":              {&tds.Predicate{Op: tds.OpIn, Sub: &tds.Query{}}, int64(3000000), list},
	} {
		if got, err := timeNumberLeft(env, c.p, c.v, c.list); err != nil || got != c.v {
			t.Errorf("%s is read as it is: %v %v", name, got, err)
		}
	}
}

func TestACompileTimeNumberPastADatetimeBesideASubSelectOfDatetimesIsRefusedBeforeAnyRow(t *testing.T) {
	env := subTypeEnv()
	dt := typeOfSub(types.Type{Kind: types.Time, Name: "datetime"})
	num := typeOfSub(types.Type{Kind: types.Int64})
	big := wholeLit(3000000)
	cases := []struct {
		name string
		p    *tds.Predicate
		want string
	}{
		{"a constant IN an empty sub-select of datetimes", &tds.Predicate{LeftExpr: big, Op: tds.OpIn, Value: []any(nil), SubType: dt}, overflowDatetime},
		{"a constant ANY of a sub-select of datetimes", &tds.Predicate{LeftExpr: big, Op: tds.OpAny, Cmp: tds.OpEq, Value: []any(nil), SubType: dt}, overflowDatetime},
		{"a constant in range", &tds.Predicate{LeftExpr: wholeLit(2), Op: tds.OpIn, Value: []any(nil), SubType: dt}, ""},
		{"a datetime IN a sub-select of numbers", &tds.Predicate{Column: "dt", Op: tds.OpIn, Value: []any{int64(3000000)}, SubType: num}, ""},
		{"a column IN a sub-select of datetimes", &tds.Predicate{Column: "n", Op: tds.OpIn, Value: []any(nil), SubType: dt}, ""},
		{"a sub-select whose type is not known", &tds.Predicate{LeftExpr: big, Op: tds.OpIn, Sub: &tds.Query{}}, ""},
	}
	for _, c := range cases {
		err := timeDaysClash(c.p, env)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestASubSelectIsNotFoldedWhateverItAnswered(t *testing.T) {
	left := &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(3000000)}
	if _, folded := foldPair(&tds.Predicate{LeftExpr: left, Op: tds.OpIn, Value: []any(nil)}); !folded {
		t.Error("a literal beside a list written out is folded")
	}
	if _, folded := foldPair(&tds.Predicate{LeftExpr: left, Op: tds.OpIn, Value: []any(nil), SubType: typeOfSub(types.Type{Kind: types.Int32})}); folded {
		t.Error("a literal beside the values of a sub-select is read for each row")
	}
}

func TestARealBesideTheValuesOfASubSelectIsConvertedOnlyToTheirType(t *testing.T) {
	env := subTypeEnv()
	flt := typeOfSub(types.Type{Kind: types.Float64})
	rl := typeOfSub(types.Type{Kind: types.Float64, Name: "real"})
	dec := typeOfSub(types.Type{Kind: types.Decimal, Precision: 5, Scale: 2})
	f := 0.1
	r := float64(float32(0.1))
	left := func(col string) *tds.Predicate { return &tds.Predicate{Column: col, Op: tds.OpIn} }
	sub := func(col string, t *types.Type) *tds.Predicate {
		p := left(col)
		p.SubType = t
		return p
	}
	if v, list := realIn(env, sub("rl", flt), r, []any{f}); v != r || list[0] != f {
		t.Errorf("a real beside a float stays as it is and the float stays: %v %v", v, list)
	}
	if _, list := realIn(env, sub("rl", rl), r, []any{f}); list[0] != r {
		t.Errorf("a real beside a real: the member is the float32: %v", list)
	}
	if _, list := realIn(env, sub("rl", dec), r, []any{f}); list[0] != r {
		t.Errorf("a real beside a decimal: the member is converted to a real: %v", list)
	}
	if _, list := realIn(env, left("rl"), r, []any{f}); list[0] != r {
		t.Errorf("a real beside a list written out: the member is converted: %v", list)
	}
	if v, list := realIn(env, sub("fl", rl), f, []any{r}); v != f || list[0] != r {
		t.Errorf("a float beside a real stays a float: %v %v", v, list)
	}
	dv := mustDec(t, "0.1")
	lit := &tds.Predicate{LeftExpr: &tds.ValueExpr{Kind: tds.ValLit, Lit: 0.1, Dec: &dv}, Op: tds.OpIn, SubType: rl}
	if v, _ := realIn(env, lit, 0.1, []any{r}); v != r {
		t.Errorf("a decimal literal beside a real is converted to a real: %v", v)
	}
	if v, list := realIn(env, sub("n", flt), int64(1), []any{f}); v != int64(1) || list[0] != f {
		t.Errorf("no real: %v %v", v, list)
	}
	anyP := &tds.Predicate{Column: "rl", Op: tds.OpAny, Cmp: tds.OpEq, SubType: flt}
	if l, rr := realOperands(env, anyP, r, f); l != r || rr != f {
		t.Errorf("a real ANY a float: %v %v", l, rr)
	}
	anyReal := &tds.Predicate{Column: "fl", Op: tds.OpAny, Cmp: tds.OpEq, SubType: rl}
	if l, rr := realOperands(env, anyReal, f, r); l != f || rr != r {
		t.Errorf("a float ANY a real: %v %v", l, rr)
	}
	if math.Float64bits(r) == math.Float64bits(f) {
		t.Fatal("the real and the float of 0.1 differ")
	}
}

func mustDec(t *testing.T, s string) sqlvalue.Decimal {
	t.Helper()
	d, ok := sqlvalue.ParseDecimal(s)
	if !ok {
		t.Fatalf("not a decimal: %s", s)
	}
	return d
}

func TestABinaryBesideTheValuesOfASubSelectOfNvarcharsIsReadAsUTF16(t *testing.T) {
	env := subTypeEnv()
	nv := typeOfSub(types.Type{Kind: types.String, Name: "nvarchar"})
	vc := typeOfSub(types.Type{Kind: types.String, Name: "varchar"})
	a := []byte{0x41, 0}
	if got, ok := binaryNationalIn(env, &tds.Predicate{Column: "vb", Op: tds.OpIn, SubType: nv}, a, []any{"B", "A"}); !ok || got != truthTrue {
		t.Errorf("0x4100 IN an nvarchar column: %v %v", got, ok)
	}
	if got, ok := binaryNationalIn(env, &tds.Predicate{Column: "vb", Op: tds.OpIn, SubType: nv}, a, []any{"B", nil}); !ok || got != truthUnknown {
		t.Errorf("beside a NULL: %v %v", got, ok)
	}
	if _, ok := binaryNationalIn(env, &tds.Predicate{Column: "vb", Op: tds.OpIn, SubType: vc}, a, []any{"A"}); ok {
		t.Error("beside a varchar column the plain IN answers")
	}
	if got, ok := binaryNationalIn(env, &tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: typeOfSub(types.Type{Kind: types.Bytes})}, "A", []any{a}); !ok || got != truthTrue {
		t.Errorf("an nvarchar IN a binary column: %v %v", got, ok)
	}
	anyP := &tds.Predicate{Column: "vb", Op: tds.OpAny, Cmp: tds.OpEq, SubType: nv}
	if l, r := binaryNationalOperands(env, anyP, a, "A"); l != "A" || r != "A" {
		t.Errorf("0x4100 = ANY of an nvarchar column: %v %v", l, r)
	}
	anyVarchar := &tds.Predicate{Column: "vb", Op: tds.OpAny, Cmp: tds.OpEq, SubType: vc}
	if l, _ := binaryNationalOperands(env, anyVarchar, a, "A"); l == "A" {
		t.Error("beside a varchar column the binary is not read as UTF-16")
	}
}

func TestTheRightSideOfAnAnyOrAllOverASubSelectIsAnOperandOfTheTypeOfItsColumn(t *testing.T) {
	env := subTypeEnv()
	dt := typeOfSub(types.Type{Kind: types.Time, Name: "datetime"})
	for _, op := range []tds.Op{tds.OpAny, tds.OpAll} {
		p := &tds.Predicate{Column: "n", Op: op, Cmp: tds.OpEq, Value: []any{}, SubType: dt}
		if got := rightOf(env, p); got == nil || env.typeOf(got).Name != "datetime" {
			t.Errorf("op %v: %+v", op, got)
		}
	}
	for name, p := range map[string]*tds.Predicate{
		"IN":                        {Column: "n", Op: tds.OpIn, SubType: dt},
		"a comparison":              {Column: "n", Op: tds.OpEq, Value: int64(1)},
		"ANY of a list":             {Column: "n", Op: tds.OpAny, Cmp: tds.OpEq, Value: []any{int64(1)}},
		"ANY whose type is unknown": {Column: "n", Op: tds.OpAny, Cmp: tds.OpEq, Sub: &tds.Query{}},
	} {
		if got := rightOf(env, p); got != nil {
			t.Errorf("%s has no right operand: %+v", name, got)
		}
	}
	if got := rightOf(env, &tds.Predicate{Column: "n", Op: tds.OpEq, Value: colOf("dt")}); got == nil || got.Col != "dt" {
		t.Errorf("a comparison of a column: %+v", got)
	}
}

func TestATextBesideTheValuesOfASubSelectIsReadAsTheTypeOfItsColumn(t *testing.T) {
	env := subTypeEnv()
	dt := typeOfSub(types.Type{Kind: types.Time, Name: "datetime"})
	mo := typeOfSub(types.Type{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"})
	vc := typeOfSub(types.Type{Kind: types.String, Name: "varchar"})
	noon := time.Date(1900, 1, 2, 12, 0, 0, 0, time.UTC)
	list := []any{noon}
	if got, err := subTextLeft(env, &tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: dt}, "1900-01-02 12:00", list); err != nil || got != noon {
		t.Errorf("a text beside datetimes: %v %v", got, err)
	}
	if _, err := subTextLeft(env, &tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: dt}, "abc", list); err == nil || err.Error() != "Conversion failed when converting date and/or time from character string." {
		t.Errorf("a text that is no date: %v", err)
	}
	if got, err := subTextLeft(env, &tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: mo}, "$1.5", []any{1.5}); err != nil || got == "$1.5" {
		t.Errorf("a text beside money: %v %v", got, err)
	}
	if _, err := subTextLeft(env, &tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: mo}, "abc", []any{1.5}); err == nil {
		t.Error("a text that is no money")
	}
	for name, c := range map[string]struct {
		p    *tds.Predicate
		v    any
		list []any
	}{
		"no value":           {&tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: dt}, "abc", nil},
		"only NULLs":         {&tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: dt}, "abc", []any{nil}},
		"a number":           {&tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: dt}, int64(1), list},
		"a NULL":             {&tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: dt}, nil, list},
		"a column of texts":  {&tds.Predicate{Column: "nv", Op: tds.OpIn, SubType: vc}, "abc", []any{"abc"}},
		"a list written out": {&tds.Predicate{Column: "nv", Op: tds.OpIn}, "abc", []any{"abc"}},
		"a type not known":   {&tds.Predicate{Column: "nv", Op: tds.OpIn, Sub: &tds.Query{}}, "abc", list},
	} {
		if got, err := subTextLeft(env, c.p, c.v, c.list); err != nil || got != c.v {
			t.Errorf("%s is read as it is: %v %v", name, got, err)
		}
	}
}

func TestABinaryBesideTheValuesOfASubSelectOfWholeNumbersIsReadAsTheTypeOfItsColumn(t *testing.T) {
	env := subTypeEnv()
	four := []byte{0, 1, 0, 1}
	for name, c := range map[string]struct {
		t    types.Kind
		want int64
	}{
		"a smallint": {types.Int16, 1},
		"a tinyint":  {types.Int8, 1},
		"an int":     {types.Int32, 65537},
		"a bigint":   {types.Int64, 65537},
	} {
		p := &tds.Predicate{Column: "vb", Op: tds.OpIn, SubType: typeOfSub(types.Type{Kind: c.t})}
		if got := subBinaryLeft(env, p, four, []any{int64(1)}); got != c.want {
			t.Errorf("%s: %v, want %d", name, got, c.want)
		}
	}
	p := &tds.Predicate{Column: "vb", Op: tds.OpIn, SubType: typeOfSub(types.Type{Kind: types.Int16})}
	for name, c := range map[string]struct {
		p    *tds.Predicate
		v    any
		list []any
	}{
		"no value":           {p, four, nil},
		"only NULLs":         {p, four, []any{nil}},
		"a text":             {p, "abc", []any{int64(1)}},
		"a column of texts":  {&tds.Predicate{Column: "vb", Op: tds.OpIn, SubType: typeOfSub(types.Type{Kind: types.String})}, four, []any{"a"}},
		"a list written out": {&tds.Predicate{Column: "vb", Op: tds.OpIn}, four, []any{int64(1)}},
	} {
		got := subBinaryLeft(env, c.p, c.v, c.list)
		if b, ok := c.v.([]byte); ok {
			if gb, ok := got.([]byte); !ok || string(gb) != string(b) {
				t.Errorf("%s is read as it is: %v", name, got)
			}
		} else if got != c.v {
			t.Errorf("%s is read as it is: %v", name, got)
		}
	}
}
