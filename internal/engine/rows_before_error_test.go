// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func sentBeforeTheError(t *testing.T, b tds.Backend, sql string) (rows, errText string, results int) {
	t.Helper()
	return answerOf(t, b, sql, true)
}

func answerOf(t *testing.T, b tds.Backend, sql string, stream bool) (rows, errText string, results int) {
	t.Helper()
	sess := engine.NewSession(b, "")
	if stream {
		sess.StreamRows()
	}
	res, _, err := sess.ExecBatch(context.Background(), sql)
	if err != nil {
		return "<alone>", sqlErrorText(err), len(res)
	}
	last := res[len(res)-1]
	var out [][]any
	for last.Rows.Next() {
		v, verr := last.Rows.Values()
		if verr != nil {
			return rowText(out), sqlErrorText(verr), len(res)
		}
		out = append(out, v)
	}
	defer last.Rows.Close()
	if e := last.Rows.Err(); e != nil {
		return rowText(out), sqlErrorText(e), len(res)
	}
	return rowText(out), "", len(res)
}

// A SELECT that fails on its fifth row sends the four before it, and then the error, as SQL Server does: it computes the select list and the WHERE of each row as it sends it; a statement that has to read every row first (DISTINCT, a sort on a computed term, a sort after a WHERE that fails) answers the error alone. Each answer is SQL Server 2022's for the same statement over the same five rows.
func TestARowThatFailsIsTheErrorAfterTheRowsBeforeIt(t *testing.T) {
	b := declaredNumberBackend(t)
	const div = "8134 Divide by zero error encountered."
	cases := []struct{ sql, rows, err string }{
		{"SELECT 10/(id-3) FROM tvar", "-5 ; -10", div},
		{"SELECT id, 10/(id-3) FROM tvar", "1|-5 ; 2|-10", div},
		{"SELECT 10/(id-3), 10/(id-2) FROM tvar", "-5|-10", div},
		{"SELECT 10/(id-2), 10/(id-3) FROM tvar", "-10|-5", div},
		{"SELECT id, CASE WHEN id < 4 THEN 1 ELSE 10/(id-5) END FROM tvar", "1|1 ; 2|1 ; 3|1 ; 4|-10", div},
		{"SELECT id, (SELECT 10/(id-3)) FROM tvar", "1|-5 ; 2|-10", div},
		{"SELECT 10/(id-3) FROM tvar ORDER BY id", "-5 ; -10", div},
		{"SELECT id AS id, 10/(id-3) FROM tvar ORDER BY id", "1|-5 ; 2|-10", div},
		{"SELECT id, 10/(id-3) FROM tvar ORDER BY id DESC", "5|5 ; 4|10", div},
		{"SELECT 10/(id-3) AS x FROM tvar ORDER BY id", "-5 ; -10", div},
		{"SELECT id AS k, 10/(id-3) FROM tvar ORDER BY k DESC", "5|5 ; 4|10", div},
		{"SELECT id FROM tvar WHERE 10/(id-3) < 0", "1 ; 2", div},
		{"SELECT id FROM tvar WHERE 10/(id-3) > 0", "", div},
		{"SELECT a.id, 10/(a.id-3) FROM tvar a INNER JOIN tvar b ON a.id = b.id", "1|-5 ; 2|-10", div},
		{"SELECT TOP (1+1) 10/(id-3) FROM tvar", "-5 ; -10", ""},
		{"DECLARE @n int = 2; SELECT TOP (@n) 10/(id-3) FROM tvar", "-5 ; -10", ""},
		{"DECLARE @n int = 4; SELECT TOP (@n) 10/(id-3) FROM tvar", "-5 ; -10", div},
		{"DECLARE @n int = 4; SELECT TOP (@n) id FROM tvar WHERE 10/(id-3) < 0", "1 ; 2", div},
		{"DECLARE @k int = 3; SELECT 10/(id-@k) FROM tvar", "-5 ; -10", div},
		{"DECLARE @k int = 3; SELECT id FROM tvar WHERE id = @k OR 10/(id-@k) < 0", "1 ; 2 ; 3", ""},
		{"SELECT TOP 40 PERCENT 10/(id-3) FROM tvar", "-5 ; -10", ""},
		{"SELECT TOP 80 PERCENT 10/(id-3) FROM tvar", "-5 ; -10", div},
		{"SELECT TOP 50 PERCENT id FROM tvar WHERE 10/(id-3) < 0", "", div},
		{"SELECT TOP 40 PERCENT id, 10/(id-3) FROM tvar ORDER BY id DESC", "5|5 ; 4|10", ""},
		{"SELECT TOP 80 PERCENT id, 10/(id-3) FROM tvar ORDER BY id DESC", "5|5 ; 4|10", div},
		{"SELECT TOP 100 PERCENT id, 10/(id-3) FROM tvar ORDER BY id", "1|-5 ; 2|-10", div},
		{"SELECT TOP 20 PERCENT id, 10/(id-1) FROM tvar ORDER BY id", "", div},
		{"SELECT id, 10/(id-3) FROM tvar ORDER BY 1 DESC", "5|5 ; 4|10", div},
		{"SELECT id AS k, 10/(id-3) FROM tvar ORDER BY 1 DESC", "5|5 ; 4|10", div},
		{"SELECT id, SUM(10/(id-3)) OVER () FROM tvar", "", div},
		{"SET ROWCOUNT 2; SELECT 10/(id-3) FROM tvar", "-5 ; -10", ""},
		{"SET ROWCOUNT 3; SELECT 10/(id-3) FROM tvar", "-5 ; -10", div},
		{"SET ROWCOUNT 4; SELECT 10/(id-3) FROM tvar", "-5 ; -10", div},
		{"SET ROWCOUNT 2; SELECT id FROM tvar WHERE 10/(id-3) < 0", "1 ; 2", ""},
		{"SET ROWCOUNT 2; SELECT id, 10/(id-3) FROM tvar ORDER BY id DESC", "5|5 ; 4|10", ""},
		{"SET ROWCOUNT 4; SELECT id, 10/(id-3) FROM tvar ORDER BY id DESC", "5|5 ; 4|10", div},
		{"SELECT TOP 5 10/(id-3) FROM tvar", "-5 ; -10", div},
		{"SELECT TOP 3 10/(id-3) FROM tvar", "-5 ; -10", div},
		{"SELECT TOP 2 10/(id-3) FROM tvar", "-5 ; -10", ""},
		{"SELECT TOP 1 id FROM tvar WHERE 10/(id-3) < 0", "1", ""},
		{"SELECT TOP 3 id, 10/(id-3) FROM tvar ORDER BY id DESC", "5|5 ; 4|10", div},
		{"SELECT TOP 2 id, 10/(id-3) FROM tvar ORDER BY id DESC", "5|5 ; 4|10", ""},
		{"SELECT id, 10/(id-3) FROM tvar ORDER BY id OFFSET 1 ROWS", "2|-10", div},
		{"SELECT id, 10/(id-3) FROM tvar ORDER BY id OFFSET 1 ROWS FETCH NEXT 3 ROWS ONLY", "2|-10", div},
		{"SELECT id, 10/(id-3) FROM tvar ORDER BY id OFFSET 0 ROWS FETCH NEXT 2 ROWS ONLY", "1|-5 ; 2|-10", ""},
		{"SELECT id, 10/(id-1) FROM tvar ORDER BY id OFFSET 1 ROWS", "2|10 ; 3|5 ; 4|3 ; 5|2", ""},
		{"SELECT id, 10/(id-1) FROM tvar ORDER BY id OFFSET 1 ROWS FETCH NEXT 2 ROWS ONLY", "2|10 ; 3|5", ""},
		{"SELECT TOP 2 id, 10/(id-1) FROM tvar ORDER BY id", "", div},
		{"SELECT 10/(id-1) FROM tvar", "", div},
		{"SELECT id, 10/0 FROM tvar", "", div},
		{"SELECT 10/(id-3) FROM tvar ORDER BY 1", "", div},
		{"SELECT 10/(id-3) AS id FROM tvar ORDER BY id", "", div},
		{"SELECT 10/(id-3) AS x FROM tvar ORDER BY x", "", div},
		{"SELECT 10/(id-3) FROM tvar ORDER BY 10/(id-3)", "", div},
		{"SELECT id FROM tvar WHERE 10/(id-3) < 0 ORDER BY id", "", div},
		{"SELECT DISTINCT 10/(id-3) FROM tvar", "", div},
		{"SELECT SUM(10/(id-3)) FROM tvar", "", div},
		{"SELECT id, 10/(id-3) FROM tvar GROUP BY id, 10/(id-3)", "", div},
		{"SELECT 10/(id-3) FROM tvar UNION SELECT 1", "", div},
		{"SELECT id, bogus, 10/(id-3) FROM tvar", "", "207 Invalid column name 'bogus'."},
		{"SELECT id FROM tvar WHERE bogus < 0", "", "207 Invalid column name 'bogus'."},
		{"SELECT id, 10/(id-3) FROM tvar ORDER BY bogus", "", "207 Invalid column name 'bogus'."},
		{"SELECT id, 10/(id-3) FROM tvar ORDER BY id, 1", "", "169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."},
		{"SELECT id, 10/(id-3) FROM tvar ORDER BY 3", "", "108 The ORDER BY position number 3 is out of range of the number of items in the select list."},
		{"SELECT id FROM tvar ORDER BY id OFFSET 9 ROWS", "", ""},
		{"SELECT bogus FROM tvar ORDER BY id OFFSET 9 ROWS", "", "207 Invalid column name 'bogus'."},
	}
	for _, c := range cases {
		want := c.rows
		if want == "" && c.err != "" {
			want = "<alone>"
		}
		rows, err, _ := sentBeforeTheError(t, b, c.sql)
		if rows != want || err != c.err {
			t.Errorf("%s\n got rows %q error %q\nwant rows %q error %q", c.sql, rows, err, want, c.err)
		}
	}
}

// The statements after the one that failed are not run, as when the error came alone.
func TestTheStatementsAfterARowThatFailsAreNotRun(t *testing.T) {
	b := declaredNumberBackend(t)
	rows, err, results := sentBeforeTheError(t, b, "SELECT 10/(id-3) FROM tvar; SELECT 7")
	if rows != "-5 ; -10" || err != "8134 Divide by zero error encountered." || results != 1 {
		t.Errorf("got rows %q error %q results %d", rows, err, results)
	}
	rows, err, results = sentBeforeTheError(t, b, "SELECT 7; SELECT 10/(id-3) FROM tvar")
	if rows != "-5 ; -10" || err != "8134 Divide by zero error encountered." || results != 2 {
		t.Errorf("got rows %q error %q results %d", rows, err, results)
	}
}

// A query nested in the statement answers the error alone, as SQL Server does for the sub-select of an IN, which it reads before the first row of the outer one.
func TestARowThatFailsInANestedQueryIsTheErrorAlone(t *testing.T) {
	b := declaredNumberBackend(t)
	rows, err, _ := sentBeforeTheError(t, b, "SELECT id FROM tvar WHERE id IN (SELECT 10/(id-3) FROM tvar)")
	if rows != "<alone>" || err != "8134 Divide by zero error encountered." {
		t.Errorf("got rows %q error %q, want the error alone", rows, err)
	}
}

// A TOP ... WITH TIES holds its last row until it has read the next, so a row that fails among the ties leaves the error alone.
func TestARowThatFailsAmongTheTiesIsTheErrorAlone(t *testing.T) {
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tw", Columns: []catalog.Column{{Name: "k", Type: types.Type{Kind: types.Int32}}, {Name: "v", Type: types.Type{Kind: types.Int32}}}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	data := [][]any{{int64(1), int64(5)}, {int64(1), int64(0)}, {int64(2), int64(0)}, {int64(2), int64(1)}, {int64(3), int64(1)}}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "tw", Rows: data}); err != nil {
		t.Fatal(err)
	}
	rows, err, _ := sentBeforeTheError(t, b, "SELECT TOP 1 WITH TIES k, 10/v FROM tw ORDER BY k")
	if rows != "<alone>" || err != "8134 Divide by zero error encountered." {
		t.Errorf("got rows %q error %q, want the error alone", rows, err)
	}
}

// A statement that a batch of control flow runs, a variable it assigns from rows that fail included, is the error alone, as SQL Server answers for the assignment; and so is a statement of a session that did not ask for the rows before the error.
func TestARowThatFailsOutsideTheStatementTheClientSentIsTheErrorAlone(t *testing.T) {
	b := declaredNumberBackend(t)
	const div = "8134 Divide by zero error encountered."
	for _, sql := range []string{
		"DECLARE @v int; SELECT @v = 10/(id-3) FROM tvar; SELECT @v",
		"DECLARE @v int; IF 1=1 BEGIN SELECT @v = 10/(id-3) FROM tvar END; SELECT @v",
		"DECLARE @v int = 0; IF 1=1 BEGIN SELECT @v = id FROM tvar WHERE 10/(id-3) < 0 END; SELECT @v",
	} {
		rows, err, _ := sentBeforeTheError(t, b, sql)
		if rows != "<alone>" || err != div {
			t.Errorf("%s\n got rows %q error %q, want the error alone", sql, rows, err)
		}
	}
	rows, err, _ := answerOf(t, b, "SELECT 10/(id-3) FROM tvar", false)
	if rows != "<alone>" || err != div {
		t.Errorf("a session that did not ask: got rows %q error %q, want the error alone", rows, err)
	}
}
