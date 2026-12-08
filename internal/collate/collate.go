// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package collate reads the collation an expression carries from a COLLATE written in it.
package collate

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// carries are the functions whose text result takes the collation of the text they were given.
var carries = map[string]bool{
	"LEFT": true, "RIGHT": true, "SUBSTRING": true, "LTRIM": true, "RTRIM": true, "TRIM": true,
	"REPLACE": true, "REVERSE": true, "STUFF": true, "REPLICATE": true, "TRANSLATE": true,
	"CONCAT": true, "CONCAT_WS": true, "ISNULL": true, "COALESCE": true, "NULLIF": true,
	"CHOOSE": true, "UPPER": true, "LOWER": true, "MIN": true, "MAX": true,
}

// Of is the name of the collation an explicit COLLATE gives the text ve answers, or "" where there is none.
func Of(ve *tds.ValueExpr) string {
	if ve == nil {
		return ""
	}
	if ve.Collate != "" {
		return ve.Collate
	}
	switch ve.Kind {
	case tds.ValBinary:
		return first(ve.Left, ve.Right)
	case tds.ValCast:
		return Of(ve.Left)
	case tds.ValFunc:
		if carries[strings.ToUpper(ve.Func)] {
			return first(ve.Args...)
		}
	case tds.ValCase:
		for _, w := range ve.Whens {
			if c := Of(w.Result); c != "" {
				return c
			}
		}
		return Of(ve.Else)
	}
	return ""
}

func first(list ...*tds.ValueExpr) string {
	for _, ve := range list {
		if c := Of(ve); c != "" {
			return c
		}
	}
	return ""
}

// OfOperand is the COLLATE an operand carries as a comparison reads it: one written on it or on a text it passes through, or on the first column of a scalar subquery; a number carries none.
func OfOperand(ve *tds.ValueExpr) string {
	if ve == nil {
		return ""
	}
	if ve.Kind == tds.ValLit {
		if _, text := ve.Lit.(string); !text {
			return ""
		}
	}
	if c := Of(ve); c != "" {
		return c
	}
	if ve.Kind == tds.ValSubquery {
		return OfQuery(ve.Sub)
	}
	return ""
}

// OfQuery is the COLLATE the first column of a subquery carries: that of the first SELECT of its set operation that has one.
func OfQuery(q *tds.Query) string {
	for ; q != nil; q = q.Union {
		if len(q.Select) == 0 {
			continue // a * stands for columns the parser does not list
		}
		if c := OfItem(q.Select[0]); c != "" {
			return c
		}
	}
	return ""
}

// OfItem is the COLLATE a select item carries: one written on its expression, or on the column a MIN or MAX reads.
func OfItem(it tds.SelectItem) string {
	if c := Of(it.Expr); c != "" {
		return c
	}
	if it.Agg == tds.AggMin || it.Agg == tds.AggMax {
		return Of(it.ArgExpr)
	}
	return ""
}
