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
	if len(sel) == 0 {
		sel = []tds.SelectItem{{Column: "*"}} // SELECT * has no items
	}
	for _, it := range sel {
		if isStar(it) {
			for _, at := range starColumns(cols, it.Column) {
				exact = append(exact, env.kindOfCol(cols[at].Name) != collNone)
			}
			continue
		}
		exact = append(exact, env.kindOfCol(it.Column) != collNone)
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

// armItemLabels is for each column a SELECT answers the COLLATE written in its select item, "" where it has none; a * stands for as many columns as the SELECT answers beyond its other items, so an item before the first * or after the last one is placed, and one between two is not.
func armItemLabels(cols []catalog.Column, sel []tds.SelectItem) []string {
	first, last := len(sel), -1
	for j, it := range sel {
		if isStar(it) {
			first, last = min(first, j), j
		}
	}
	shift := len(cols) - len(sel)
	out := make([]string, len(cols))
	for j, it := range sel {
		if it.Expr == nil || j > first && j < last {
			continue
		}
		at := j
		if j > last {
			at += shift
		}
		out[at] = collate.Of(it.Expr)
	}
	return out
}

// UnionLabels is for each column of a set operation the _CS_ or _BIN collation a COLLATE written in the same column of one of its SELECTs names, "" where none does; nil where no column has one. A * stands for as many columns as the SELECT answers beyond its other items, so an item before the first * or after the last one is placed, and one between two is not.
func UnionLabels(armCols [][]catalog.Column, armSel [][]tds.SelectItem) []string {
	var labels []string
	for i, sel := range armSel {
		for at, label := range armItemLabels(armCols[i], sel) {
			if !fold.CaseSensitive(label) {
				continue
			}
			if labels == nil {
				labels = make([]string, len(armCols[0]))
			}
			if labels[at] == "" {
				labels[at] = label
			}
		}
	}
	return labels
}

// CollationConflict is Msg 468 for two COLLATE labels that name different collations in the operation op ("equal to", "UNION"): SQL Server names the later label first. It is nil where either is empty, one SQL Server does not list (Msg 448 takes that) or both name the same collation.
func CollationConflict(first, later, op string) error {
	a, ok := CanonicalCollation(first)
	b, ok2 := CanonicalCollation(later)
	if !ok || !ok2 || a == b {
		return nil
	}
	return &sqlError{468, "Cannot resolve the collation conflict between \"" + b + "\" and \"" + a + "\" in the " + op + " operation."}
}

// Conflict is Msg 468 for the labels of the operands of one operation, in the order they were written: the first label is set against each later one, and the last conflict is the one SQL Server reports.
func Conflict(op string, labels ...string) error {
	first := ""
	var err error
	for _, l := range labels {
		if first == "" {
			first = l
		} else if e := CollationConflict(first, l, op); e != nil {
			err = e
		}
	}
	return err
}

// ConflictOps is how SQL Server names a comparison in Msg 468.
var ConflictOps = map[tds.Op]string{
	tds.OpLike: "like", tds.OpEq: "equal to", tds.OpNe: "not equal to", tds.OpLt: "less than", tds.OpLe: "less than or equal to",
	tds.OpGt: "greater than", tds.OpGe: "greater than or equal to",
}

// SetOpName is how SQL Server names a set operation in a collation conflict.
func SetOpName(op tds.SetOp) string {
	switch op {
	case tds.SetUnionAll:
		return "UNION ALL"
	case tds.SetExcept:
		return "EXCEPT"
	}
	return "UNION"
}

// SetOpConflict is Msg 468 for the labels of the SELECTs of a set operation, ops[i] joining the SELECT i and i+1. INTERSECT binds first, and a run of one operation is one operation over all its operands, so the first label of it is set against each later one and the last conflict of it is reported; the operations are read from the first, and the first that conflicts ends the search. A SELECT without a label takes that of the SELECTs it is joined to.
func SetOpConflict(labels []string, ops []tds.SetOp) error {
	type term struct {
		label string
		err   error
	}
	var terms []term
	var joins []tds.SetOp
	cur := []string{labels[0]}
	flush := func() {
		first := ""
		for _, l := range cur {
			if l != "" {
				first = l
				break
			}
		}
		terms = append(terms, term{first, Conflict("INTERSECT", cur...)})
	}
	for i, op := range ops {
		if op == tds.SetIntersect {
			cur = append(cur, labels[i+1])
			continue
		}
		flush()
		cur = []string{labels[i+1]}
		joins = append(joins, op)
	}
	flush()
	if terms[0].err != nil {
		return terms[0].err
	}
	group, seen := []string{terms[0].label}, terms[0].label
	for k := 1; k < len(terms); k++ {
		if terms[k].err != nil {
			return terms[k].err
		}
		group = append(group, terms[k].label)
		if seen == "" {
			seen = terms[k].label
		}
		if k+1 < len(terms) && joins[k] == joins[k-1] {
			continue
		}
		if err := Conflict(SetOpName(joins[k-1]), group...); err != nil {
			return err
		}
		group = []string{seen}
	}
	return nil
}

// UnionConflict is Msg 468 for a set operation whose SELECTs write different COLLATE labels in the same column.
func UnionConflict(armCols [][]catalog.Column, armSel [][]tds.SelectItem, ops []tds.SetOp) error {
	armLabels := make([][]string, len(armSel))
	for i, sel := range armSel {
		armLabels[i] = armItemLabels(armCols[i], sel)
	}
	for at := range armCols[0] {
		labels := make([]string, len(armLabels))
		for i, l := range armLabels {
			labels[i] = l[at]
		}
		if err := SetOpConflict(labels, ops); err != nil {
			return err
		}
	}
	return nil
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
