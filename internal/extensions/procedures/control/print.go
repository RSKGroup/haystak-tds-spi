// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"context"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// messageRunner is a runner that makes the place a message takes among the result sets, and leaves @@ERROR and @@ROWCOUNT as the statement that sent it does.
type messageRunner interface {
	Message(ctx context.Context, m routines.Message) tds.Rows
}

// message adds a message to the result sets of the batch; a runner that has none for it drops it.
func (st *state) message(ctx context.Context, run routines.Runner, m routines.Message) {
	if r, ok := run.(messageRunner); ok {
		st.results = append(st.results, r.Message(ctx, m))
	}
}

// printText is the text a PRINT sends for its expression: a string as it is, a number, a float or a date as the conversion to a string gives it, a binary value in hex, NULL as a space; no more than 8000 characters, 4000 of a national string.
func printText(ctx context.Context, run routines.Runner, expr string, sc *scope) (string, error) {
	s, err := printValue(ctx, run, expr, sc)
	if err != nil {
		return "", err
	}
	return blankIfEmpty(s), nil
}

func printValue(ctx context.Context, run routines.Runner, expr string, sc *scope) (string, error) {
	e, typ := typedExpr(expr, sc)
	rows, err := run.Exec(ctx, "SELECT ("+e+")")
	if err != nil || rows == nil {
		return "", err
	}
	defer rows.Close()
	cols := rows.Columns()
	if !rows.Next() {
		return "", rows.Err()
	}
	vals, err := rows.Values()
	if err != nil || len(vals) == 0 || vals[0] == nil {
		return "", err
	}
	switch x := vals[0].(type) {
	case string:
		limit := 8000
		if strings.HasPrefix(strings.ToLower(cols[0].Type.Name), "n") || strings.HasPrefix(typ, "n") {
			limit = 4000
		}
		return truncRunes(x, limit), nil
	case []byte:
		return "0x" + strings.ToUpper(hex.EncodeToString(x)), nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case int32:
		return strconv.FormatInt(int64(x), 10), nil
	case int:
		return strconv.Itoa(x), nil
	case bool:
		if x {
			return "1", nil
		}
		return "0", nil
	}
	conv, err := run.Exec(ctx, "SELECT CAST(("+e+") AS varchar(8000))")
	if err != nil || conv == nil {
		return "", err
	}
	defer conv.Close()
	if conv.Next() {
		if vs, err := conv.Values(); err == nil && len(vs) > 0 {
			s, _ := vs[0].(string)
			return s, nil
		}
	}
	return "", nil
}

// typedExpr is the expression of a PRINT with its variable as the type it was declared with, where it is the whole expression (the control batch keeps a variable as the literal of its value); typ is that type, lower case.
func typedExpr(expr string, sc *scope) (e, typ string) {
	e = strings.TrimSpace(expr)
	if loneVariable(e) {
		key := strings.ToLower(e[1:])
		if t, ok := sc.types[key]; ok {
			if lit, ok := sc.vars[key]; ok {
				return "CAST(" + lit + " AS " + t + ")", strings.ToLower(t)
			}
		}
	}
	return subst(expr, sc), ""
}
