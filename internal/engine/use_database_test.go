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
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// listed is a backend that lists its databases, as the gateway's does.
type listed struct {
	*inmem.Backend
	names []string
}

func (b listed) Databases(context.Context) ([]string, error) { return b.names, nil }

func (b listed) DescribeDatabase(ctx context.Context, _ string) (catalog.Schema, error) {
	return b.Describe(ctx)
}

// probeEvents is what the probe that wrote a grid reads of a batch: the first row of each set of rows with the AFF n of its DONE, the AFF n of a write, each message and each error with its number, state and class.
func probeEvents(sess *engine.Session, sql string) string {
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
			n, first := 0, ""
			for r.Rows.Next() {
				v, verr := r.Rows.Values()
				if verr != nil {
					break
				}
				if n == 0 {
					first = strings.TrimSuffix(rowText([][]any{v}), " / ")
				}
				n++
			}
			_ = r.Rows.Close()
			ev = append(ev, "ROWS["+first+"]")
			if !r.NoCount {
				ev = append(ev, fmt.Sprintf("AFF %d", n))
			}
		case r.Tx != nil:
		case r.Affected >= 0:
			ev = append(ev, fmt.Sprintf("AFF %d", r.Affected))
		}
	}
	if err != nil {
		ev = append(ev, text(err))
	}
	return strings.Join(ev, " | ")
}

// A USE of a database that is not there is Msg 911 when SQL Server reads the batch: nothing of the batch runs (whatever the batch does, in an IF, a WHILE, a TRY or the text of an EXEC), a TRY of the same batch does not catch it, and it rolls back the open transaction; the database stays the one it was (F6).
func TestAUseOfADatabaseThatIsNotThereEndsTheBatchAndRollsBack(t *testing.T) {
	for _, names := range [][]string{{"t408db", "other"}, {"other"}} { // the database of the login is there to enter whether the backend lists it or not
		for _, c := range useGrid {
			sess := engine.NewSession(listed{inmem.New(), names}, "t408db")
			for i, st := range c.steps {
				if got := probeEvents(sess, st.sql); got != st.want {
					t.Errorf("%s (%d listed) step %d: %s\n got %s\nwant %s", c.name, len(names), i+1, st.sql, got, st.want)
				}
			}
		}
	}
}

// The text of a procedure that is being made is not read for its USE: SQL Server refuses such a procedure with Msg 154 (D408T-09), and the gateway makes it as it did, whatever database the USE names.
func TestTheTextOfAProcedureBeingMadeIsNotReadForItsUse(t *testing.T) {
	sess := engine.NewSession(listed{inmem.New(), []string{"t408db"}}, "t408db")
	if _, _, err := sess.ExecBatch(context.Background(), "CREATE PROCEDURE dbo.t8u AS USE nosuchdb; SELECT 1 AS a"); err != nil {
		t.Errorf("CREATE PROCEDURE: %v", err)
	}
}
