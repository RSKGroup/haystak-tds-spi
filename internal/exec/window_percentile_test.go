// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"reflect"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A percentile call with no fraction, a text fraction and a window run with no Env are read as SQL Server reads them and never stop with a panic.
func TestAPercentileFractionIsReadWithoutAnArgumentOrAnEnv(t *testing.T) {
	idx := map[string]int{"x": 0}
	rows := [][]any{{int64(10)}, {int64(20)}, {int64(5)}, {int64(15)}}
	spec := func(args ...*tds.ValueExpr) *tds.WindowSpec {
		return &tds.WindowSpec{Func: "PERCENTILE_CONT", Args: args, WithinGroup: []tds.OrderItem{{Column: "x"}}}
	}
	lit := func(v any) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: v} }
	for _, c := range []struct {
		name string
		w    *tds.WindowSpec
		env  *Env
		want any
	}{
		{"no fraction", spec(), nil, nil},
		{"a text fraction", spec(lit("0.5")), nil, 12.5},
		{"a text fraction beside an Env", spec(lit("0.5")), &Env{}, 12.5},
		{"a whole fraction", spec(lit(int64(1))), nil, float64(20)},
		{"an ISNULL fraction", spec(&tds.ValueExpr{Kind: tds.ValFunc, Func: "ISNULL", Args: []*tds.ValueExpr{lit(nil), lit(0.5)}}), nil, 12.5},
		{"a CASE fraction", spec(&tds.ValueExpr{Kind: tds.ValCase, Else: lit(0.5)}), nil, 12.5},
		{"a NULL fraction", spec(lit(nil)), nil, nil},
		{"a fraction past one", spec(lit(1.0000001)), nil, nil},
		{"a negative fraction", spec(lit(-0.1)), nil, nil},
	} {
		got, err := computeWindow(c.w, idx, rows, c.env)
		if c.want == nil {
			var num interface{ SQLNumber() int }
			if err == nil || !errors.As(err, &num) || num.SQLNumber() != 8727 {
				t.Errorf("%s: %v, want Msg 8727", c.name, err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, []any{c.want, c.want, c.want, c.want}) {
			t.Errorf("%s: got %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}
