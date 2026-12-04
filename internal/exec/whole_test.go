// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"math"
	"math/big"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func numberOfErr(t *testing.T, err error) int {
	t.Helper()
	var num interface{ SQLNumber() int }
	if !errors.As(err, &num) {
		t.Fatalf("error %v has no number", err)
	}
	return num.SQLNumber()
}

func TestAWholeOperationOverflowsExactlyWhereA64BitResultDoes(t *testing.T) {
	min, max := int64(math.MinInt64), int64(math.MaxInt64)
	cases := []struct {
		op      string
		a, b    int64
		want    int64
		wantErr bool
	}{
		{"+", max, 1, 0, true}, {"+", max - 1, 1, max, false}, {"+", min, -1, 0, true}, {"+", min, min, 0, true}, {"+", min + 1, -1, min, false}, {"+", max, min, -1, false},
		{"-", min, 1, 0, true}, {"-", min + 1, 1, min, false}, {"-", max, -1, 0, true}, {"-", -1, min, max, false}, {"-", 0, min, 0, true},
		{"*", max, 2, 0, true}, {"*", 3037000500, 3037000500, 0, true}, {"*", 3037000499, 3037000499, 9223372030926249001, false},
		{"*", min, -1, 0, true}, {"*", -1, min, 0, true}, {"*", min, 1, min, false}, {"*", 0, min, 0, false}, {"*", min, 0, 0, false},
		{"/", min, -1, 0, true}, {"/", min, 1, min, false}, {"/", 7, 2, 3, false}, {"/", -7, 2, -3, false},
		{"%", 7, 3, 1, false}, {"%", -7, 3, -1, false}, {"%", 7, -3, 1, false}, {"%", min, -1, 0, false}, {"%", 5, -1, 0, false},
	}
	for _, c := range cases {
		got, err := wholeOp(c.op, c.a, c.b)
		if (err != nil) != c.wantErr || (err == nil && got != c.want) {
			t.Errorf("%d %s %d = %d (%v), want %d (error %v)", c.a, c.op, c.b, got, err, c.want, c.wantErr)
		}
		if err != nil && numberOfErr(t, err) != 8115 {
			t.Errorf("%d %s %d: error %v, want 8115", c.a, c.op, c.b, err)
		}
	}
	for _, op := range []string{"/", "%"} {
		if _, err := wholeOp(op, 7, 0); !errors.Is(err, sqlvalue.ErrDivideByZero) {
			t.Errorf("7 %s 0: error %v, want a divide by zero", op, err)
		}
	}
}

func lit(n int64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: n} }

func wholeEnv() *Env {
	cols := []catalog.Column{
		{Name: "t", Type: types.Type{Kind: types.Int8}}, {Name: "s", Type: types.Type{Kind: types.Int16}},
		{Name: "i", Type: types.Type{Kind: types.Int32}}, {Name: "b", Type: types.Type{Kind: types.Int64}}, {Name: "f", Type: types.Type{Kind: types.Float64}},
	}
	e := &Env{}
	e.srcTypes(cols, indexCols(cols))
	return e
}

// A tinyint and a smallint operate in their own range, and in the wider of the two; the engine reads a backend's own tinyint and smallint columns.
func TestWholeArithmeticOfATinyintAndASmallintColumnStopsAtItsRange(t *testing.T) {
	env := wholeEnv()
	cases := []struct {
		name    string
		l, r    *tds.ValueExpr
		op      string
		a, b    int64
		wantErr string
	}{
		{"tinyint plus tinyint past 255", colOf("t"), colOf("t"), "+", 255, 1, "tinyint"},
		{"tinyint minus tinyint below 0", colOf("t"), colOf("t"), "-", 0, 1, "tinyint"},
		{"tinyint times tinyint", colOf("t"), colOf("t"), "*", 200, 2, "tinyint"},
		{"tinyint plus an int is an int", colOf("t"), lit(1), "+", 255, 1, ""},
		{"smallint plus smallint past 32767", colOf("s"), colOf("s"), "+", 32767, 1, "smallint"},
		{"smallint minus smallint below -32768", colOf("s"), colOf("s"), "-", -32768, 1, "smallint"},
		{"smallint plus tinyint is a smallint", colOf("s"), colOf("t"), "+", 32767, 1, "smallint"},
		{"tinyint plus smallint is a smallint", colOf("t"), colOf("s"), "+", 255, 32767, "smallint"},
		{"smallint plus an int is an int", colOf("s"), colOf("i"), "+", 32767, 1, ""},
		{"int plus int past 2147483647", colOf("i"), colOf("i"), "+", math.MaxInt32, 1, "int"},
		{"int plus bigint is a bigint", colOf("i"), colOf("b"), "+", math.MaxInt32, 1, ""},
		{"bigint plus bigint past int64", colOf("b"), colOf("b"), "+", math.MaxInt64, 1, "bigint"},
		{"minimum smallint modulo a smallint minus one", colOf("s"), colOf("s"), "%", -32768, -1, "smallint"},
		{"minimum smallint modulo an int minus one is an int and fits", colOf("s"), lit(-1), "%", -32768, -1, ""},
		{"minimum int modulo minus one", colOf("i"), lit(-1), "%", math.MinInt32, -1, "int"},
		{"minimum bigint modulo minus one", colOf("b"), lit(-1), "%", math.MinInt64, -1, "bigint"},
		{"minimum int divided by minus one", colOf("i"), lit(-1), "/", math.MinInt32, -1, "int"},
		{"an unknown column is read as a bigint", colOf("nowhere"), lit(1), "+", math.MaxInt32, 1, ""},
	}
	for _, c := range cases {
		ve := &tds.ValueExpr{Kind: tds.ValBinary, Op: c.op, Left: c.l, Right: c.r}
		out, ok, err := wholeArithmetic(ve, c.a, c.b, env)
		if !ok {
			t.Errorf("%s: not taken", c.name)
			continue
		}
		want := "Arithmetic overflow error converting expression to data type " + c.wantErr + "."
		switch {
		case c.wantErr == "" && err != nil:
			t.Errorf("%s: error %v, want %v", c.name, err, out)
		case c.wantErr != "" && (err == nil || err.Error() != want || numberOfErr(t, err) != 8115):
			t.Errorf("%s: error %v, want %s", c.name, err, want)
		}
	}
}

func TestWholeArithmeticLeavesOtherOperandsAndOperatorsAlone(t *testing.T) {
	env := wholeEnv()
	add := &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: lit(1), Right: lit(2)}
	for name, c := range map[string]struct {
		op   string
		l, r any
	}{
		"a float":       {"+", 1.5, int64(2)},
		"a NULL":        {"+", nil, int64(2)},
		"a text":        {"+", "a", int64(2)},
		"a bitwise and": {"&", int64(6), int64(3)},
		"a bitwise or":  {"|", int64(6), int64(3)},
		"a decimal":     {"+", sqlvalue.WholeDecimal(1, 1), int64(2)},
	} {
		ve := *add
		ve.Op = c.op
		if _, ok, err := wholeArithmetic(&ve, c.l, c.r, env); ok || err != nil {
			t.Errorf("%s: taken (%v, %v), want it left to the other paths", name, ok, err)
		}
	}
}

func TestTheClassOfAnOperandIsItsLiteralValueOrItsStaticType(t *testing.T) {
	env := wholeEnv()
	for name, c := range map[string]struct {
		ve   *tds.ValueExpr
		want wholeClass
	}{
		"a literal in an int":        {lit(2147483647), wcInt},
		"a literal below an int":     {lit(-2147483648), wcInt},
		"a literal past an int":      {lit(2147483648), wcBig},
		"a literal minus a literal":  {&tds.ValueExpr{Kind: tds.ValBinary, Op: "-", Left: lit(0), Right: lit(5)}, wcInt},
		"a big literal below an int": {lit(-2147483649), wcBig},
		"a tinyint column":           {colOf("t"), wcTiny},
		"a smallint column":          {colOf("s"), wcSmall},
		"an int column":              {colOf("i"), wcInt},
		"a bigint column":            {colOf("b"), wcBig},
		"a float column":             {colOf("f"), wcBig},
	} {
		if got := env.classOf(c.ve); got != c.want {
			t.Errorf("%s: class %d, want %d", name, got, c.want)
		}
	}
	if got := (*Env)(nil).classOf(colOf("i")); got != wcBig {
		t.Errorf("a nil env: class %d, want a bigint", got)
	}
}

func TestTheAbsOfAMinimumOverflowsOnlyForAnIntAndABigint(t *testing.T) {
	env := wholeEnv()
	abs := func(col string) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValFunc, Func: "ABS", Args: []*tds.ValueExpr{colOf(col)}}
	}
	for name, c := range map[string]struct {
		col  string
		n    int64
		want string
	}{
		"an int minimum":        {"i", math.MinInt32, "int"},
		"a bigint minimum":      {"b", math.MinInt64, "bigint"},
		"a smallint minimum":    {"s", math.MinInt16, ""},
		"a tinyint minimum":     {"t", 0, ""},
		"an int below minimum":  {"i", math.MinInt32 + 1, ""},
		"a bigint below it":     {"b", math.MinInt64 + 1, ""},
		"an int minimum in big": {"b", math.MinInt32, ""},
	} {
		err := absOverflow(abs(c.col), []any{c.n}, env)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: error %v, want none", name, err)
		case c.want != "" && (err == nil || err.Error() != "Arithmetic overflow error converting expression to data type "+c.want+"." || numberOfErr(t, err) != 8115):
			t.Errorf("%s: error %v, want 8115 for %s", name, err, c.want)
		}
	}
	if err := absOverflow(abs("i"), []any{nil}, env); err != nil {
		t.Errorf("a NULL: error %v, want none", err)
	}
	if err := absOverflow(abs("i"), []any{"x"}, env); err != nil {
		t.Errorf("a text: error %v, want none", err)
	}
	if err := absOverflow(&tds.ValueExpr{Kind: tds.ValFunc, Func: "ABS"}, nil, env); err != nil {
		t.Errorf("no argument: error %v, want none", err)
	}
}

func TestAWholeNumberExpressionIsReadBesideADecimalWithTheWidthOfItsType(t *testing.T) {
	env := wholeEnv()
	plus := func(col string) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: colOf(col), Right: colOf(col)}
	}
	for name, c := range map[string]struct {
		ve   *tds.ValueExpr
		n    int64
		want int
	}{
		"a tinyint expression":  {plus("t"), 5, 3},
		"a smallint expression": {plus("s"), 5, 5},
		"an int expression":     {plus("i"), 5, 10},
		"a bigint expression":   {plus("b"), 5, 19},
		"a literal":             {lit(123), 123, 3},
		"a zero":                {lit(0), 0, 1},
		"an int column":         {colOf("i"), 5, 10},
	} {
		if got := wholePrecision(c.ve, c.n, env); got != c.want {
			t.Errorf("%s: precision %d, want %d", name, got, c.want)
		}
	}
	if got := wholePrecision(plus("b"), 5, nil); got != 10 {
		t.Errorf("with no env a small value is read as an int: %d", got)
	}
	if got := wholePrecision(plus("b"), 5000000000, nil); got != 19 {
		t.Errorf("with no env a big value is read as a bigint: %d", got)
	}
}

func TestWholeOfADecimalIsExactPastFiftyThreeBits(t *testing.T) {
	d := sqlvalue.WholeDecimal(9223372036854775807, 19)
	if n, ok := wholeOfDecimal(d); !ok || n != 9223372036854775807 {
		t.Errorf("max int64 as a decimal: %d %v", n, ok)
	}
	if n, ok := toInt(d); !ok || n != 9223372036854775807 {
		t.Errorf("toInt of it: %d %v", n, ok)
	}
	if n, _ := toInt(sqlvalue.WholeDecimal(9007199254740993, 16)); n != 9007199254740993 {
		t.Errorf("toInt of 2^53 + 1 is %d: it went through a float", n)
	}
	two, _ := sqlvalue.DecimalOf("-2.9", 5, 1)
	if n, _ := toInt(two); n != -2 {
		t.Errorf("toInt of -2.9 is %d, want -2", n)
	}
	if _, ok := wholeOfDecimal(sqlvalue.WholeDecimal(1, 20).Neg()); !ok {
		t.Error("-1 does not fit?")
	}
	huge, _ := sqlvalue.DecimalOf("99999999999999999999", 20, 0)
	if _, ok := wholeOfDecimal(huge); ok {
		t.Error("20 digits fit an int64?")
	}
}

func TestTheSourceOfADecimalCastIsNamedForItsType(t *testing.T) {
	env := wholeEnv()
	for name, want := range map[string]string{"t": "tinyint", "s": "smallint", "i": "int", "b": "bigint", "f": "int", "nowhere": "int"} {
		if got := sourceTypeName(colOf(name), env, "int"); got != want {
			t.Errorf("column %s is named %s, want %s", name, got, want)
		}
	}
	if got := sourceTypeName(colOf("b"), nil, "int"); got != "int" {
		t.Errorf("with no env a bigint column is named %s, want the fallback", got)
	}
}

func TestATimeTheSourceGaveAScaleOfZeroIsADatetime2OfZeroDigits(t *testing.T) {
	cols := []catalog.Column{
		{Name: "declared", Type: types.Type{Kind: types.Time, ScaleDeclared: true}},
		{Name: "undeclared", Type: types.Type{Kind: types.Time}},
		{Name: "three", Type: types.Type{Kind: types.Time, Scale: 3, ScaleDeclared: true}},
		{Name: "named", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 0}},
		{Name: "date", Type: types.Type{Kind: types.Time, Name: "date", ScaleDeclared: true}},
	}
	env := &Env{}
	env.srcTypes(cols, indexCols(cols))
	env.colType = func(name string) (types.Type, bool) {
		for _, c := range cols {
			if c.Name == name {
				return c.Type, true
			}
		}
		return types.Type{}, false
	}
	for name, want := range map[string]struct {
		scale int
		kind  string
	}{
		"declared":   {0, "datetime2"},
		"undeclared": {7, "datetime"},
		"three":      {3, "datetime2"},
		"named":      {0, "datetime2"},
		"date":       {0, "date"},
	} {
		var c catalog.Column
		for _, x := range cols {
			if x.Name == name {
				c = x
			}
		}
		if got := timeScale(c.Type); got != want.scale {
			t.Errorf("%s: timeScale is %d, want %d", name, got, want.scale)
		}
		kind, scale := temporalType(colOf(name), env)
		if want.kind == "datetime" {
			if kind != "datetime" || scale != 3 {
				t.Errorf("%s: temporalType is %s(%d), want the datetime default", name, kind, scale)
			}
			continue
		}
		if kind != want.kind || scale != want.scale {
			t.Errorf("%s: temporalType is %s(%d), want %s(%d)", name, kind, scale, want.kind, want.scale)
		}
	}
}

func TestASumClassIsTheTypeSQLServerSumsAWholeNumberIn(t *testing.T) {
	for kind, want := range map[types.Kind]wholeClass{types.Int8: wcInt, types.Int16: wcInt, types.Int32: wcInt, types.Int64: wcBig, types.Float64: 0, types.Decimal: 0, types.String: 0} {
		if got := sumClass(types.Type{Kind: kind}); got != want {
			t.Errorf("sumClass(%v) = %d, want %d", kind, got, want)
		}
	}
}

func TestAWholeSumStopsAtTheRangeOfItsClassFromEitherSide(t *testing.T) {
	cases := []struct {
		class wholeClass
		cells []any
		sum   int64
		fails bool
	}{
		{wcInt, []any{int64(math.MaxInt32), int64(0)}, math.MaxInt32, false},
		{wcInt, []any{int64(math.MaxInt32), int64(1)}, 0, true},
		{wcInt, []any{int64(math.MinInt32), int64(0)}, math.MinInt32, false},
		{wcInt, []any{int64(math.MinInt32), int64(-1)}, 0, true},
		{wcInt, []any{int64(math.MaxInt32), nil, int64(-5), int64(1)}, math.MaxInt32 - 4, false},
		{wcBig, []any{int64(math.MaxInt64), int64(0)}, math.MaxInt64, false},
		{wcBig, []any{int64(math.MaxInt64), int64(1)}, 0, true},
		{wcBig, []any{int64(math.MinInt64), int64(0)}, math.MinInt64, false},
		{wcBig, []any{int64(math.MinInt64), int64(-1)}, 0, true},
		{wcBig, []any{int64(math.MaxInt64), int64(math.MaxInt64)}, 0, true},
		{wcBig, []any{int64(math.MinInt64), int64(math.MinInt64)}, 0, true},
	}
	for _, c := range cases {
		acc := wholeAcc{class: c.class}
		var err error
		for _, v := range c.cells {
			if _, err = acc.add(v); err != nil {
				break
			}
		}
		if c.fails != (err != nil) || (err != nil && numberOfErr(t, err) != 8115) || (!c.fails && acc.sum != c.sum) {
			t.Errorf("class %d over %v: sum %d, error %v, want sum %d, fails %v", c.class, c.cells, acc.sum, err, c.sum, c.fails)
		}
	}
}

func TestAWholeSumCountsNoNullAndLeavesACellThatIsNoWholeNumber(t *testing.T) {
	acc := wholeAcc{class: wcInt}
	for _, v := range []any{int64(4), nil, int64(-9)} {
		if handled, err := acc.add(v); !handled || err != nil {
			t.Fatalf("add(%v) = %v, %v", v, handled, err)
		}
	}
	if acc.n != 2 || acc.sum != -5 {
		t.Errorf("n %d sum %d, want 2 and -5", acc.n, acc.sum)
	}
	if got := acc.result(tds.AggSum); got != int64(-5) {
		t.Errorf("sum = %v, want -5", got)
	}
	if got := acc.result(tds.AggAvg); got != int64(-2) {
		t.Errorf("avg = %v, want -2 (cut toward zero)", got)
	}
	for _, v := range []any{2.5, "x", true} {
		if handled, _ := acc.add(v); handled {
			t.Errorf("add(%v) was handled", v)
		}
	}
	if acc.n != 2 || acc.sum != -5 {
		t.Errorf("a cell that is no whole number changed the sum: n %d sum %d", acc.n, acc.sum)
	}
}

func TestACountStopsPastAnIntAndACountBigDoesNot(t *testing.T) {
	for _, n := range []int64{0, 5, math.MaxInt32} {
		if got, err := countResult(tds.AggCount, n); err != nil || got != n {
			t.Errorf("COUNT of %d = %v, %v", n, got, err)
		}
	}
	if _, err := countResult(tds.AggCount, math.MaxInt32+1); err == nil || numberOfErr(t, err) != 8115 || err.Error() != overflowOf(wcInt).Error() {
		t.Errorf("COUNT of one past an int = %v, want Msg 8115 int", err)
	}
	if got, err := countResult(tds.AggCountBig, math.MaxInt32+1); err != nil || got != int64(math.MaxInt32+1) {
		t.Errorf("COUNT_BIG of one past an int = %v, %v", got, err)
	}
}

func TestASumClassOfACallIsReadOnlyWhereTheEngineHasTypes(t *testing.T) {
	env := wholeEnv()
	call := func(args ...*tds.ValueExpr) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValFunc, Func: "SUM", Args: args}
	}
	if got := env.aggClass(call(colOf("i"))); got != wcInt {
		t.Errorf("SUM of an int column: class %d, want %d", got, wcInt)
	}
	if got := env.aggClass(call(colOf("b"))); got != wcBig {
		t.Errorf("SUM of a bigint column: class %d, want %d", got, wcBig)
	}
	if got := env.aggClass(call(colOf("f"))); got != 0 {
		t.Errorf("SUM of a float column: class %d, want 0", got)
	}
	if got := env.aggClass(call(colOf("i"), colOf("b"))); got != 0 {
		t.Errorf("a call of two arguments: class %d, want 0", got)
	}
	if got := env.aggClass(call()); got != 0 {
		t.Errorf("a call of no argument: class %d, want 0", got)
	}
	if got := (&Env{}).aggClass(call(colOf("i"))); got != 0 {
		t.Errorf("an environment with no types: class %d, want 0", got)
	}
	if got := (&Env{}).aggClass(call(wholeLit(1))); got != 0 {
		t.Errorf("an environment with no types, a literal argument: class %d, want 0", got)
	}
	var none *Env
	if got := none.aggClass(call(colOf("i"))); got != 0 {
		t.Errorf("no environment: class %d, want 0", got)
	}
}

func TestAWindowSumIsSummedInTheClassOfItsArgumentOnlyOverWholeNumbers(t *testing.T) {
	env := wholeEnv()
	w := func(fn string, args ...*tds.ValueExpr) *tds.WindowSpec { return &tds.WindowSpec{Func: fn, Args: args} }
	ints := []any{int64(1), nil, int64(3)}
	cases := []struct {
		name string
		w    *tds.WindowSpec
		vals []any
		env  *Env
		want wholeClass
	}{
		{"sum of an int", w("SUM", colOf("i")), ints, env, wcInt},
		{"avg of a bigint", w("AVG", colOf("b")), ints, env, wcBig},
		{"sum of a smallint", w("SUM", colOf("s")), ints, env, wcInt},
		{"count", w("COUNT", colOf("i")), ints, env, 0},
		{"sum of a float", w("SUM", colOf("f")), ints, env, 0},
		{"a float cell", w("SUM", colOf("i")), []any{int64(1), 2.5}, env, 0},
		{"two arguments", w("SUM", colOf("i"), colOf("b")), ints, env, 0},
		{"no argument", w("SUM"), ints, env, 0},
		{"no types", w("SUM", colOf("i")), ints, &Env{}, 0},
		{"no types, a literal", w("SUM", wholeLit(1)), ints, &Env{}, 0},
		{"no environment", w("SUM", colOf("i")), ints, nil, 0},
	}
	for _, c := range cases {
		if got := windowSumClass(c.w, c.vals, c.env); got != c.want {
			t.Errorf("%s: class %d, want %d", c.name, got, c.want)
		}
	}
}

func TestACountBoundIntoAnExpressionKeepsItsTypeOnlyWhereTheEngineHasTypes(t *testing.T) {
	count := &tds.ValueExpr{Kind: tds.ValFunc, Func: "COUNT", Args: []*tds.ValueExpr{{Kind: tds.ValCol, Col: "*"}}}
	big := &tds.ValueExpr{Kind: tds.ValFunc, Func: "COUNT_BIG", Args: []*tds.ValueExpr{{Kind: tds.ValCol, Col: "*"}}}
	group := [][]any{{int64(1)}, {int64(2)}}
	idx := map[string]int{"i": 0}
	cases := []struct {
		name string
		call *tds.ValueExpr
		env  *Env
		cast string
	}{
		{"count with types", count, wholeEnv(), "INT"},
		{"count_big with types", big, wholeEnv(), "BIGINT"},
		{"count with no types", count, &Env{}, ""},
		{"count with no environment", count, nil, ""},
	}
	for _, c := range cases {
		got, err := bindAggregates(c.call, idx, group, c.env)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if c.cast == "" {
			if got.Kind != tds.ValLit || got.Lit != int64(2) {
				t.Errorf("%s: bound to %+v, want the literal 2", c.name, got)
			}
			continue
		}
		if got.Kind != tds.ValCast || got.Cast != c.cast || got.Left == nil || got.Left.Lit != int64(2) {
			t.Errorf("%s: bound to %+v, want a CAST AS %s of 2", c.name, got, c.cast)
		}
	}
}

func TestAnIntegerColumnIsSummedWhicheverIntegerTypeABackendWritesItIn(t *testing.T) {
	cells := []any{int64(5), int(5), int32(5), int16(5), int8(5), uint32(5), uint16(5), uint8(5)}
	acc := wholeAcc{class: wcBig}
	for _, v := range cells {
		if handled, err := acc.add(v); !handled || err != nil {
			t.Fatalf("add(%T) = %v, %v", v, handled, err)
		}
	}
	if acc.sum != 40 || acc.n != 8 {
		t.Errorf("sum %d over %d cells, want 40 over 8", acc.sum, acc.n)
	}
	for _, v := range []any{uint64(5), float32(5), "5", sqlvalue.NewDecimal(big.NewInt(5), 3, 0)} {
		if handled, _ := acc.add(v); handled {
			t.Errorf("add(%T) was handled", v)
		}
	}
	w := &tds.WindowSpec{Func: "SUM", Args: []*tds.ValueExpr{colOf("i")}}
	if got := windowSumClass(w, []any{int32(1), uint8(2), nil, int(3)}, wholeEnv()); got != wcInt {
		t.Errorf("a window over integer cells of three Go types: class %d, want %d", got, wcInt)
	}
}
