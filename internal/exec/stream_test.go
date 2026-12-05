// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// An error that the read of the rows one at a time does not meet again is the error that was raised, not an answer without it.
func TestAnErrorThatTheRowByRowReadDoesNotMeetIsKept(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int32}}}
	data := [][]any{{int64(1)}, {int64(2)}, {int64(3)}}
	calls := 0
	boom := errors.New("a sub-select failed")
	env := &Env{Stream: true, Sub: func([]any, map[string]int, []catalog.Column, *tds.Query) ([][]any, error) {
		calls++
		if calls == 3 {
			return nil, boom
		}
		return [][]any{{int64(7)}}, nil
	}}
	q := &tds.Query{Select: []tds.SelectItem{{Column: "id"}, {Expr: &tds.ValueExpr{Kind: tds.ValSubquery, Sub: &tds.Query{Table: "x"}}}}}
	rs, err := ApplyWith(cols, data, q, env)
	if !errors.Is(err, boom) {
		t.Fatalf("got rows %v error %v, want the error that was raised", rs, err)
	}
}
