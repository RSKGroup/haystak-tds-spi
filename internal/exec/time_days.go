// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A datetime or a smalldatetime beside a number in a comparison reads the number as the datetime it counts days to, 1900-01-01 being 0, as SQL Server converts the side of lower precedence; a number past the range of the type is error 8115.

func isNumberValue(v any) bool {
	switch v.(type) {
	case int, int64, float64, bool, sqlvalue.Decimal:
		return true
	}
	return false
}

// datetimeName is "datetime" or "smalldatetime" for the type of a date that a number is read beside as days; "" for any other.
func datetimeName(t types.Type) string {
	if t.Kind != types.Time {
		return ""
	}
	switch name := timeTypeName(t); name {
	case "datetime", "smalldatetime":
		return name
	}
	return ""
}

// numberAsDatetime is the number as the datetime or smalldatetime it counts days to, error 8115 where that is past the type.
func numberAsDatetime(env *Env, name string, number any, side *tds.ValueExpr) (any, error) {
	if side == nil {
		side = &tds.ValueExpr{Kind: tds.ValLit}
	}
	return castNumberToDate(&tds.ValueExpr{Kind: tds.ValCast, Cast: strings.ToUpper(name), Left: side}, number, env)
}

// timeNumberValues reads the number of two compared values one of which is a datetime or a smalldatetime as the date it counts days to; r is nil for a value a predicate holds as it is.
func timeNumberValues(env *Env, l, r *tds.ValueExpr, lv, rv any) (any, any, error) {
	_, lTime := lv.(time.Time)
	_, rTime := rv.(time.Time)
	switch {
	case lTime && isNumberValue(rv):
		if name := datetimeName(env.typeOf(l)); name != "" {
			c, err := numberAsDatetime(env, name, rv, r)
			return lv, c, err
		}
	case rTime && isNumberValue(lv) && r != nil:
		if name := datetimeName(env.typeOf(r)); name != "" {
			c, err := numberAsDatetime(env, name, lv, l)
			return c, rv, err
		}
	}
	return lv, rv, nil
}

// timeNumberList reads the numbers of the list of an IN beside a datetime or a smalldatetime as the date they count days to, up to the first that equals it; a number past the type is error 8115 only where no member equals it, as SQL Server answers.
func timeNumberList(env *Env, p *tds.Predicate, v any, list []any) ([]any, error) {
	if _, ok := v.(time.Time); !ok {
		return list, nil
	}
	name := datetimeName(env.predType(p.LeftExpr, p.Column))
	if name == "" {
		return list, nil
	}
	out := append([]any(nil), list...)
	var failed error
	for i, item := range list {
		if !isNumberValue(item) {
			continue
		}
		c, err := numberAsDatetime(env, name, item, nil)
		if err != nil {
			failed = err
			continue
		}
		out[i] = c
		if cmpTruth(tds.OpEq, v, c, false, false) == truthTrue {
			return out[:i+1], nil
		}
	}
	if failed != nil {
		return nil, failed
	}
	return out, nil
}

// timeNumberLeft reads a number beside the list of a sub-select of datetimes or smalldatetimes as the date it counts days to, which SQL Server does for each value the sub-select answers that is not NULL, so a list of none is no error.
func timeNumberLeft(env *Env, p *tds.Predicate, v any, list []any) (any, error) {
	if !isNumberValue(v) {
		return v, nil
	}
	t, _ := subLeftType(env, p, list)
	name := datetimeName(t)
	if name == "" {
		return v, nil
	}
	return numberAsDatetime(env, name, v, nil)
}

// constantNumber is the value of an operand SQL Server folds when it compiles the statement, if that is a number.
func constantNumber(ve *tds.ValueExpr, env *Env) (any, bool) {
	if ve == nil || !isConstOrderExpr(ve, env) {
		return nil, false
	}
	v, err := evalValue(map[string]int{}, nil, ve, env)
	return v, err == nil && isNumberValue(v)
}

// timeDaysClash is the error 8115 of a comparison with a datetime or a smalldatetime on one side and a constant number past the type on the other, which SQL Server reads when it compiles the statement, so a table with no row raises it too.
func timeDaysClash(p *tds.Predicate, env *Env) error {
	items, ok := predItems(p, env)
	if !ok {
		return nil
	}
	left := sideExpr(p.LeftExpr, p.Column)
	for _, it := range items {
		right := timeOperand(it)
		if right == nil {
			continue
		}
		a, b := left, right
		if datetimeName(env.typeOf(a)) == "" {
			a, b = right, left
		}
		name := datetimeName(env.typeOf(a))
		if name == "" {
			continue
		}
		if v, ok := constantNumber(b, env); ok {
			if _, err := numberAsDatetime(env, name, v, b); err != nil {
				return err
			}
		}
	}
	return nil
}

// timeNullif is NULLIF of a datetime or a smalldatetime and a number: the number is read as the date it counts days to before the two are compared, and the first argument is the answer.
func timeNullif(ve *tds.ValueExpr, args []any, env *Env) (any, bool, error) {
	if ve.Func != "NULLIF" || len(args) != 2 {
		return nil, false, nil
	}
	_, aTime := args[0].(time.Time)
	_, bTime := args[1].(time.Time)
	if aTime == bTime || !isNumberValue(args[0]) && !isNumberValue(args[1]) {
		return nil, false, nil
	}
	a, b, err := timeNumberValues(env, ve.Args[0], ve.Args[1], args[0], args[1])
	if err != nil {
		return nil, true, err
	}
	if cmpTruth(tds.OpEq, a, b, false, false) == truthTrue {
		return nil, true, nil
	}
	return args[0], true, nil
}
