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

// controlEvents is what the probe that wrote the grid reads of a batch: the first row of each set of rows with the AFF n of its DONE, the AFF n of a write, each message in its place.
func controlEvents(sess *engine.Session, sql string) string {
	res, _, err := sess.ExecBatch(context.Background(), sql)
	var ev []string
	for _, r := range res {
		switch {
		case r.Info != nil:
			ev = append(ev, fmt.Sprintf("INFO %d c%d s%d %s", r.Info.Number, r.Info.Class, r.Info.State, r.Info.Message))
		case r.Err != nil:
			ev = append(ev, "ERR "+r.Err.Error())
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
		ev = append(ev, "ERR "+err.Error())
	}
	return strings.Join(ev, " | ")
}

// A compound assignment (SET @i += 1), a number with an exponent (1.5e+3) and a query with a set operator (UNION, EXCEPT, INTERSECT) read in a batch with control flow as SQL Server reads them (F15, F16, F17).
func TestAControlFlowBatchReadsACompoundSetAnExponentAndASetOperator(t *testing.T) {
	for _, c := range controlGrid {
		sess := engine.NewSession(inmem.New(), "")
		for i, st := range c.steps {
			if got := controlEvents(sess, st.sql); got != st.want {
				t.Errorf("%s step %d: %s\n got %s\nwant %s", c.name, i+1, st.sql, got, st.want)
			}
		}
	}
}
