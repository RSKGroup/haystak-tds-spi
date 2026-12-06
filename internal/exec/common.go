// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"cmp"
	"math"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/textnum"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A CASE, an IIF and a COALESCE answer one type, the highest of their branches by data type precedence (float, then decimal, then the whole numbers, then bit), and an ISNULL the type of its first argument; the branch that is chosen is converted to it, so a decimal(10,2) beside a 0 answers 0.00.

// typePlans remembers the type a CASE, COALESCE or ISNULL answers, so a row does not work it out again.
type typePlans struct {
	m     sync.Map // a CASE, COALESCE or ISNULL by expression: its type
	ops   sync.Map // an operand of whole-number arithmetic by expression: its class
	money sync.Map // an operation with a money side by expression: the money it answers
	math  sync.Map // a math function by expression: the type of its first argument and the type it answers
	arith sync.Map // a + - * / by expression: itself, or the same with its bit or text side cast to the number beside it
	subs  sync.Map // a correlated IN, ANY or ALL by predicate: the type of the column its sub-select answers
}

type plannedType struct {
	typ      types.Type
	national bool
	ok       bool
}

// srcTypes tells the evaluator the columns an expression reads, which it needs to type the branches that are not chosen.
func (e *Env) srcTypes(cols []catalog.Column, idx map[string]int) {
	e.srcCols, e.srcIdx, e.plans = cols, idx, &typePlans{}
}

// typeSubSelects gives each correlated scalar sub-select of the select list the type of its column, which SQL Server reads before any row.
func typeSubSelects(cols []catalog.Column, idx map[string]int, q *tds.Query, env *Env) {
	if env.SubType == nil {
		return
	}
	typed := func(n *tds.ValueExpr) bool {
		if n.Kind == tds.ValSubquery && n.Sub != nil && n.SubType == nil {
			if t, ok := env.SubType(cols, idx, n.Sub); ok {
				t.Nullable = true
				n.SubType = &t
			}
		}
		return false
	}
	for _, it := range q.Select {
		anyValue(it.Expr, typed)
	}
	for _, ve := range q.Collated {
		anyValue(ve, typed)
	}
}

// resultType is the type a CASE, a COALESCE, an ISNULL or a CHOOSE answers, and whether the text beside its numbers is an nvarchar; false where a branch is not a number or a text, which keeps the answer as it was.
func (e *Env) resultType(ve *tds.ValueExpr) (types.Type, bool, bool) {
	if e == nil || e.plans == nil {
		return types.Type{}, false, false
	}
	if p, ok := e.plans.m.Load(ve); ok {
		return p.(plannedType).typ, p.(plannedType).national, p.(plannedType).ok
	}
	typ, national, ok := numericPlan(ve, func(x *tds.ValueExpr) types.Type { return exprType(x, e.srcCols, e.srcIdx) })
	e.plans.m.Store(ve, plannedType{typ, national, ok})
	return typ, national, ok
}

// chosen converts the value a CASE, COALESCE or ISNULL answers to its type.
func (e *Env) chosen(idx map[string]int, row []any, ve *tds.ValueExpr, v any, branch *tds.ValueExpr) (any, error) {
	if v == nil {
		return nil, nil
	}
	if branch != nil && e.plans != nil && e.typeOf(ve).Kind == types.UUID && e.typeOf(branch).Kind != types.UUID {
		return guidChoice(v)
	}
	if bs, isBin := v.([]byte); isBin && e.plans != nil {
		if typ := e.typeOf(ve); typ.Kind == types.String {
			return binaryText(bs, isNationalType(typ)), nil
		}
	}
	if out, handled, err := e.chosenTime(ve, v, branch); handled {
		return out, err
	}
	if cast := e.isnullText(ve); cast != nil {
		if s, isText := v.(string); isText {
			return cutText(s, e.isnullCut(ve, branch)), nil
		}
		return convertCall(idx, row, cast, e)
	}
	typ, national, ok := e.resultType(ve)
	if !ok {
		return v, nil
	}
	if isBytes(typ) {
		return binaryChosen(v, typ, branch, e), nil
	}
	if name := moneyName(typ); name != "" {
		return convertMoney(v, name, e.chosenIntTyped(idx, row, ve, branch))
	}
	if ve.Kind == tds.ValFunc && ve.Func == "ISNULL" {
		return convertNumber(v, typ, true, e.replacementName(ve), national)
	}
	return convertNumber(v, typ, false, "", national)
}

// replacementName is the name SQL Server gives the type of an ISNULL's replacement in a conversion error: a literal past the range of an int is a numeric.
func (e *Env) replacementName(ve *tds.ValueExpr) string {
	if len(ve.Args) != 2 || e.plans == nil {
		return ""
	}
	r := ve.Args[1]
	t := exprType(r, e.srcCols, e.srcIdx)
	switch {
	case t.Kind == types.Int64 && r.Kind == tds.ValLit && r.LitType == nil:
		if n, ok := r.Lit.(int64); ok && (n > math.MaxInt32 || n < math.MinInt32) {
			return "numeric"
		}
		return "bigint"
	case t.Kind == types.Int64:
		return "bigint"
	case t.Kind == types.Int8, t.Kind == types.Int16, t.Kind == types.Int32:
		return "int"
	case t.Kind == types.Float64:
		return "float"
	case t.Kind == types.Decimal:
		return "numeric"
	}
	return ""
}

// branchesOf are the expressions a CASE, COALESCE, ISNULL or CHOOSE answers one of.
func branchesOf(ve *tds.ValueExpr) []*tds.ValueExpr {
	switch ve.Kind {
	case tds.ValCase:
		out := make([]*tds.ValueExpr, 0, len(ve.Whens)+1)
		for _, w := range ve.Whens {
			out = append(out, w.Result)
		}
		if ve.Else != nil {
			out = append(out, ve.Else)
		}
		return out
	case tds.ValFunc:
		if ve.Func == "CHOOSE" && len(ve.Args) > 0 {
			return ve.Args[1:]
		}
		return ve.Args
	}
	return nil
}

// chosenArg is the argument a COALESCE or an ISNULL answers (the first that is not NULL) or a CHOOSE picks; nil where there is none.
func chosenArg(ve *tds.ValueExpr, args []any) *tds.ValueExpr {
	if ve.Func == "CHOOSE" {
		if n, _ := args[0].(int64); n >= 1 && n < int64(len(ve.Args)) {
			return ve.Args[n]
		}
		return nil
	}
	for i, a := range args {
		if a != nil {
			return ve.Args[i]
		}
	}
	return nil
}

func isNullLit(ve *tds.ValueExpr) bool {
	return ve.Kind == tds.ValLit && ve.Lit == nil && ve.Dec == nil && ve.LitType == nil
}

// numericResult is the type of a CASE, a COALESCE or a CHOOSE (every branch) or an ISNULL (its first argument, or the replacement where the first is the NULL itself) when every branch is a number the engine can type, or a text, which a number outranks.
func numericResult(ve *tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (types.Type, bool) {
	typ, _, ok := numericPlan(ve, t)
	return typ, ok
}

// numericPlan is numericResult and whether the texts among the branches are nvarchar.
func numericPlan(ve *tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (types.Type, bool, bool) {
	branches := branchesOf(ve)
	national := nationalText(branches, t)
	if ve.Kind == tds.ValFunc && ve.Func == "ISNULL" {
		if len(branches) != 2 {
			return types.Type{}, false, false
		}
		switch {
		case !isNullLit(branches[0]):
			branches = branches[:1]
		default:
			branches = branches[1:]
		}
	}
	var (
		float, decimal, bit bool
		realOnly            = true
		whole               types.Kind
		maxScale            int
		maxWhole            int
		counted             int
		money               string
		bin                 *types.Type
		texts               bool
	)
	for _, b := range branches {
		if isNullLit(b) {
			continue
		}
		if bt := t(b); isBytes(bt) {
			switch {
			case bin == nil:
				bin = &bt
			case ve.Kind == tds.ValFunc && ve.Func == "ISNULL":
			default:
				u := binaryUnionType(*bin, bt)
				bin = &u
			}
			continue
		}
		kind, prec, scale, ok := numberOf(b, t)
		if !ok {
			if isText(b, t) {
				texts = true
				continue
			}
			return types.Type{}, false, false
		}
		counted++
		if name := moneyName(t(b)); name != "" {
			if money != "money" {
				money = name
			}
			continue
		}
		switch kind {
		case types.Float64:
			float = true
			realOnly = realOnly && strings.EqualFold(t(b).Name, "real")
		case types.Decimal:
			decimal = true
			maxScale = max(maxScale, scale)
			maxWhole = max(maxWhole, prec-scale)
		default:
			maxWhole = max(maxWhole, prec)
			bit = bit || kind == types.Bool
			if wholeRank(kind) > wholeRank(whole) {
				whole = kind
			}
		}
	}
	switch {
	case bin != nil && counted == 0 && !texts:
		return *bin, national, true
	case bin != nil && (texts || float || decimal || bit):
		return types.Type{}, false, false // a binary beside these has errors and a text of its own, which this does not model
	case counted == 0, bit && (decimal || float): // SQL Server counts a bit beside a decimal by rules of its own, which this does not model
		return types.Type{}, false, false
	case float && realOnly:
		return types.Type{Kind: types.Float64, Name: "real"}, national, true
	case float:
		return types.Type{Kind: types.Float64}, national, true
	case decimal:
		if money != "" {
			maxScale = max(maxScale, moneyScale)
			maxWhole = max(maxWhole, moneyType(money).Precision-moneyScale)
		}
		prec := min(maxWhole+maxScale, sqlvalue.MaxPrecision)
		return decimalType(prec, min(maxScale, sqlvalue.MaxPrecision-maxWhole)), national, true
	case money != "":
		return moneyType(money), national, true
	}
	return types.Type{Kind: whole}, national, true
}

var textFuncs = map[string]bool{
	"UPPER": true, "LOWER": true, "LTRIM": true, "RTRIM": true, "TRIM": true, "SUBSTRING": true, "LEFT": true, "RIGHT": true, "REPLACE": true,
	"REVERSE": true, "STUFF": true, "REPLICATE": true, "CONCAT": true, "CONCAT_WS": true, "NCHAR": true, "CHAR": true, "FORMAT": true,
	"STR": true, "SPACE": true, "TRANSLATE": true, "SOUNDEX": true, "QUOTENAME": true,
}

// isText says a branch is a text the engine is sure of: a literal, a column, a CAST of a character type, a string function or a + of two such texts, not a function whose type it only guesses.
func isText(ve *tds.ValueExpr, t func(*tds.ValueExpr) types.Type) bool {
	if t(ve).Kind != types.String {
		return false
	}
	switch ve.Kind {
	case tds.ValLit, tds.ValCol, tds.ValCast:
		return true
	case tds.ValFunc:
		return textFuncs[ve.Func]
	case tds.ValBinary:
		return ve.Op == "+" && isText(ve.Left, t) && isText(ve.Right, t)
	}
	return false
}

// nationalText says every text among the branches is an nvarchar, nchar or ntext, and that there is one.
func nationalText(branches []*tds.ValueExpr, t func(*tds.ValueExpr) types.Type) bool {
	texts := 0
	for _, b := range branches {
		ty := t(b)
		if !isText(b, t) {
			continue
		}
		switch strings.ToLower(ty.Name) {
		case "nvarchar", "nchar", "ntext":
			texts++
		default:
			return false
		}
	}
	return texts > 0
}

var nationalText255 = types.Type{Kind: types.String, MaxLen: 255, Name: "nvarchar"}

// isNationalType says a text type is an nvarchar, an nchar or an ntext.
func isNationalType(t types.Type) bool {
	switch strings.ToLower(t.Name) {
	case "nvarchar", "nchar", "ntext":
		return t.Kind == types.String
	}
	return false
}

func wholeRank(k types.Kind) int {
	switch k {
	case types.Bool:
		return 1
	case types.Int8:
		return 2
	case types.Int16:
		return 3
	case types.Int32:
		return 4
	case types.Int64:
		return 5
	}
	return 0
}

// numberOf is the kind, precision and scale of a branch that is a number; a whole number counts with the digits of its literal or the width of its type.
func numberOf(ve *tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (kind types.Kind, prec, scale int, ok bool) {
	ty := t(ve)
	switch ty.Kind {
	case types.Float64:
		return types.Float64, 0, 0, true
	case types.Decimal:
		if ty.Precision <= 0 {
			return 0, 0, 0, false
		}
		return types.Decimal, ty.Precision, ty.Scale, true
	case types.Bool, types.Int8, types.Int16, types.Int32, types.Int64:
		if ve.Kind == tds.ValLit {
			if p, _, _, isLit := decimalDigits(ve, t); isLit {
				return ty.Kind, p, 0, true
			}
		}
		p, _, _, _ := typeDigits(ty)
		return ty.Kind, p, 0, true
	}
	return 0, 0, 0, false
}

// convertNumber is v converted to the number type typ the way SQL Server converts it, a decimal rounded half away from zero and a whole number cut toward zero; a value that does not fit is error 8115. ISNULL is the one place a wider value is cut to a narrower type, so it alone raises for a whole number.
func convertNumber(v any, typ types.Type, narrowing bool, src string, national bool) (any, error) {
	if name := moneyName(typ); name != "" {
		return convertMoney(v, name, false)
	}
	switch typ.Kind {
	case types.Decimal:
		return toDecimalType(v, typ, src, national)
	case types.Float64:
		switch x := v.(type) {
		case sqlvalue.Decimal:
			return roundTo(typ, x.Float64()), nil
		case int64:
			return roundTo(typ, float64(x)), nil
		case bool:
			return float64(boolToInt(x)), nil
		case string:
			return textnum.Float(x, floatName(typ), national)
		}
	case types.Int8, types.Int16, types.Int32, types.Int64:
		return toWholeType(v, typ, narrowing, src, national)
	case types.Bool:
		switch x := v.(type) {
		case int64:
			return x != 0, nil
		case sqlvalue.Decimal:
			return x.Sign() != 0, nil
		case float64:
			return x != 0, nil
		case string:
			n, err := textnum.Whole(x, "bit", national)
			return n != 0, err
		}
	}
	return v, nil
}

func overflow(from string) error {
	return &sqlError{8115, "Arithmetic overflow error converting " + from + " to data type numeric."}
}

// numericOverflow is error 8115 for a decimal that does not fit a scale; SQL Server sends state 6 where the value read at the new scale passes 38 digits.
func numericOverflow(d sqlvalue.Decimal, scale int) error {
	err := overflow("numeric")
	if len(new(big.Int).Abs(d.Unscaled()).String())-d.Scale()+scale > 38 {
		return withState(err, 6)
	}
	return err
}

func toDecimalType(v any, typ types.Type, src string, national bool) (any, error) {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		if x.Precision() == typ.Precision && x.Scale() == typ.Scale {
			return x, nil
		}
		d, err := x.Cast(typ.Precision, typ.Scale)
		if err != nil {
			return nil, numericOverflow(x, typ.Scale)
		}
		return d, nil
	case int64:
		d, err := sqlvalue.WholeDecimal(x, sqlvalue.MaxPrecision).Cast(typ.Precision, typ.Scale)
		if err != nil {
			return nil, overflow(cmp.Or(src, wholeName(x)))
		}
		return d, nil
	case bool:
		d, err := sqlvalue.WholeDecimal(boolToInt(x), 1).Cast(typ.Precision, typ.Scale)
		if err != nil {
			return nil, overflow("bit")
		}
		return d, nil
	case float64:
		d, ok := convertDecimal(x, typ.Precision, typ.Scale).(sqlvalue.Decimal)
		if !ok {
			return nil, overflow("float")
		}
		return d, nil
	case string:
		return textDecimal(x, sqlvalue.NewDecimal(new(big.Int), typ.Precision, typ.Scale), national)
	}
	return v, nil
}

// wholeName is the name SQL Server gives the type of a whole number in a conversion error: an int where it fits one.
func wholeName(n int64) string {
	if n >= math.MinInt32 && n <= math.MaxInt32 {
		return "int"
	}
	return "bigint"
}

func toWholeType(v any, typ types.Type, narrowing bool, src string, national bool) (any, error) {
	name := map[types.Kind]string{types.Int8: "tinyint", types.Int16: "smallint", types.Int32: "int", types.Int64: "bigint"}[typ.Kind]
	var n int64
	switch x := v.(type) {
	case bool:
		return boolToInt(x), nil
	case []byte:
		c, _ := classOfKind(typ.Kind)
		return binaryWhole(x, c), nil
	case string:
		return textnum.Whole(x, name, national)
	case int64:
		n = x
	case sqlvalue.Decimal:
		r := new(big.Rat).SetFrac(x.Unscaled(), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(x.Scale())), nil))
		q := sqlvalue.ScaleRat(r, 0, true)
		if !q.IsInt64() {
			return nil, &sqlError{8115, "Arithmetic overflow error converting expression to data type " + name + "."}
		}
		n = q.Int64()
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || x >= 1<<63 || x < -(1<<63) {
			if typ.Kind == types.Int64 {
				return nil, overflowExpression(name)
			}
			return nil, &sqlError{232, "Arithmetic overflow error for type " + name + ", value = " + floatText(x) + "."}
		}
		n = int64(x)
		if b := castBounds[name]; typ.Kind != types.Int64 && (n < b[0] || n > b[1]) {
			return nil, &sqlError{232, "Arithmetic overflow error for type " + name + ", value = " + floatText(x) + "."}
		}
	default:
		return v, nil
	}
	if b := castBounds[name]; narrowing && typ.Kind != types.Int64 && (n < b[0] || n > b[1]) {
		if src == "int" {
			return nil, &sqlError{220, "Arithmetic overflow error for data type " + name + ", value = " + strconv.FormatInt(n, 10) + "."}
		}
		return nil, overflowExpression(name)
	}
	return n, nil
}

// chooseIndex is the index of a CHOOSE read as an int, the way SQL Server converts it: a text is read as a number, a decimal or float is cut toward zero, a whole number or decimal past an int is error 8115, a float past one 232, and a date, time or datetime2 is the type clash of error 206 and a datetime error 257.
func chooseIndex(ve *tds.ValueExpr, v any, env *Env) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case time.Time:
		name, _ := temporalType(ve, env)
		if name == "datetime" || name == "smalldatetime" {
			return nil, &sqlError{257, "Implicit conversion from data type " + name + " to int is not allowed. Use the CONVERT function to run this query."}
		}
		return nil, &sqlError{206, "Operand type clash: " + name + " is incompatible with int"}
	case []byte:
		return binaryWhole(x, wcInt), nil
	case string:
		national := env != nil && nationalText([]*tds.ValueExpr{ve}, func(b *tds.ValueExpr) types.Type { return exprType(b, env.srcCols, env.srcIdx) })
		return textnum.Whole(x, "int", national)
	}
	return toWholeType(v, types.Type{Kind: types.Int32}, true, "", false)
}

// isnullText is the cast to the type of its first argument that an ISNULL of a text applies to its replacement, as SQL Server converts it: ISNULL(textcol, 0) answers the text '0'; nil where the first argument is no text the engine is sure of.
func (e *Env) isnullText(ve *tds.ValueExpr) *tds.ValueExpr {
	if ve.Kind != tds.ValFunc || ve.Func != "ISNULL" || len(ve.Args) != 2 || e.plans == nil || isNullLit(ve.Args[0]) {
		return nil
	}
	ft := exprType(ve.Args[0], e.srcCols, e.srcIdx)
	if !isText(ve.Args[0], func(x *tds.ValueExpr) types.Type { return exprType(x, e.srcCols, e.srcIdx) }) {
		return nil
	}
	name, spelled := "VARCHAR", strings.ToLower(ft.Name)
	if ve.Args[0].Kind == tds.ValCast {
		spelled = strings.ToLower(ve.Args[0].Cast)
	}
	switch spelled {
	case "char", "nvarchar", "nchar":
		name = strings.ToUpper(spelled)
	}
	return &tds.ValueExpr{Kind: tds.ValCast, Left: ve.Args[1], Cast: name, CastLen: max(ft.MaxLen, 0)}
}
