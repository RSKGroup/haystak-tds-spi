// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// namedAnswer is the column names of the last result of a batch, "=>", then its rows as rowText writes them (or each error as its number and text); "?" stands for the one row of a value that is the server's own (a session id, the database, the login).
func namedAnswer(t *testing.T, b tds.Backend, sql string) string {
	t.Helper()
	res, _, err := engine.NewSession(b, "q408db").ExecBatch(context.Background(), sql)
	if err != nil {
		var out []string
		for _, e := range exec.SplitErrors(err) {
			out = append(out, sqlErrorText(e))
		}
		return strings.Join(out, " | ")
	}
	last := res[len(res)-1]
	defer last.Rows.Close()
	var names []string
	for _, c := range last.Rows.Columns() {
		names = append(names, c.Name)
	}
	var data [][]any
	for last.Rows.Next() {
		v, verr := last.Rows.Values()
		if verr != nil {
			return sqlErrorText(verr)
		}
		data = append(data, v)
	}
	if e := last.Rows.Err(); e != nil {
		return sqlErrorText(e)
	}
	return strings.Join(names, "|") + " => " + rowText(data)
}

// A one-column SELECT of a system variable or a function with no table (`SELECT @@TRANCOUNT AS n`) keeps the name its alias gives, in whatever spelling the alias is written, and keeps the clauses written after it (WHERE, ORDER BY, UNION, OPTION); a column written with no alias has no name. Each answer is SQL Server 2022's for the same statement.
var scalarAliasCases = []struct{ sql, want string }{
	{"SELECT @@TRANCOUNT AS n", "n => 0"},
	{"SELECT @@TRANCOUNT AS N", "N => 0"},
	{"SELECT @@TRANCOUNT as n", "n => 0"},
	{"SELECT @@TRANCOUNT AS [Some Name]", "Some Name => 0"},
	{"SELECT @@TRANCOUNT AS \"Some Name\"", "Some Name => 0"},
	{"SELECT @@TRANCOUNT AS 'q'", "q => 0"},
	{"SELECT @@TRANCOUNT AS n;", "n => 0"},
	{"SELECT @@TRANCOUNT  AS  n", "n => 0"},
	{"SELECT @@TRANCOUNT AS [select]", "select => 0"},
	{"SELECT @@TRANCOUNT AS 'it''s'", "it's => 0"},
	{"SELECT @@TRANCOUNT AS 5", "102 Incorrect syntax near '5'."},
	{"SELECT @@TRANCOUNT AS n n", "102 Incorrect syntax near 'n'."},
	{"SELECT @@SPID AS s", "s => ?"},
	{"SELECT @@ERROR AS e", "e => 0"},
	{"SELECT @@ROWCOUNT AS r", "r => 0"},
	{"SELECT DB_NAME() AS d", "d => ?"},
	{"SELECT ORIGINAL_DB_NAME() AS v", "v => ?"},
	{"SELECT @@VERSION AS v", "v => ?"},
	{"SELECT @@SERVERNAME AS v", "v => ?"},
	{"SELECT @@LANGUAGE AS v", "v => us_english"},
	{"SELECT @@MAX_CONNECTIONS AS v", "v => ?"},
	{"SELECT SYSTEM_USER AS v", "v => ?"},
	{"SELECT CURRENT_USER AS v", "v => ?"},
	{"SELECT SESSION_USER AS v", "v => ?"},
	{"SELECT USER AS v", "v => ?"},
	{"SELECT USER_NAME() AS v", "v => ?"},
	{"SELECT SUSER_NAME() AS v", "v => ?"},
	{"SELECT SUSER_SNAME() AS v", "v => ?"},
	{"SELECT HOST_NAME() AS v", "v => ?"},
	{"SELECT APP_NAME() AS v", "v => ?"},
	{"SELECT SCHEMA_NAME() AS v", "v => dbo"},
	{"SELECT SERVERPROPERTY('EngineEdition') AS v", "v => 3"},
	{"SELECT DB_NAME() AS [a b]", "a b => ?"},
	{"SELECT DB_NAME() AS 'a, b'", "a, b => ?"},
	{"SELECT DB_NAME() AS \"x as y\"", "x as y => ?"},
	{"SELECT DB_NAME() AS [x AS y]", "x AS y => ?"},
	{"SELECT @@TRANCOUNT AS n WHERE 1 = 1", "n => 0"},
	{"SELECT @@TRANCOUNT AS n WHERE 1 = 0", "n => "},
	{"SELECT @@TRANCOUNT AS n ORDER BY 1", "n => 0"},
	{"SELECT @@TRANCOUNT AS n UNION SELECT 1", "n => 0 ; 1"},
	{"SELECT @@TRANCOUNT AS n UNION ALL SELECT 5 AS z", "n => 0 ; 5"},
	{"SELECT @@TRANCOUNT AS n OPTION (MAXDOP 1)", "n => 0"},
	{"SELECT @@TRANCOUNT AS n -- c", "n => 0"},
	{"SELECT @@TRANCOUNT /* a as b */", " => 0"},
	{"SELECT @@TRANCOUNT -- a as b", " => 0"},
	{"SELECT @@TRANCOUNT WHERE 1 = 0", " => "},
	{"SELECT @@TRANCOUNT UNION SELECT 1", " => 0 ; 1"},
	{"SELECT @@TRANCOUNT n", "n => 0"},
	{"SELECT @@TRANCOUNT", " => 0"},
	{"SELECT TOP 1 @@TRANCOUNT AS n", "n => 0"},
	{"SELECT DISTINCT @@TRANCOUNT AS n", "n => 0"},
	{"SELECT (@@TRANCOUNT) AS n", "n => 0"},
	{"SELECT -@@TRANCOUNT AS n", "n => 0"},
	{"SELECT @@TRANCOUNT + 1 AS n", "n => 1"},
	{"SELECT @@TRANCOUNT AS n, DB_NAME() AS d", "n|d => ?"},
	{"SELECT @@TRANCOUNT AS n, 1 AS one", "n|one => 0|1"},
	{"SELECT @@TRANCOUNT AS n FROM D", "n => 0 ; 0 ; 0 ; 0 ; 0"},
	{"SELECT @@TRANCOUNT AS n FROM D WHERE Id > 3", "n => 0 ; 0"},
	{"SELECT @@TRANCOUNT AS n FROM D GROUP BY s", "n => 0 ; 0 ; 0 ; 0"},
	{"SELECT @@TRANCOUNT AS n FROM D ORDER BY Id DESC", "n => 0 ; 0 ; 0 ; 0 ; 0"},
	{"SELECT @@TRANCOUNT AS n FROM (SELECT 1 AS a UNION ALL SELECT 2) x", "n => 0 ; 0"},
	{"SELECT @@TRANCOUNT AS n FROM D a JOIN R b ON a.Id = b.Id", "n => 0 ; 0 ; 0"},
	{"SELECT @@TRANCOUNT AS n ORDER BY 2", "108 The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT @@TRANCOUNT AS n ORDER BY 1 OFFSET 1 ROWS", "n => "},
	{"SELECT @@TRANCOUNT AS n ORDER BY 1 OFFSET 0 ROWS", "n => 0"},
	{"SELECT @@TRANCOUNT AS n GROUP BY n", "207 Invalid column name 'n'."},
	{"SELECT @@TRANCOUNT AS n HAVING 1 = 0", "n => "},
	{"SELECT @@TRANCOUNT AS n HAVING 1 = 1", "n => 0"},
	{"SELECT CAST(@@TRANCOUNT AS varchar(5)) AS n", "n => 0"},
	{"SELECT CAST(@@ERROR AS int) AS e", "e => 0"},
	{"SELECT @@SPID AS s FROM D WHERE Id = 1", "s => ?"},
}

func TestAOneColumnScalarSelectKeepsItsAliasAndItsClauses(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range scalarAliasCases {
		got := namedAnswer(t, b, c.sql)
		if strings.HasSuffix(c.want, " => ?") {
			if !strings.HasPrefix(got, strings.TrimSuffix(c.want, "?")) || strings.Contains(got, " ; ") || strings.HasSuffix(got, " => ") {
				t.Errorf("%s\n got %q\nwant one row under %q", c.sql, got, strings.TrimSuffix(c.want, "?"))
			}
			continue
		}
		if got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}
