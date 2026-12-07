// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// sqlError is an error that carries the number SQL Server gives it.
type sqlError struct {
	number int
	msg    string
}

func (e *sqlError) Error() string  { return e.msg }
func (e *sqlError) SQLNumber() int { return e.number }

// stateError is an error SQL Server sends under a state its message does not give (the type a value came from, for one).
type stateError struct {
	error
	state uint8
}

func (e *stateError) Unwrap() error   { return e.error }
func (e *stateError) SQLState() uint8 { return e.state }

func withState(err error, state uint8) error { return &stateError{err, state} }

// errGUID is SQL Server's error 8169 for a text no uniqueidentifier reads.
var errGUID error = &sqlError{8169, "Conversion failed when converting from a character string to uniqueidentifier."}

// readGUID is SQL Server's conversion of a text to a uniqueidentifier: 8-4-4-4-12 hex digits, in braces or not (both or neither), the characters after the 36 (or the closing brace) ignored; the result is the upper-case text.
func readGUID(s string) (string, bool) {
	body := s
	braced := strings.HasPrefix(body, "{")
	if braced {
		body = body[1:]
	}
	if len(body) < 36 {
		return "", false
	}
	for i := 0; i < 36; i++ {
		c := body[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", false
			}
		default:
			if !isHexDigit(c) {
				return "", false
			}
		}
	}
	if braced && (len(body) < 37 || body[36] != '}') {
		return "", false
	}
	return strings.ToUpper(body[:36]), true
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// guidOrderKey is the text a uniqueidentifier orders by: SQL Server compares the bytes as they lie in memory, the last group first, then the fourth, then the third and the second with their bytes swapped, then the first with its bytes reversed.
func guidOrderKey(g string) string {
	p := strings.Split(strings.ToUpper(g), "-")
	if len(p) != 5 {
		return g
	}
	return p[4] + "-" + p[3] + "-" + p[2][2:] + p[2][:2] + "-" + p[1][2:] + p[1][:2] + "-" + p[0][6:] + p[0][4:6] + p[0][2:4] + p[0][:2]
}

// uuidOperandOf says an operand names a uniqueidentifier: a column of that kind, or a cast to it.
func uuidOperandOf(env *Env, ve *tds.ValueExpr, col string) bool {
	if ve != nil {
		switch ve.Kind {
		case tds.ValCol:
			col = ve.Col
		case tds.ValCast:
			return strings.EqualFold(ve.Cast, "UNIQUEIDENTIFIER")
		default:
			return false
		}
	}
	if env == nil || env.colType == nil || col == "" {
		return false
	}
	t, ok := env.colType(col)
	return ok && t.Kind == types.UUID
}

// guidOperand reads the other side of a comparison with a uniqueidentifier as SQL Server does: a text is converted (error 8169 when it is none), NULL stays NULL.
func guidOperand(v any, partner string) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		if g, ok := readGUID(x); ok {
			return g, nil
		}
		return nil, errGUID
	case []byte:
		return binaryGUID(x), nil
	}
	if partner == "" {
		partner = typeNameOf(v)
	}
	return nil, guidClash(partner)
}

// guidClash is error 206 of a uniqueidentifier compared with a type it does not convert to: SQL Server names a date, a time, a datetime2 and a datetimeoffset first, any other type second.
func guidClash(partner string) error {
	switch partner {
	case "date", "time", "datetime2", "datetimeoffset":
		return &sqlError{206, "Operand type clash: " + partner + " is incompatible with uniqueidentifier"}
	}
	return &sqlError{206, "Operand type clash: uniqueidentifier is incompatible with " + partner}
}

// guidPartnerName is the SQL type of the operand beside a uniqueidentifier in a comparison, from its expression or column; "" where the engine holds only a bare value.
func guidPartnerName(env *Env, p *tds.Predicate, guidLeft bool) string {
	if env == nil || env.plans == nil {
		return ""
	}
	ve, col := p.LeftExpr, p.Column
	if guidLeft {
		ve, col = nil, ""
		switch r := p.Value.(type) {
		case *tds.ValueExpr:
			ve = r
		case tds.ColRef:
			col = r.Name
		}
	}
	if ve == nil && col != "" {
		ve = &tds.ValueExpr{Kind: tds.ValCol, Col: col}
	}
	if ve == nil {
		return ""
	}
	if n, whole := ve.Lit.(int64); whole && ve.Kind == tds.ValLit && ve.Dec == nil && ve.LitType == nil {
		return typeNameOf(n)
	}
	return guidSourceName(ve, env)
}

func typeNameOf(v any) string {
	switch x := v.(type) {
	case int64:
		switch {
		case x >= 0 && x <= 255:
			return "tinyint"
		case x >= -32768 && x <= 32767:
			return "smallint"
		case x >= -2147483648 && x <= 2147483647:
			return "int"
		}
		return "numeric"
	case int:
		return typeNameOf(int64(x))
	case float64, float32:
		return "float"
	case sqlvalue.Decimal:
		return "numeric"
	case bool:
		return "bit"
	}
	return "datetime"
}

// guidTruth compares two operands one of which is a uniqueidentifier: the other is read as one, and the order is SQL Server's.
func guidTruth(op tds.Op, v, rhs any, lGUID, rGUID bool, partner string) (truth, error) {
	var err error
	if !lGUID {
		if v, err = guidOperand(v, partner); err != nil {
			return truthFalse, err
		}
	} else if s, ok := v.(string); ok {
		if g, ok := readGUID(s); ok {
			v = g
		}
	}
	if !rGUID {
		if rhs, err = guidOperand(rhs, partner); err != nil {
			return truthFalse, err
		}
	} else if s, ok := rhs.(string); ok {
		if g, ok := readGUID(s); ok {
			rhs = g
		}
	}
	if v == nil || rhs == nil {
		return truthUnknown, nil
	}
	a, b := toStr(v), toStr(rhs)
	if op != tds.OpEq && op != tds.OpNe {
		a, b = guidOrderKey(a), guidOrderKey(b)
	}
	return truthOf(satisfies(op, strings.Compare(a, b))), nil
}

// guidIn is IN over a uniqueidentifier: every member is converted first, so one that is no GUID stops the statement.
func guidIn(v any, list []any) (truth, error) {
	conv := make([]any, len(list))
	for i, item := range list {
		g, err := guidOperand(item, "")
		if err != nil {
			return truthFalse, err
		}
		conv[i] = g
	}
	if s, ok := v.(string); ok {
		if g, ok := readGUID(s); ok {
			v = g
		}
	}
	return inTruth(v, conv, false, nil), nil
}
