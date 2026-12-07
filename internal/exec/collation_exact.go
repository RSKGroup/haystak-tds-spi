// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/internal/collate"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// operandKind is the order the COLLATE written in an operand, or in the operand a function takes its text from, asks of its texts.
func (e *Env) operandKind(ve *tds.ValueExpr) collKind {
	k := collationOrder(collate.Of(ve))
	if k != collDictSQL {
		return k
	}
	return settled(k, e != nil && isNationalType(e.collatedType(ve)))
}

// collatedType is the type of an operand a COLLATE labels; an expression over an aggregate is typed by its aggregates.
func (e *Env) collatedType(ve *tds.ValueExpr) types.Type {
	if e != nil && hasAggCall(ve) {
		return aggExprType(ve, e.srcCols, e.srcIdx)
	}
	return e.typeOf(ve)
}

// kindOfCol is the order a COLLATE asks of the synthetic column name; collNone where none does.
func (e *Env) kindOfCol(name string) collKind {
	if e == nil {
		return collNone
	}
	return e.kinds[name]
}

// markKind notes that the synthetic column name holds texts a COLLATE orders as k.
func (e *Env) markKind(name string, k collKind) {
	if e != nil && e.kinds != nil && k != collNone {
		e.kinds[name] = k
	}
}

// exactOutput says for each column the select list answers whether its texts are told apart by case, which a _CS_ or _BIN COLLATE in the item makes so; nil where none is.
func exactOutput(cols []catalog.Column, sel []tds.SelectItem, env *Env) []bool {
	if env == nil {
		return nil
	}
	var exact []bool
	for _, it := range sel {
		n := 1
		if isStar(it) {
			n = len(starColumns(cols, it.Column))
		}
		on := env.kindOfCol(it.Column) != collNone
		for ; n > 0; n-- {
			exact = append(exact, on)
		}
	}
	return anyTrue(exact)
}

// aggExact says for each column an aggregate query answers whether its texts are told apart by case: a computed column by the COLLATE in it, a MIN or MAX by the COLLATE of its argument.
func aggExact(sel []tds.SelectItem, env *Env) []bool {
	if env == nil {
		return nil
	}
	exact := make([]bool, len(sel))
	for i, it := range sel {
		exact[i] = env.itemKind(it) != collNone
	}
	return anyTrue(exact)
}

// itemKind is the order a COLLATE asks of the texts a select item of a grouped query answers: that of a computed item, that of the argument of a MIN or a MAX.
func (e *Env) itemKind(it tds.SelectItem) collKind {
	switch {
	case it.Expr != nil:
		return e.operandKind(it.Expr)
	case it.Agg == tds.AggMin || it.Agg == tds.AggMax:
		return e.kindOfCol(it.Arg)
	}
	return collNone
}

func anyTrue(b []bool) []bool {
	for _, v := range b {
		if v {
			return b
		}
	}
	return nil
}

// windowKind is the order a window function that answers one of its argument texts takes from that argument's COLLATE.
func (e *Env) windowKind(w *tds.WindowSpec) collKind {
	switch w.Func {
	case "MIN", "MAX", "FIRST_VALUE", "LAST_VALUE", "LAG", "LEAD":
		if len(w.Args) > 0 {
			return e.operandKind(w.Args[0])
		}
	}
	return collNone
}

// UnionLabels is for each column of a set operation the _CS_ or _BIN collation a COLLATE written in the same column of one of its SELECTs names, "" where none does; nil where no column has one. A * stands for as many columns as the SELECT answers beyond its other items, so an item before the first * or after the last one is placed, and one between two is not.
func UnionLabels(armCols [][]catalog.Column, armSel [][]tds.SelectItem) []string {
	var labels []string
	for i, sel := range armSel {
		first, last := len(sel), -1
		for j, it := range sel {
			if isStar(it) {
				first, last = min(first, j), j
			}
		}
		shift := len(armCols[i]) - len(sel)
		for j, it := range sel {
			if it.Expr == nil || j > first && j < last {
				continue
			}
			label := collate.Of(it.Expr)
			if !fold.CaseSensitive(label) {
				continue
			}
			if labels == nil {
				labels = make([]string, len(armCols[0]))
			}
			at := j
			if j > last {
				at += shift
			}
			if labels[at] == "" {
				labels[at] = label
			}
		}
	}
	return labels
}

// LabelsExact is for each column of a set operation whether its label tells letters of another case apart; nil where none does.
func LabelsExact(labels []string) []bool {
	var exact []bool
	for i, l := range labels {
		if l != "" {
			if exact == nil {
				exact = make([]bool, len(labels))
			}
			exact[i] = true
		}
	}
	return exact
}
