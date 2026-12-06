// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// windowArgs are the arguments of NTILE, LAG and LEAD that a window reads once for all its partitions.
type windowArgs struct {
	buckets int64
	offset  *tds.ValueExpr // the offset of LAG and LEAD cast to a bigint; nil without one
	fill    *tds.ValueExpr // ISNULL(the first argument, the default), whose type the default is converted to; nil without a default
}

const msgNtileCount = "The function 'ntile' takes only a positive int or bigint expression as its input."

func readWindowArgs(w *tds.WindowSpec, idx map[string]int, env *Env) (*windowArgs, error) {
	a := &windowArgs{}
	switch w.Func {
	case "NTILE":
		n, err := ntileCount(w, idx, env)
		if err != nil {
			return nil, err
		}
		a.buckets = n
	case "LAG", "LEAD":
		if len(w.Args) >= 2 {
			a.offset = &tds.ValueExpr{Kind: tds.ValCast, Cast: "BIGINT", Left: w.Args[1]}
		}
		if len(w.Args) >= 3 {
			a.fill = &tds.ValueExpr{Kind: tds.ValFunc, Func: "ISNULL", Args: []*tds.ValueExpr{w.Args[0], w.Args[2]}}
		}
	}
	return a, nil
}

// ntileCount reads the count of NTILE as SQL Server does: a standalone expression of an int, a bigint or a decimal of scale 0 that is 1 or more is the count, a column is Msg 4195 and any other value Msg 4116.
func ntileCount(w *tds.WindowSpec, idx map[string]int, env *Env) (int64, error) {
	if len(w.Args) == 0 {
		return 1, nil
	}
	col := ""
	walkCols(w.Args[0], func(c string) bool {
		if _, ok := resolveCol(idx, c); ok {
			col = c
			return true
		}
		return false
	})
	if col != "" {
		return 0, &sqlError{4195, "The reference to column \"" + bareName(col) + "\" is not allowed in an argument to the NTILE function. Only references to columns at an outer scope or standalone expressions and subqueries are allowed here."}
	}
	if env == nil {
		env = &Env{}
	}
	v, err := evalValue(nil, nil, w.Args[0], env)
	if err != nil {
		return 0, err
	}
	var n int64
	switch x := v.(type) {
	case int64:
		n = x
	case int:
		n = int64(x)
	case sqlvalue.Decimal:
		if x.Scale() == 0 {
			n, _ = wholeOfDecimal(x)
		}
	}
	if n < 1 {
		return 0, &sqlError{4116, msgNtileCount}
	}
	return n, nil
}

// lagLead answers LAG and LEAD: the offset and the default are read for every row, the offset as a bigint (NULL takes the default, a negative one is Msg 8730) and the default converted to the type of the first argument, as ISNULL converts its replacement.
func lagLead(w *tds.WindowSpec, a *windowArgs, members []int, rows [][]any, idx map[string]int, env *Env, out []any) error {
	count := int64(len(members))
	for i, m := range members {
		row := rows[m]
		off, hasOff := int64(1), true
		if a.offset != nil {
			v, err := evalValue(idx, row, a.offset, env)
			if err != nil {
				return err
			}
			off, hasOff = toInt(v)
			if hasOff && off < 0 {
				return &sqlError{8730, "Offset parameter for Lag and Lead functions cannot be a negative value."}
			}
		}
		var def any
		if a.fill != nil {
			v, err := evalValue(idx, row, w.Args[2], env)
			if err != nil {
				return err
			}
			if env != nil {
				v, err = env.arithNull(env.chosen(idx, row, a.fill, v, w.Args[2]))
				if err != nil {
					return err
				}
			}
			def = v
		}
		at, here := int64(i), int64(-1)
		switch {
		case !hasOff:
		case w.Func == "LEAD" && off < count-at:
			here = at + off
		case w.Func == "LAG" && off <= at:
			here = at - off
		}
		if here < 0 {
			out[m] = def
			continue
		}
		v, err := evalValue(idx, rows[members[here]], w.Args[0], env)
		if err != nil {
			return err
		}
		out[m] = v
	}
	return nil
}
