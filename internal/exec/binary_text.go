// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"slices"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A binary beside an nvarchar in a comparison is read as the nvarchar it converts to, its bytes as UTF-16 text two a character, so 0x4100 = N'A' is true and 0x4100 > N'A' false; beside a varchar it is read a byte a character (cmpBinary).

// utf16Text is the text of the UTF-16 little-endian code units a binary holds, an odd last byte read with a zero byte after it and a zero unit left out as SQL Server's collations ignore it.
func utf16Text(b []byte) string {
	units := make([]uint16, 0, (len(b)+1)/2)
	for i := 0; i < len(b); i += 2 {
		unit := uint16(b[i])
		if i+1 < len(b) {
			unit |= uint16(b[i+1]) << 8
		}
		if unit != 0 {
			units = append(units, unit)
		}
	}
	return string(utf16.Decode(units))
}

// binaryNationalValues reads the binary of two compared values as text where the other is a text of an nvarchar type; any other pair is returned as it was.
func binaryNationalValues(l, r any, lNational, rNational bool) (any, any) {
	if b, isBin := l.([]byte); isBin && rNational {
		if s, isText := r.(string); isText {
			return utf16Text(b), s
		}
	}
	if b, isBin := r.([]byte); isBin && lNational {
		if s, isText := l.(string); isText {
			return s, utf16Text(b)
		}
	}
	return l, r
}

// binaryNationalOperands is binaryNationalValues for the two sides of a predicate, the right side read by the type of its expression.
func binaryNationalOperands(env *Env, p *tds.Predicate, l, r any) (any, any) {
	rNational := false
	switch x := p.Value.(type) {
	case *tds.ValueExpr:
		rNational = isNationalType(env.typeOf(x))
	case tds.ColRef:
		rNational = isNationalType(env.predType(nil, x.Name))
	}
	return binaryNationalValues(l, r, isNationalType(env.predType(p.LeftExpr, p.Column)), rNational)
}

// listNational says member i of an IN list was written N'...'.
func listNational(p *tds.Predicate, i int) bool {
	return i < len(p.ValueNational) && p.ValueNational[i]
}

// binaryNationalIn is v IN list where a binary is beside an nvarchar, each member a comparison of its own as SQL Server reads it; ok is false where the list has no such pair, which the plain IN answers.
func binaryNationalIn(env *Env, p *tds.Predicate, v any, list []any) (truth, bool) {
	lNational := isNationalType(env.predType(p.LeftExpr, p.Column))
	_, vBinary := v.([]byte)
	marked := vBinary && len(p.ValueNational) > 0
	binaryMember := lNational && slices.ContainsFunc(list, func(m any) bool { _, b := m.([]byte); return b })
	if !marked && !binaryMember {
		return truthFalse, false
	}
	out := truthFalse
	for i, item := range list {
		l, r := binaryNationalValues(v, item, lNational, listNational(p, i))
		switch cmpTruth(tds.OpEq, l, r, p.CaseSensitive) {
		case truthTrue:
			return truthTrue, true
		case truthUnknown:
			out = truthUnknown
		}
	}
	return out, true
}
