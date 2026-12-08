// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// databases lets the CREATE DATABASE and DROP DATABASE of a case run on the backend of the case.
type databases struct{ *inmem.Backend }

func (databases) CreateDatabase(context.Context, string) error { return nil }
func (databases) DropDatabase(context.Context, string) error   { return nil }

// countEvents is what a driver reads of a batch with the counts of rows: each set of rows with the AFF n of its DONE (none under SET NOCOUNT ON), the AFF n of a statement that wrote, and each message and error in its place.
func countEvents(sess *engine.Session, sql string) string {
	res, _, err := sess.ExecBatch(context.Background(), sql)
	var ev []string
	for _, r := range res {
		switch {
		case r.Info != nil || r.Err != nil:
			ev = append(ev, "UNEXPECTED")
		case r.Rows != nil:
			var rows []string
			for r.Rows.Next() {
				v, verr := r.Rows.Values()
				if verr != nil {
					break
				}
				rows = append(rows, strings.TrimSuffix(rowText([][]any{v}), " / "))
			}
			_ = r.Rows.Close()
			ev = append(ev, "ROWS["+strings.Join(rows, ";")+"]")
			if !r.NoCount {
				ev = append(ev, fmt.Sprintf("AFF %d", len(rows)))
			}
		case r.Tx != nil:
		case r.Affected >= 0:
			ev = append(ev, fmt.Sprintf("AFF %d", r.Affected))
		}
	}
	if err != nil {
		ev = append(ev, "ERR "+err.Error())
	}
	return strings.Join(ev, " | ")
}

// A statement that makes or drops a table, a view or a procedure sends no count and leaves @@ROWCOUNT 0; a DECLARE of a table variable leaves it as it was; SET NOCOUNT ON takes the count from the sets of rows too (F19, F22).
func TestADoneCountIsSentWhereSQLServerSendsOne(t *testing.T) {
	for _, c := range doneGrid {
		sess := engine.NewSession(databases{inmem.New()}, "")
		for i, st := range c.steps {
			if got := countEvents(sess, st.sql); got != st.want {
				t.Errorf("%s step %d: %s\n got %s\nwant %s", c.name, i+1, st.sql, got, st.want)
			}
		}
	}
}
