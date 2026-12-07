// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// constOrderFuncs are the scalar functions SQL Server folds when every argument is a constant, read from SQL Server 2022; UPPER, LOWER, ISNULL and the functions of the clock, a seed or a session are not folded and so order by something.
var constOrderFuncs = map[string]bool{
	"ABS": true, "ASCII": true, "CEILING": true, "CHAR": true, "CHARINDEX": true, "COALESCE": true, "CONCAT": true,
	"DATEADD": true, "DATEDIFF": true, "DATEFROMPARTS": true, "DATETIME2FROMPARTS": true, "DATETIMEFROMPARTS": true, "DATETIMEOFFSETFROMPARTS": true, "DATENAME": true, "DATEPART": true, "DATETRUNC": true,
	"DAY": true, "DEGREES": true, "EOMONTH": true, "EXP": true, "FLOOR": true, "GREATEST": true, "IIF": true,
	"ISNUMERIC": true, "LEAST": true, "LEFT": true, "LEN": true, "LOG": true, "LTRIM": true, "MONTH": true,
	"NCHAR": true, "NULLIF": true, "PATINDEX": true, "PI": true, "POWER": true, "REPLACE": true, "REPLICATE": true,
	"REVERSE": true, "RIGHT": true, "ROUND": true, "RTRIM": true, "SIGN": true, "SPACE": true, "SQRT": true,
	"SMALLDATETIMEFROMPARTS": true, "SQUARE": true, "TIMEFROMPARTS": true, "STR": true, "STUFF": true, "SUBSTRING": true, "TRIM": true, "UNICODE": true, "YEAR": true,
}

// isConstOrderExpr reports whether SQL Server calls ve a constant expression in an ORDER BY (Msg 408): literals joined by operators, casts, CASE and the functions above, with no column, sub-query, variable or outer column part. A CASE is folded to the branch a constant condition picks, and an expression that fails when it is folded (1/0) is left to be read per row.
func isConstOrderExpr(ve *tds.ValueExpr, env *Env) bool {
	if ve == nil {
		return true
	}
	switch ve.Kind {
	case tds.ValLit:
		return !ve.Bound
	case tds.ValBinary:
		return isConstOrderExpr(ve.Left, env) && isConstOrderExpr(ve.Right, env)
	case tds.ValCast:
		return isConstOrderExpr(ve.Left, env) && allConstOrder(ve.Args, env)
	case tds.ValFunc:
		return constOrderFuncs[strings.ToUpper(ve.Func)] && allConstOrder(ve.Args, env)
	case tds.ValCase:
		return isConstOrderCase(ve, env)
	}
	return false
}

func isConstOrderCase(ve *tds.ValueExpr, env *Env) bool {
	none := map[string]int{}
	for _, w := range ve.Whens {
		hit := false
		if w.Cond != nil {
			if !isConstOrderCond(w.Cond, env) {
				return false
			}
			ok, err := evalExpr(none, nil, w.Cond, env)
			if err != nil {
				return false
			}
			hit = ok
		} else {
			if !isConstOrderExpr(ve.Operand, env) || !isConstOrderExpr(w.Match, env) {
				return false
			}
			ov, err := evalValue(none, nil, ve.Operand, env)
			if err != nil {
				return false
			}
			mv, err := evalValue(none, nil, w.Match, env)
			if err != nil {
				return false
			}
			c, ok := compareCS(ov, mv, false, isNationalType(env.typeOf(ve.Operand)) || isNationalType(env.typeOf(w.Match)))
			hit = ok && c == 0
		}
		if hit {
			return isConstOrderExpr(w.Result, env)
		}
	}
	return isConstOrderExpr(ve.Else, env)
}

func allConstOrder(args []*tds.ValueExpr, env *Env) bool {
	for _, a := range args {
		if !isConstOrderExpr(a, env) {
			return false
		}
	}
	return true
}

func foldsToConstant(ve *tds.ValueExpr, env *Env) bool {
	if !isConstOrderExpr(ve, env) {
		return false
	}
	_, err := evalValue(map[string]int{}, nil, ve, env)
	return err == nil
}

func isConstOrderCond(e *tds.Expr, env *Env) bool {
	if e == nil {
		return true
	}
	if p := e.Pred; p != nil {
		if p.Sub != nil || p.LeftExpr == nil || !isConstOrderExpr(p.LeftExpr, env) {
			return false
		}
		if v, ok := p.Value.(*tds.ValueExpr); ok && !isConstOrderExpr(v, env) {
			return false
		}
		if _, ok := p.Value.(tds.ColRef); ok {
			return false
		}
	}
	for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
		for _, c := range group {
			if c != nil && !isConstOrderCond(c, env) {
				return false
			}
		}
	}
	return e.Pred != nil || len(e.And) > 0 || len(e.Or) > 0 || e.Not != nil
}
