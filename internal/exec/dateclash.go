// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A date, time, datetime2 or datetimeoffset beside a number, a NULL, a bit, a text, another date or a datetime under + or - is an error SQL Server finds from the operand types, before any row is read.

func clashingTime(name string) bool {
	switch name {
	case "date", "time", "datetime2", "datetimeoffset":
		return true
	}
	return false
}

// timeName is the SQL type of an expression that is a date or a time, "" for anything else.
func timeName(ve *tds.ValueExpr, env *Env) string {
	if ve == nil || env.typeOf(ve).Kind != types.Time {
		return ""
	}
	name, _ := temporalType(ve, env)
	return name
}

func isNullLiteral(ve *tds.ValueExpr) bool {
	return ve.Kind == tds.ValLit && ve.Lit == nil && ve.Dec == nil && ve.LitType == nil
}

func isNumberType(k types.Kind) bool {
	switch k {
	case types.Int8, types.Int16, types.Int32, types.Int64, types.Float64, types.Decimal:
		return true
	}
	return false
}

// dateClash is that error for one operator node: 206 for a number (a NULL typed as one included), 402 for a NULL that has no type; nil where the operands are not such a pair or the engine cannot type them.
func dateClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValBinary || (ve.Op != "+" && ve.Op != "-") || env == nil || env.plans == nil || ve.Left == nil || ve.Right == nil {
		return nil
	}
	ln, rn := timeName(ve.Left, env), timeName(ve.Right, env)
	switch {
	case ln != "" && rn != "":
		return timePairClash(ve, ln, rn)
	case clashingTime(ln) && rn == "":
		return clashWith(ve, ln, ve.Right, env, true)
	case clashingTime(rn) && ln == "":
		return clashWith(ve, rn, ve.Left, env, false)
	}
	return nil
}

func operatorVerb(op string) string {
	if op == "-" {
		return "subtract"
	}
	return "add"
}

// timePairClash is two dates or times under + or -: Msg 8117 naming the left operand when both are a date, time, datetime2 or datetimeoffset, Msg 402 naming both when one is and the other a datetime or smalldatetime; two datetimes are a sum or a difference.
func timePairClash(ve *tds.ValueExpr, ln, rn string) error {
	switch lc, rc := clashingTime(ln), clashingTime(rn); {
	case lc && rc:
		return &sqlError{8117, "Operand data type " + ln + " is invalid for " + operatorVerb(ve.Op) + " operator."}
	case lc || rc:
		return &sqlError{402, "The data types " + ln + " and " + rn + " are incompatible in the " + operatorVerb(ve.Op) + " operator."}
	}
	return nil
}

// plainOperandName is the SQL type of a bit, a text, a binary or a uniqueidentifier operand that the expression itself declares (a cast, a typed column, a text literal or function); false for anything the engine cannot say is one, so such an operand is read as it was before.
func plainOperandName(ve *tds.ValueExpr, env *Env) (string, bool) {
	switch ve.Kind {
	case tds.ValLit:
		if ve.LitType != nil {
			return typedOperandName(*ve.LitType, "varchar")
		}
		if _, text := ve.Lit.(string); text {
			if ve.National {
				return "nvarchar", true
			}
			return "varchar", true
		}
	case tds.ValCast:
		switch c := strings.ToUpper(ve.Cast); c {
		case "BIT", "VARCHAR", "NVARCHAR", "CHAR", "NCHAR", "TEXT", "NTEXT", "VARBINARY", "BINARY", "UNIQUEIDENTIFIER":
			return strings.ToLower(c), true
		}
	case tds.ValCol:
		return typedOperandName(env.typeOf(ve), "varchar")
	case tds.ValFunc:
		switch ve.Func {
		case "UPPER", "LOWER", "LTRIM", "RTRIM", "TRIM", "SUBSTRING", "LEFT", "RIGHT", "REPLACE", "REVERSE", "STUFF", "REPLICATE":
			if len(ve.Args) > 0 {
				text := ve.Args[0]
				if ve.Func == "TRIM" {
					text = ve.Args[len(ve.Args)-1]
				}
				if name, ok := plainOperandName(text, env); ok && name != "bit" && name != "uniqueidentifier" && !strings.Contains(name, "binary") {
					return name, true
				}
			}
		case "CONCAT", "CONCAT_WS", "STR", "CHAR", "SPACE":
			return "varchar", true
		case "FORMAT", "NCHAR":
			return "nvarchar", true
		}
	}
	return "", false
}

// typedOperandName names a bit, text, binary or uniqueidentifier type; text is the name of a text that declares none.
func typedOperandName(t types.Type, text string) (string, bool) {
	switch t.Kind {
	case types.Bool:
		return "bit", true
	case types.UUID:
		return "uniqueidentifier", true
	case types.Bytes:
		return fallbackName(t.Name, "varbinary"), true
	case types.String:
		return fallbackName(t.Name, text), true
	}
	return "", false
}

func fallbackName(name, def string) string {
	if name == "" {
		return def
	}
	return strings.ToLower(name)
}

func clashWith(ve *tds.ValueExpr, name string, other *tds.ValueExpr, env *Env, timeFirst bool) error {
	if isNullLiteral(other) {
		return incompatible(ve, name, "NULL", timeFirst)
	}
	if isNumberType(env.typeOf(other).Kind) {
		return &sqlError{206, "Operand type clash: " + name + " is incompatible with " + numberTypeName(other, nil, env)}
	}
	if o, ok := plainOperandName(other, env); ok {
		if o == "uniqueidentifier" {
			left := name
			if !timeFirst {
				left = o
			}
			return &sqlError{8117, "Operand data type " + left + " is invalid for " + operatorVerb(ve.Op) + " operator."}
		}
		return incompatible(ve, name, o, timeFirst)
	}
	return nil
}

func incompatible(ve *tds.ValueExpr, timeName, other string, timeFirst bool) error {
	l, r := timeName, other
	if !timeFirst {
		l, r = r, l
	}
	return &sqlError{402, "The data types " + l + " and " + r + " are incompatible in the " + operatorVerb(ve.Op) + " operator."}
}

// nodeClash is the compile-time error of one value node, from the types of its operands.
func nodeClash(ve *tds.ValueExpr, env *Env) error {
	if err := timeDateClash(ve, env); err != nil {
		return err
	}
	if err := negateClash(ve, env); err != nil {
		return err
	}
	if err := bitNotClash(ve, env); err != nil {
		return err
	}
	if err := mathArgClash(ve, env); err != nil {
		return err
	}
	if err := dateClash(ve, env); err != nil {
		return err
	}
	if err := binaryClash(ve, env); err != nil {
		return err
	}
	if err := castTimeClash(ve, env); err != nil {
		return err
	}
	if err := castGUIDClash(ve, env); err != nil {
		return err
	}
	if err := guidArithClash(ve, env); err != nil {
		return err
	}
	if err := formatClash(ve, env); err != nil {
		return err
	}
	if err := dateAddClash(ve); err != nil {
		return err
	}
	if err := fromPartsClash(ve, env); err != nil {
		return err
	}
	if err := guidFuncClash(ve, env); err != nil {
		return err
	}
	if err := guidBranchClash(ve, env); err != nil {
		return err
	}
	if err := guidNullifClash(ve, env); err != nil {
		return err
	}
	if err := timeNullifClash(ve, env); err != nil {
		return err
	}
	if err := timeCaseClash(ve, env); err != nil {
		return err
	}
	if err := nullOnlyClash(ve); err != nil {
		return err
	}
	if err := parseTarget(ve); err != nil {
		return err
	}
	if err := arithClash(ve, env); err != nil {
		return err
	}
	if err := lengthClash(ve, env); err != nil {
		return err
	}
	return moduloClash(ve, env)
}

// valueClash is the first compile-time error inside a value expression, operands before the node that holds them.
func valueClash(ve *tds.ValueExpr, env *Env) error {
	if ve == nil || ve.Kind == tds.ValSubquery {
		return nil
	}
	for _, c := range []*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else} {
		if err := valueClash(c, env); err != nil {
			return err
		}
	}
	for _, a := range ve.Args {
		if err := valueClash(a, env); err != nil {
			return err
		}
	}
	for _, w := range ve.Whens {
		if err := valueClash(w.Match, env); err != nil {
			return err
		}
		if err := valueClash(w.Result, env); err != nil {
			return err
		}
	}
	return nodeClash(ve, env)
}

// staticChecks raises what SQL Server raises at compile for the expressions of q, whether or not a row reaches them.
func staticChecks(q *tds.Query, env *Env) error {
	if err := windowPlacement(q); err != nil {
		return err
	}
	if err := orderError(q, env, groupErrors(q, env)); err != nil {
		return err
	}
	if err := collateClash(q, env); err != nil {
		return err
	}
	var walk func(*tds.ValueExpr) error
	var walkExpr func(*tds.Expr) error
	walkWindow := func(w *tds.WindowSpec) error {
		if w == nil {
			return nil
		}
		for _, a := range w.Args {
			if err := walk(a); err != nil {
				return err
			}
		}
		for _, e := range w.PartitionExprs {
			if err := walk(e); err != nil {
				return err
			}
		}
		for _, o := range w.OrderBy {
			if err := windowOrderConstant(o, env); err != nil {
				return err
			}
		}
		for _, o := range append(append([]tds.OrderItem(nil), w.OrderBy...), w.WithinGroup...) {
			if err := walk(o.Expr); err != nil {
				return err
			}
		}
		return nil
	}
	walk = func(ve *tds.ValueExpr) error {
		if ve == nil || ve.Kind == tds.ValSubquery {
			return nil
		}
		for _, c := range []*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else} {
			if err := walk(c); err != nil {
				return err
			}
		}
		for _, a := range ve.Args {
			if err := walk(a); err != nil {
				return err
			}
		}
		if err := walkWindow(ve.Window); err != nil {
			return err
		}
		for _, o := range ve.AggOrder {
			if err := windowOrderConstant(o, env); err != nil {
				return err
			}
			if err := walk(o.Expr); err != nil {
				return err
			}
		}
		for _, w := range ve.Whens {
			if err := walk(w.Match); err != nil {
				return err
			}
			if err := walk(w.Result); err != nil {
				return err
			}
			if err := walkExpr(w.Cond); err != nil {
				return err
			}
		}
		return nodeClash(ve, env)
	}
	walkExpr = func(e *tds.Expr) error {
		if e == nil {
			return nil
		}
		if p := e.Pred; p != nil {
			if err := binaryPredClash(p, env); err != nil {
				return err
			}
			if err := timeTextClash(p, env); err != nil {
				return err
			}
			if err := guidPredClash(p, env); err != nil {
				return err
			}
			if err := timeNumberClash(p, env); err != nil {
				return err
			}
			if err := walk(p.LeftExpr); err != nil {
				return err
			}
			if ve, ok := p.Value.(*tds.ValueExpr); ok {
				if err := walk(ve); err != nil {
					return err
				}
			}
		}
		for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
			for _, c := range group {
				if err := walkExpr(c); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, j := range q.Joins {
		if err := walkExpr(j.On); err != nil {
			return err
		}
		if err := textLiteralClashes(j.On, env); err != nil {
			return err
		}
	}
	for _, it := range q.Select {
		if err := walk(it.Expr); err != nil {
			return err
		}
		if err := walk(it.ArgExpr); err != nil {
			return err
		}
		if err := walkWindow(it.Window); err != nil {
			return err
		}
		for _, o := range it.AggOrder {
			if err := windowOrderConstant(o, env); err != nil {
				return err
			}
			if err := walk(o.Expr); err != nil {
				return err
			}
		}
	}
	if err := walkExpr(q.Where); err != nil {
		return err
	}
	if _, folded := foldLiterals(q.Where); !folded && q.Table != "" && (!q.LimitTop || q.Limit != 0 || q.LimitExpr != nil) {
		if err := textLiteralClashes(q.Where, env); err != nil {
			return err
		}
	}
	if err := walkExpr(q.Having); err != nil {
		return err
	}
	for _, o := range q.OrderBy {
		if err := walk(o.Expr); err != nil {
			return err
		}
	}
	for _, g := range q.GroupExprs {
		if err := walk(g.Expr); err != nil {
			return err
		}
	}
	return nil
}

// windowOrderConstant is Msg 5308 for a window ORDER BY term that is a positive whole number and Msg 5309 for any other constant: a window sorts by an expression of its rows, not by a position or a value.
func windowOrderConstant(o tds.OrderItem, env *Env) error {
	if o.Expr == nil || !isConstOrderExpr(o.Expr, env) {
		return nil
	}
	v, err := evalValue(map[string]int{}, nil, o.Expr, env)
	if err != nil {
		return nil
	}
	if n, ok := v.(int64); ok && n > 0 {
		return &sqlError{5308, "Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}
	}
	return &sqlError{5309, "Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}
}
