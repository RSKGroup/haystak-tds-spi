// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A decimal literal, a CAST to decimal and the arithmetic over them are held as sqlvalue.Decimal, so a scale and a rounding SQL Server keeps are kept; a decimal beside a float, and every number a store hands over, stays a float64 as it was.

func litOf(ve *tds.ValueExpr) any {
	if ve.Dec != nil {
		return *ve.Dec
	}
	return ve.Lit
}

func isDecimal(v any) bool { _, ok := v.(sqlvalue.Decimal); return ok }

// wholePrecision is the precision SQL Server reads a whole number operand with beside a decimal: the digits of a literal, the width of the type of any other expression, an int where the engine cannot tell and the value fits one, else a bigint.
func wholePrecision(ve *tds.ValueExpr, n int64, env *Env) int {
	if ve != nil && ve.Kind == tds.ValLit && ve.LitType == nil {
		return max(len(strconv.FormatInt(absInt(n), 10)), 1)
	}
	if ve != nil && env != nil && env.typeOf(ve).Kind == types.Bool {
		return 10
	}
	if ve != nil && ve.Kind == tds.ValCol && env != nil && env.colType != nil {
		if t, ok := env.colType(ve.Col); ok {
			switch t.Kind {
			case types.Int8:
				return 3
			case types.Int16:
				return 5
			case types.Int32:
				return 10
			case types.Int64:
				return 19
			}
		}
	}
	if ve != nil && env != nil && env.plans != nil {
		switch env.classOf(ve) {
		case wcTiny:
			return 3
		case wcSmall:
			return 5
		case wcInt:
			return 10
		}
		return 19
	}
	if n >= math.MinInt32 && n <= math.MaxInt32 {
		return 10
	}
	return 19
}

func absInt(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// decimalOperand reads one side of an operator as a decimal: a decimal as it is, a whole number as the decimal SQL Server reads it as; false for any other value, which keeps the float arithmetic.
func decimalOperand(v any, ve *tds.ValueExpr, env *Env) (sqlvalue.Decimal, bool) {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return x, true
	case int64:
		return sqlvalue.WholeDecimal(x, wholePrecision(ve, x, env)), true
	}
	return sqlvalue.Decimal{}, false
}

// decimalBinary is a op b where one side is a decimal and the other a decimal or a whole number; ok is false for any other pair, and a result SQL Server stops with an error for is that error: 8115 where it does not fit its type, 8134 for a zero divisor.
func decimalBinary(op string, l, r any, left, right *tds.ValueExpr, env *Env) (any, bool, error) {
	if !isDecimal(l) && !isDecimal(r) {
		return nil, false, nil
	}
	a, aok := decimalOperand(l, left, env)
	b, bok := decimalOperand(r, right, env)
	if text, isText := l.(string); isText && bok {
		var err error
		if a, err = textDecimal(text, b, env.nationalOf(left)); err != nil {
			return nil, true, err
		}
		aok = true
	} else if text, isText := r.(string); isText && aok {
		var err error
		if b, err = textDecimal(text, a, env.nationalOf(right)); err != nil {
			return nil, true, err
		}
		bok = true
	}
	if !aok || !bok {
		return nil, false, nil
	}
	out, ok, err := sqlvalue.Arith(op, a, b)
	if !ok {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	return out, true, nil
}

// textDecimal reads a text beside a decimal as SQL Server does: as a number of the decimal's own type, rounded half away from zero to its scale, spaces around it ignored and no other white space; error 8114 for a text that is no number, 8115 for a sign alone or a number that does not fit.
func textDecimal(text string, like sqlvalue.Decimal, national bool) (sqlvalue.Decimal, error) {
	name := "varchar"
	if national {
		name = "nvarchar"
	}
	s := strings.Trim(text, " ")
	if s == "+" || s == "-" {
		return sqlvalue.Decimal{}, withState(&sqlError{8115, "Arithmetic overflow error converting " + name + " to data type numeric."}, 6)
	}
	unscaled, scale, ok := sqlvalue.ParseExact(s)
	if !ok {
		return sqlvalue.Decimal{}, &sqlError{8114, "Error converting data type " + name + " to numeric."}
	}
	r := new(big.Rat).SetFrac(unscaled, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil))
	d, err := sqlvalue.CastRat(r, like.Precision(), like.Scale())
	if err != nil {
		return sqlvalue.Decimal{}, &sqlError{8115, "Arithmetic overflow error converting " + name + " to data type numeric."}
	}
	return d, nil
}

// convertDecimal is CAST(v AS decimal(prec, scale)): the value rounded half away from zero to the scale; nil for a value that is no number and for one that does not fit.
func convertDecimal(v any, prec, scale int) any {
	var r *big.Rat
	switch x := v.(type) {
	case sqlvalue.Decimal:
		d, err := x.Cast(prec, scale)
		if err != nil {
			return nil
		}
		return d
	case int64:
		r = new(big.Rat).SetInt64(x)
	case int:
		r = new(big.Rat).SetInt64(int64(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		r = new(big.Rat).SetFloat64(x)
		if short, ok := new(big.Rat).SetString(strconv.FormatFloat(x, 'f', -1, 64)); ok {
			r = short
		}
	case string:
		var ok bool
		if r, ok = new(big.Rat).SetString(strings.TrimSpace(x)); !ok || strings.ContainsAny(x, "/") {
			return nil
		}
	case bool:
		r = new(big.Rat)
		if x {
			r.SetInt64(1)
		}
	default:
		return nil
	}
	d, err := sqlvalue.CastRat(r, prec, scale)
	if err != nil {
		return nil
	}
	return d
}

// decimalKind says a ValueExpr's cast target is a decimal.
func decimalKind(typ string) bool { return typ == "DECIMAL" || typ == "NUMERIC" }

// decimalType is numeric(prec, scale) as a column type.
func decimalType(prec, scale int) types.Type {
	return types.Type{Kind: types.Decimal, Precision: prec, Scale: scale}
}

// decimalDigits is the precision and scale of an expression whose type is exact: a decimal literal or column, a CAST to a decimal, a whole number (read as its type), and what + - * / % and ROUND, ABS, SIGN and POWER make of them; false for anything else. decimal is false when the expression is a whole number.
func decimalDigits(ve *tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (prec, scale int, decimal, ok bool) {
	switch ve.Kind {
	case tds.ValLit:
		if ve.LitType != nil {
			return typeDigits(t(ve))
		}
		if ve.Dec != nil {
			return ve.Dec.Precision(), ve.Dec.Scale(), true, true
		}
		if n, isInt := ve.Lit.(int64); isInt {
			return max(len(strconv.FormatInt(absInt(n), 10)), 1), 0, false, true
		}
	case tds.ValCol, tds.ValCase:
		return typeDigits(t(ve))
	case tds.ValCast:
		if decimalKind(ve.Cast) {
			return ve.CastPrec, ve.CastScale, true, true
		}
		return typeDigits(t(ve))
	case tds.ValBinary:
		if ve.Op == "~" {
			return 0, 0, false, false
		}
		if m, isMoney := moneyBinaryType(ve.Op, moneySide(ve.Left, t(ve.Left)), moneySide(ve.Right, t(ve.Right))); isMoney {
			return m.Precision, m.Scale, true, true
		}
		if ve.Unary {
			if nt, ok := negateType(t(ve.Right)); ok {
				return typeDigits(nt)
			}
		}
		lp, ls, ld, lok := decimalDigits(ve.Left, t)
		rp, rs, rd, rok := decimalDigits(ve.Right, t)
		if !lok && rok && rd && t(ve.Left).Kind == types.String {
			lp, ls, ld, lok = rp, rs, true, true // a text beside a decimal is read as the decimal's own type
		} else if !rok && lok && ld && t(ve.Right).Kind == types.String {
			rp, rs, rd, rok = lp, ls, true, true
		}
		if !lok {
			lp, ls, ld, lok = operandDigits(ve.Op, t(ve.Left)) // an expression of a number type is read as its type
		}
		if !rok {
			rp, rs, rd, rok = operandDigits(ve.Op, t(ve.Right))
		}
		if !lok || !rok {
			return 0, 0, false, false
		}
		if !ld && !rd {
			return 0, 0, false, false
		}
		p, s, ok := sqlvalue.ResultType(ve.Op, lp, ls, rp, rs)
		return p, s, true, ok
	case tds.ValFunc:
		if len(ve.Args) == 0 {
			return 0, 0, false, false
		}
		if roundNullLength(ve) {
			return 0, 0, false, false
		}
		if m, isMoney := moneyFunctionType(ve.Func, t(ve.Args[0])); isMoney {
			return m.Precision, m.Scale, true, true
		}
		if rt, ok := mathFuncType(ve.Func, t(ve.Args[0])); ok && rt.Kind == types.Decimal {
			return rt.Precision, rt.Scale, true, true
		}
	}
	return 0, 0, false, false
}

// operandDigits is typeDigits, and a bit beside a decimal under % reads as an int.
func operandDigits(op string, t types.Type) (prec, scale int, decimal, ok bool) {
	if op == "%" && t.Kind == types.Bool {
		return 10, 0, false, true
	}
	return typeDigits(t)
}

func typeDigits(t types.Type) (prec, scale int, decimal, ok bool) {
	switch t.Kind {
	case types.Decimal:
		p := t.Precision
		if p == 0 {
			p = 18
		}
		return p, t.Scale, true, true
	case types.Int8:
		return 3, 0, false, true
	case types.Int16:
		return 5, 0, false, true
	case types.Int32:
		return 10, 0, false, true
	case types.Int64:
		return 19, 0, false, true
	}
	return 0, 0, false, false
}

// cmpDecimal orders a decimal against a decimal or a whole number exactly and against a float as a float; ok is false for any other pair, which compareCS orders as it did.
func cmpDecimal(a, b any) (int, bool) {
	ad, aok := a.(sqlvalue.Decimal)
	bd, bok := b.(sqlvalue.Decimal)
	switch {
	case aok && bok:
		return ad.Cmp(bd), true
	case aok:
		return cmpDecimalWith(ad, b, 1)
	case bok:
		return cmpDecimalWith(bd, a, -1)
	}
	return 0, false
}

func cmpDecimalWith(d sqlvalue.Decimal, other any, sign int) (int, bool) {
	switch o := other.(type) {
	case int64:
		return sign * d.Cmp(sqlvalue.WholeDecimal(o, 19)), true
	case float64:
		return sign * cmpFloat(d.Float64(), o), true
	}
	return 0, false
}

// tzoffsetOfAColumn refuses DATEPART and DATENAME of tzoffset over anything that reads a column: a stored datetimeoffset holds UTC and not its source's offset, so an answer of 0 would be wrong against a source that stores one; a date type that holds no tzoffset is left to error 9810.
func tzoffsetOfAColumn(ve *tds.ValueExpr, env *Env) error {
	if (ve.Func != "DATEPART" && ve.Func != "DATENAME") || len(ve.Args) != 2 || ve.Args[0].Kind != tds.ValLit {
		return nil
	}
	word, _ := ve.Args[0].Lit.(string)
	if part, ok := sqlvalue.DatePartName(word); !ok || part != "tzoffset" || !readsColumn(ve.Args[1]) {
		return nil
	}
	fn := strings.ToLower(ve.Func)
	if env != nil {
		named := exprType(ve.Args[1], env.srcCols, env.srcIdx)
		if typ := datePartType(fn, ve.Args[1], env); typ != "" && (named.Kind != types.Time || named.Name != "") && !datePartAllows(fn, typ, "tzoffset", 0) {
			return nil
		}
	}
	return &sqlError{9810, "The datepart tzoffset of a stored column is not answered: the column holds UTC and not the offset of its source, so 0 would be wrong where the source stores one."}
}

func readsColumn(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	if ve.Kind == tds.ValCol {
		return true
	}
	if readsColumn(ve.Left) || readsColumn(ve.Right) || readsColumn(ve.Operand) || readsColumn(ve.Else) {
		return true
	}
	for _, a := range ve.Args {
		if readsColumn(a) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if readsColumn(w.Match) || readsColumn(w.Result) {
			return true
		}
	}
	return false
}

// DecimalCells holds each cell of a decimal column that declares its digits as the decimal it is: a float64, a whole number or a text becomes a Decimal at the column's precision and scale, and a decimal of another scale in a money column is held at 4 decimals; a cell that does not fit stays as it was. A row that changes is copied first, so a backend's own rows are never written.
func DecimalCells(cols []catalog.Column, data [][]any) {
	for ci, c := range cols {
		if c.Type.Kind != types.Decimal || c.Type.Precision <= 0 {
			continue
		}
		for ri, row := range data {
			if ci >= len(row) {
				continue
			}
			switch x := row[ci].(type) {
			case float64, int64, int, string:
			case sqlvalue.Decimal:
				if moneyName(c.Type) == "" || x.Scale() == c.Type.Scale && x.Precision() == c.Type.Precision {
					continue
				}
			default:
				continue
			}
			d, ok := convertDecimal(row[ci], c.Type.Precision, c.Type.Scale).(sqlvalue.Decimal)
			if !ok {
				continue
			}
			cp := append([]any(nil), row...)
			cp[ci] = d
			data[ri] = cp
		}
	}
}

// UnionDecimals gives the number columns of the arms of a set operation the one type SQL Server gives the column of the result, by its data type precedence: a float beats a decimal, a decimal beats the whole numbers, the widest whole number beats the narrower, a bit counts as a decimal(1,0), so SELECT 1 UNION ALL SELECT 2.5e0 is a float and SELECT 1 UNION ALL SELECT CAST(2 AS bigint) a bigint. Decimals take the widest scale and room for the most digits before the point, a whole number counting with the digits of its literal or the width of its type, so SELECT 2.5 UNION ALL SELECT 10.25 is 2.50 and 10.25, and past 38 digits the digits before the point are kept and the scale gives way. A text arm beside a number is read as the number, and is the error of that conversion where it is no number; texts beside texts are as wide as the widest, a text literal counting by its own length. Each arm is the columns its rows have, its select items and its rows, a row that changes being replaced by a copy; the result is the type of each column (the first arm's where nothing changes). A column with a cell of another kind is left as it is.
func UnionDecimals(armCols [][]catalog.Column, armSel [][]tds.SelectItem, armRows [][][]any) ([]catalog.Column, error) {
	out := append([]catalog.Column(nil), armCols[0]...)
	for j := range out {
		if t, ok := binaryUnion(armCols, j); ok {
			t.Nullable = out[j].Type.Nullable
			out[j].Type = t
			continue
		}
		if t, ok := textUnion(armCols, armSel, j); ok {
			t.Nullable = out[j].Type.Nullable
			out[j].Type = t
			continue
		}
		type digits struct{ prec, scale int }
		per := make([]digits, len(armCols))
		var decimals, floats, reals, bits, texts, nationals, moneys int
		widest := types.Unknown
		moneyOf := ""
		ok := true
		for a, cols := range armCols {
			if j >= len(cols) {
				ok = false
				break
			}
			t := cols[j].Type
			switch {
			case moneyName(t) != "":
				moneys++
				per[a] = digits{t.Precision, t.Scale}
				if moneyOf != "money" {
					moneyOf = moneyName(t)
				}
			case t.Kind == types.Decimal && t.Precision > 0:
				decimals++
				per[a] = digits{t.Precision, t.Scale}
			case t.Kind == types.Float64:
				floats++
				if isRealType(t) {
					reals++
				}
			case t.Kind == types.Bool:
				bits++
				per[a] = digits{1, 0}
				widest = widerWhole(widest, t.Kind)
			case t.Kind == types.Int8:
				per[a] = digits{3, 0}
				widest = widerWhole(widest, t.Kind)
			case t.Kind == types.Int16:
				per[a] = digits{5, 0}
				widest = widerWhole(widest, t.Kind)
			case t.Kind == types.Int32, t.Kind == types.Int64:
				p := 10
				if t.Kind == types.Int64 {
					p = 19
				}
				if a < len(armSel) && j < len(armSel[a]) && armSel[a][j].Expr != nil && armSel[a][j].Expr.Kind == tds.ValLit {
					if n, isInt := armSel[a][j].Expr.Lit.(int64); isInt {
						p = wholePrecision(armSel[a][j].Expr, n, nil)
					}
				}
				per[a] = digits{p, 0}
				widest = widerWhole(widest, t.Kind)
			case t.Kind == types.String:
				texts++
				switch strings.ToLower(t.Name) {
				case "nvarchar", "nchar", "ntext":
					nationals++
				}
			case t.Kind == types.Unknown:
			default:
				ok = false
			}
		}
		numbers := decimals + moneys + floats + bits
		if widest != types.Unknown {
			numbers++
		}
		if !ok || numbers == 0 {
			continue
		}
		national := texts > 0 && nationals == texts
		var typ types.Type
		switch {
		case floats > 0:
			typ = types.Type{Kind: types.Float64, Nullable: out[j].Type.Nullable}
			if reals == floats {
				typ.Name = "real"
			}
		case decimals > 0:
			scale, whole := 0, 0
			for _, d := range per {
				scale = max(scale, d.scale)
				whole = max(whole, d.prec-d.scale)
			}
			prec := min(whole+scale, sqlvalue.MaxPrecision)
			typ = decimalType(prec, min(scale, sqlvalue.MaxPrecision-whole))
		case moneys > 0:
			if err := unionMoney(armCols, armRows, j, moneyOf); err != nil {
				return nil, err
			}
			out[j].Type = moneyType(moneyOf)
			out[j].Type.Nullable = armCols[0][j].Type.Nullable
			continue
		case widest != armCols[0][j].Type.Kind || bits > 0 || texts > 0:
			typ = types.Type{Kind: widest, Nullable: out[j].Type.Nullable}
		default:
			continue
		}
		if err := convertColumn(armRows, j, func(v any) (any, bool, error) {
			return unionCell(v, typ, national)
		}); err != nil {
			return nil, err
		}
		out[j].Type = typ
	}
	return out, nil
}

// unionMoney converts column j of every arm to the money type name, the type of a money beside a whole number, a bit, a text or a smallmoney: a text is read as an amount, and a number past a smallmoney is the error SQL Server raises for the type of its arm.
func unionMoney(armCols [][]catalog.Column, armRows [][][]any, j int, name string) error {
	for a, rows := range armRows {
		kind := armCols[a][j].Type.Kind
		for ri, row := range rows {
			if j >= len(row) || row[j] == nil {
				continue
			}
			var units *big.Int
			var err error
			switch x := row[j].(type) {
			case sqlvalue.Decimal:
				units = x.Unscaled()
				if x.Precision() == moneyType(name).Precision && x.Scale() == moneyScale {
					continue
				}
			case bool:
				units = big.NewInt(int64(boolToInt(x)) * 10000)
			case int64:
				units, err = moneyIntUnits(x, name, kind != types.Int64)
			case string:
				u, ok := moneyText(x)
				switch {
				case !ok:
					err = moneySyntax(name == "smallmoney")
				case !moneyFits(u, name == "smallmoney"):
					err = moneyTextOverflow(name == "smallmoney")
				default:
					units = u
				}
			default:
				continue
			}
			if err != nil {
				return err
			}
			cp := append([]any(nil), row...)
			cp[j] = moneyValue(units, name)
			rows[ri] = cp
		}
	}
	return nil
}

// unionCell is the cell v of a set operation's arm converted to the type typ of the result; false for a cell that is already of it or that has no conversion.
func unionCell(v any, typ types.Type, national bool) (any, bool, error) {
	if s, isText := v.(string); isText {
		c, err := convertNumber(s, typ, false, "", national)
		return c, err == nil, err
	}
	switch typ.Kind {
	case types.Float64:
		switch x := v.(type) {
		case sqlvalue.Decimal:
			return roundTo(typ, x.Float64()), true, nil
		case int64:
			return roundTo(typ, float64(x)), true, nil
		case bool:
			return float64(boolToInt(x)), true, nil
		}
	case types.Decimal:
		var d sqlvalue.Decimal
		switch x := v.(type) {
		case sqlvalue.Decimal:
			d = x
		case int64:
			d = sqlvalue.WholeDecimal(x, sqlvalue.MaxPrecision)
		case bool:
			d = sqlvalue.WholeDecimal(boolToInt(x), sqlvalue.MaxPrecision)
		default:
			return v, false, nil
		}
		c, err := d.Cast(typ.Precision, typ.Scale)
		return c, err == nil, nil
	default:
		if b, isBit := v.(bool); isBit && typ.Kind != types.Bool {
			return boolToInt(b), true, nil
		}
	}
	return v, false, nil
}

// widerWhole is the wider of two whole number kinds, a bit being the narrowest.
func widerWhole(a, b types.Kind) types.Kind {
	if wholeRank(b) > wholeRank(a) {
		return b
	}
	return a
}

// convertColumn replaces each cell of column j that f changes, copying its row first so a backend's own rows are never written; it stops at the first error f raises.
func convertColumn(armRows [][][]any, j int, f func(v any) (any, bool, error)) error {
	for _, rows := range armRows {
		for ri, row := range rows {
			if j >= len(row) || row[j] == nil {
				continue
			}
			c, changed, err := f(row[j])
			if err != nil {
				return err
			}
			if changed {
				cp := append([]any(nil), row...)
				cp[j] = c
				rows[ri] = cp
			}
		}
	}
	return nil
}
