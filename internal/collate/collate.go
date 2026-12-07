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
