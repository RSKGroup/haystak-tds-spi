// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"math"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A variable of a whole-number type is written CAST((5) AS int), the type it was declared with; where a plain literal is read, or a filter on it is pushed to a store, that cast is the literal.

var wholeTypes = map[string]struct {
	typ      types.Type
	min, max int64
}{
	"TINYINT":  {types.Type{Kind: types.Int8}, 0, math.MaxUint8},
	"SMALLINT": {types.Type{Kind: types.Int16}, math.MinInt16, math.MaxInt16},
	"INT":      {types.Type{Kind: types.Int32}, math.MinInt32, math.MaxInt32},
	"BIGINT":   {types.Type{Kind: types.Int64}, math.MinInt64, math.MaxInt64},
}

// wholeVariable is the whole-number literal that the cast at the current token writes, holding the type it is cast to, and the count of tokens the cast takes; nil where the tokens are any other text, a number that does not fit its type included, which is the error the cast raises.
func (p *parser) wholeVariable() (*tds.ValueExpr, int) {
	if !p.peek().isWord("CAST") || p.peekN(1).kind != tLParen || p.peekN(2).kind != tLParen {
		return nil, 0
	}
	at, neg := 3, false
	if t := p.peekN(at); t.kind == tOp && t.text == "-" {
		at, neg = at+1, true
	}
	num := p.peekN(at)
	if num.kind != tNumber {
		return nil, 0
	}
	n, err := strconv.ParseInt(num.text, 10, 64)
	if err != nil {
		return nil, 0
	}
	if neg {
		n = -n
	}
	typ := p.peekN(at + 3)
	if p.peekN(at+1).kind != tRParen || !p.peekN(at+2).isWord("AS") || typ.kind != tIdent && typ.kind != tKeyword || p.peekN(at+4).kind != tRParen {
		return nil, 0
	}
	w, ok := wholeTypes[strings.ToUpper(typ.text)]
	if !ok || n < w.min || n > w.max {
		return nil, 0
	}
	t := w.typ
	return &tds.ValueExpr{Kind: tds.ValLit, Lit: n, LitType: &t}, at + 5
}
