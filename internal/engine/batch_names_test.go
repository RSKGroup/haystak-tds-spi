// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
)

type nameGridStep struct{ sql, want string }

type nameGridCase struct {
	name  string
	steps []nameGridStep
}

// nameGridEvents is what a driver reads of a batch: each set of rows and each error with the number, state and class it goes out under, in the order the batch sends them.
func nameGridEvents(sess *engine.Session, sql string) string {
	res, _, err := sess.ExecBatch(context.Background(), sql)
	var ev []string
	text := func(err error) string {
		var num interface{ SQLNumber() int }
		n := 0
		if errors.As(err, &num) {
			n = num.SQLNumber()
		}
		class, state := sqlerr.ClassState(err, n, err.Error())
		return fmt.Sprintf("ERR %d s%d c%d %s", n, state, class, err.Error())
	}
	for _, r := range res {
		switch {
		case r.Info != nil:
			ev = append(ev, fmt.Sprintf("INFO %d c%d s%d %s", r.Info.Number, r.Info.Class, r.Info.State, r.Info.Message))
		case r.Err != nil:
			ev = append(ev, text(r.Err))
		case r.Rows != nil:
			var rows []string
			for r.Rows.Next() {
				v, verr := r.Rows.Values()
				if verr != nil {
					ev = append(ev, text(verr))
					break
				}
				rows = append(rows, strings.TrimSuffix(rowText([][]any{v}), " / "))
			}
			_ = r.Rows.Close()
			if rows != nil {
				ev = append(ev, "ROWS["+strings.Join(rows, ";")+"]")
			}
		}
	}
	if err != nil {
		ev = append(ev, text(err))
	}
	return strings.Join(ev, " | ")
}

// A batch that makes a # table twice (Msg 2714 state 1), declares a variable twice (Msg 134) or drops, truncates or indexes a table variable as a table (Msg 102) is refused as SQL Server reads it, before its first statement runs, and its transaction stays open; a name found taken as the batch runs is Msg 2714 state 6 and ends the transaction (1555, 1556).
func TestABatchIsRefusedBeforeItRunsForANameItMakesTwice(t *testing.T) {
	for _, c := range nameGrid {
		sess := engine.NewSession(inmem.New(), "")
		for i, st := range c.steps {
			if got := nameGridEvents(sess, st.sql); got != st.want {
				t.Errorf("%s step %d: %s\n got %s\nwant %s", c.name, i+1, st.sql, got, st.want)
			}
		}
	}
}
