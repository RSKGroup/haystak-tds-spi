// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A batch is bound to the # tables that are there when SQL Server reads it: a column of one that it has not is Msg 207 before the batch runs a statement, even where the batch drops the table and makes it again with that column, and the statements before the one that fails change nothing (1557).
func TestABatchIsBoundToTheTablesThatAreThereWhenItIsRead(t *testing.T) {
	for _, c := range bindGrid {
		sess := engine.NewSession(inmem.New(), "")
		for i, st := range c.steps {
			if got := nameGridEvents(sess, st.sql); got != st.want {
				t.Errorf("%s step %d: %s\n got %s\nwant %s", c.name, i+1, st.sql, got, st.want)
			}
		}
	}
}

// A batch that is bound reads no row of a table that is in the database: the queries are described, and the batch fails before any of them runs (1557).
func TestBindingReadsNoRowOfATableInTheDatabase(t *testing.T) {
	read := 0
	s := engine.NewSession(&rowTally{inmem.New(), &read}, "master")
	batchSets(t, s, "CREATE TABLE #c (a int)")
	if got := nameGridEvents(s, "SELECT u.id FROM users u JOIN #c c ON c.a = u.id; SELECT x FROM #c"); got != "ERR 207 s1 c16 Invalid column name 'x'." {
		t.Errorf("got %s", got)
	}
	if read != 0 {
		t.Errorf("binding the batch read %d rows", read)
	}
}
