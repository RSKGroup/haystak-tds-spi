// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/collate"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// collKind is how a COLLATE in the statement orders the texts it labels.
type collKind int

const (
	collNone      collKind = iota // no COLLATE that orders: the texts keep the statement's order
	collDict                      // a _CS_ collation: dictionary order, a lower case letter before its capital
	collDictSQL                   // a SQL_ _CS_ collation, which orders a varchar as collDictUpper and any other text as collDict
	collDictUpper                 // a capital before its lower case letter
	collCode                      // a _BIN or _BIN2 collation: code point order
)

func collationOrder(name string) collKind {
	switch {
	case fold.Binary(name):
		return collCode
	case !fold.CaseSensitive(name):
		return collNone
	case strings.HasPrefix(strings.ToUpper(name), "SQL_"):
		return collDictSQL
	}
	return collDict
}

// settled is k with a SQL_ collation read for a text that is national or not.
func settled(k collKind, national bool) collKind {
	switch {
	case k != collDictSQL:
		return k
	case national:
		return collDict
	}
	return collDictUpper
}

// textCompare orders two texts under a COLLATE: by code point for collCode, otherwise by the letters regardless of case (by a varchar's rules under a SQL_ collation, by the Windows ones under any other) and then by the case of each letter, a small letter first except under collDictUpper.
func textCompare(a, b string, kind collKind) int {
	if kind == collCode {
		return strings.Compare(fold.Pad(a), fold.Pad(b))
	}
	return fold.CompareCS(a, b, kindOf(kind != collDictUpper), kind == collDictUpper)
}

// compareKind is compareCS for two values that are texts a COLLATE orders as kind, where there is one.
func compareKind(a, b any, kind collKind, national bool) (int, bool) {
	if kind != collNone {
		as, aok := a.(string)
		bs, bok := b.(string)
		if aok && bok {
			return textCompare(as, bs, kind), true
		}
	}
	return compareCS(a, b, false, national)
}

// collatedOrder is the order the COLLATE operands of the statement name for the column called col ("" for an operand that is no column): that of the operands that are it where there are any, else that of all of them; collNone where none orders or the ones that count disagree.
func (e *Env) collatedOrder(col string) collKind {
	if e == nil {
		return collNone
	}
	var by, all collKind
	byBad, allBad := false, false
	for _, ve := range e.collated {
		k := collationOrder(ve.Collate)
		if k == collNone {
			continue
		}
		allBad = allBad || all != collNone && all != k
		all = k
		if ve.Col != col {
			continue
		}
		byBad = byBad || by != collNone && by != k
		by = k
	}
	switch {
	case by != collNone && !byBad:
		return by
	case by != collNone || allBad:
		return collNone
	}
	return all
}

// orderKind is the order an ORDER BY term asks: that of the COLLATE written on the term (the column or the expression it is), else that of the COLLATE the select item it names (a position or an alias) was written with, else that of the COLLATE operands of the statement that name its column.
func (e *Env) orderKind(o tds.OrderItem) collKind {
	label := o.Collate
	if label == "" && o.Expr != nil {
		label = collate.Of(o.Expr)
	}
	switch {
	case label != "":
		return settledIf(collationOrder(label), e, o)
	case !o.CaseSensitive:
		return e.kindOfCol(o.Column)
	}
	if k := e.kindOfCol(o.Column); k != collNone {
		return k
	}
	return settledIf(e.collatedOrder(o.Column), e, o)
}

// settledIf is k, read for the type of the term o where a SQL_ collation asks it.
func settledIf(k collKind, e *Env, o tds.OrderItem) collKind {
	if k != collDictSQL {
		return k
	}
	return settled(k, e.orderNational(o))
}

// predicateKind is the order a comparison over a _CS_ or _BIN collation asks of its two texts; a text beside a national one is read as one.
func (e *Env) predicateKind(p *tds.Predicate) collKind {
	if !p.CaseSensitive {
		return collNone
	}
	left, right := sideExpr(p.LeftExpr, p.Column), rightExpr(p)
	k := collationOrder(p.Collate)
	if k == collNone {
		k = collationOrder(left.Collate)
	}
	if k == collNone && right != nil {
		k = collationOrder(right.Collate)
	}
	if k == collNone {
		k = e.collatedOrder(p.Column)
	}
	if k != collDictSQL {
		return k
	}
	return settled(k, isNationalType(e.collatedType(left)) || right != nil && isNationalType(e.collatedType(right)))
}

// windowsCI is whether a COLLATE name is a Windows collation that ignores case (Latin1_General_CI_AS), which orders the characters of a LIKE range by the Windows rules; a SQL_ one orders a varchar as the default collation does.
func windowsCI(name string) bool {
	return name != "" && !fold.CaseSensitive(name) && !strings.HasPrefix(strings.ToUpper(name), "SQL_") && !strings.EqualFold(name, "database_default") && !strings.EqualFold(name, "catalog_default")
}

// orderedTruth is the truth of `v op rhs` for two texts a COLLATE orders; false in the second result where they are no two texts or no COLLATE orders them.
func (e *Env) orderedTruth(p *tds.Predicate, op tds.Op, v, rhs any) (truth, bool) {
	a, ok := v.(string)
	b, ok2 := rhs.(string)
	if !ok || !ok2 {
		return truthTrue, false
	}
	kind := e.predicateKind(p)
	if kind == collNone {
		return truthTrue, false
	}
	return truthOf(satisfies(op, textCompare(a, b, kind))), true
}

// orderNational is whether an ORDER BY term sorts an nvarchar, which the Windows rules order.
func (e *Env) orderNational(o tds.OrderItem) bool {
	if e == nil {
		return false
	}
	if o.Expr != nil {
		return isNationalType(e.typeOf(o.Expr))
	}
	if e.colType == nil {
		return false
	}
	t, ok := e.colType(o.Column)
	return ok && isNationalType(t)
}

// predNational is whether a comparison is made as nvarchar texts: either side is an nvarchar (a text beside one is read as one).
func (e *Env) predNational(p *tds.Predicate) bool {
	if e == nil {
		return false
	}
	return isNationalType(e.predType(p.LeftExpr, p.Column)) || isNationalType(rightTypeOf(e, p))
}

// nationalOperand is whether an operand, an expression or a column, is an nvarchar.
func nationalOperand(e *Env, ve *tds.ValueExpr, col string) bool {
	return e != nil && isNationalType(e.predType(ve, col))
}

// NationalCols is for each column whether it is an nvarchar; nil where none is.
func NationalCols(cols []catalog.Column) []bool { return nationalCols(cols) }

func nationalCols(cols []catalog.Column) []bool {
	var out []bool
	for i, c := range cols {
		if isNationalType(c.Type) {
			if out == nil {
				out = make([]bool, len(cols))
			}
			out[i] = true
		}
	}
	return out
}
