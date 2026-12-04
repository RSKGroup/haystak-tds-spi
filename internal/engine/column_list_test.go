// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// A column list on a WITH name or a derived table gives the columns of its query their names; every answer and every error below is SQL Server 2022's for the same statement over the same rows.
var columnListAnswers = []struct{ sql, want string }{
	{"WITH c (a, b) AS (SELECT 1, 2) SELECT a FROM c", "1"},
	{"WITH c (a, b) AS (SELECT 1, 2) SELECT a, b FROM c", "1|2"},
	{"WITH c (a, b) AS (SELECT 1, 2) SELECT * FROM c", "1|2"},
	{"WITH c (a, b) AS (SELECT 1 AS p, 2 AS q) SELECT a, b FROM c", "1|2"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT a, b FROM c WHERE a < 3", "1|10 ; 2|20"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT a, b FROM c ORDER BY b DESC, a", "4|40 ; 2|20 ; 3|20 ; 7|15 ; 1|10 ; 5|5 ; 6|NULL"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT c.a FROM c WHERE c.b > 10", "2 ; 3 ; 4 ; 7"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT k.a FROM c k WHERE k.b > 10", "2 ; 3 ; 4 ; 7"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT a FROM c WHERE b IS NULL", "6"},
	{"WITH c (a) AS (SELECT 1), d (b) AS (SELECT 2) SELECT a, b FROM c CROSS JOIN d", "1|2"},
	{"WITH c (a) AS (SELECT 1), d (b) AS (SELECT a + 1 FROM c) SELECT b FROM d", "2"},
	{"WITH c (a, b) AS (SELECT id, g FROM W WHERE id < 3) SELECT a, b FROM c UNION ALL SELECT id, g FROM W WHERE id = 7", "1|a ; 2|a ; 7|b"},
	{"WITH c (n, total) AS (SELECT g, SUM(x) FROM W GROUP BY g) SELECT n, total FROM c ORDER BY n", "a|90 ; b|20"},
	{"WITH c (a) AS (SELECT id FROM W) SELECT COUNT(*) AS n FROM c", "7"},
	{"WITH c ([a b], b) AS (SELECT 1, 2) SELECT [a b] FROM c", "1"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT a, (SELECT MAX(b) FROM c) AS m FROM c WHERE a = 1", "1|40"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT a FROM c WHERE a IN (SELECT a FROM c WHERE b > 15)", "2 ; 3 ; 4"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT (SELECT SUM(b) FROM c) AS total", "110"},
	{"WITH c (a, b) AS (SELECT id, x FROM W UNION ALL SELECT id, x FROM W) SELECT COUNT(*) AS n FROM c", "14"},
	{"WITH c (a, b) AS (SELECT 1 AS p, 1 AS p) SELECT * FROM c", "1|1"},
	{"WITH c (a, b, c2, d, e) AS (SELECT * FROM W) SELECT a, e FROM c WHERE a < 3", "1|2026-03-01 ; 2|2026-03-05"},
	{"WITH c (a, b) AS (SELECT id, x FROM W) SELECT T.id, c.b FROM T JOIN c ON c.a = T.id WHERE c.b > 15", "2|20 ; 3|20 ; 4|40"},
	{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 5) SELECT n FROM r", "1 ; 2 ; 3 ; 4 ; 5"},
	{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 5) SELECT SUM(n) AS s FROM r", "15"},
	{"WITH c (a, b) AS (SELECT id, x FROM W), d (p, q) AS (SELECT a, b FROM c WHERE b > 15) SELECT T.id, d.q FROM T JOIN d ON d.p = T.id", "2|20 ; 3|20 ; 4|40"},
	{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT T.id, r.n FROM T JOIN r ON r.n = T.id", "1|1 ; 2|2 ; 3|3"},
	{"SELECT * FROM (SELECT T.id, W.id FROM T JOIN W ON T.id = W.id) d (a, b) WHERE a < 3", "1|1 ; 2|2"},
	{"SELECT a FROM (SELECT * FROM T JOIN W ON T.id = W.id) d (a, b, c, d1, e, f, g, h) WHERE a < 3", "1 ; 2"},
	{"WITH r (n, m) AS (SELECT 1, 2 UNION ALL SELECT n + 1, m FROM r WHERE n < 3) SELECT n, m FROM r", "1|2 ; 2|2 ; 3|2"},
	{"SELECT a FROM (SELECT 1, 2) AS t (a, b)", "1"},
	{"SELECT a, b FROM (SELECT id, x FROM W) AS t (a, b) WHERE a < 3", "1|10 ; 2|20"},
	{"SELECT t.a FROM (SELECT id, x FROM W) AS t (a, b) WHERE t.b > 15 ORDER BY t.a", "2 ; 3 ; 4"},
	{"SELECT * FROM (SELECT id, id FROM W) AS t (a, b) WHERE a < 2", "1|1"},
	{"SELECT T.id, t.b FROM T JOIN (SELECT id AS i, x FROM W) AS t (a, b) ON T.id = t.a WHERE T.id < 3", "1|10 ; 2|20"},
	{"SELECT t.a FROM T CROSS APPLY (SELECT T.id, T.x) AS t (a, b) WHERE T.id < 3", "1 ; 2"},
	{"SELECT (SELECT t.a FROM (SELECT 1) AS t (a)) AS s", "1"},
}

var columnListErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"WITH c (a, b) AS (SELECT 1) SELECT * FROM c", 8159, "'c' has fewer columns than were specified in the column list."},
	{"WITH c (a) AS (SELECT 1, 2) SELECT * FROM c", 8158, "'c' has more columns than were specified in the column list."},
	{"WITH c (a, b) AS (SELECT * FROM W) SELECT * FROM c", 8158, "'c' has more columns than were specified in the column list."},
	{"WITH c (a) AS (SELECT 1, 2 UNION ALL SELECT 3, 4) SELECT * FROM c", 8158, "'c' has more columns than were specified in the column list."},
	{"WITH c (a, b) AS (SELECT 1) SELECT * FROM c k", 8159, "'c' has fewer columns than were specified in the column list."},
	{"WITH c (a, a) AS (SELECT 1, 2) SELECT * FROM c", 8156, "The column 'a' was specified multiple times for 'c'."},
	{"WITH c (a, A) AS (SELECT 1, 2) SELECT * FROM c", 8156, "The column 'A' was specified multiple times for 'c'."},
	{"WITH c (a, a, a) AS (SELECT 1, 2, 3) SELECT * FROM c", 8156, "The column 'a' was specified multiple times for 'c'."},
	{"WITH c (a, a) AS (SELECT 1) SELECT * FROM c", 8159, "'c' has fewer columns than were specified in the column list."},
	{"WITH c (a, a) AS (SELECT 1, 2, 3) SELECT * FROM c", 8158, "'c' has more columns than were specified in the column list."},
	{"WITH c () AS (SELECT 1) SELECT * FROM c", 102, "Incorrect syntax near ')'."},
	{"WITH c (a,) AS (SELECT 1) SELECT * FROM c", 102, "Incorrect syntax near ')'."},
	{"WITH c (1) AS (SELECT 1) SELECT * FROM c", 102, "Incorrect syntax near '1'."},
	{"WITH c (a b) AS (SELECT 1) SELECT * FROM c", 102, "Incorrect syntax near 'b'."},
	{"WITH c (a, b) AS (SELECT 1, 2 UNION ALL SELECT 3) SELECT * FROM c", 205, "All queries combined using a UNION, INTERSECT or EXCEPT operator must have an equal number of expressions in their target lists."},
	{"WITH r (n, m) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 5) SELECT * FROM r", 8159, "'r' has fewer columns than were specified in the column list."},
	{"WITH r (n) AS (SELECT 1, 2 UNION ALL SELECT n + 1, 2 FROM r WHERE n < 5) SELECT * FROM r", 8158, "'r' has more columns than were specified in the column list."},
	{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n + 1, 2 FROM r WHERE n < 3) SELECT n FROM r", 205, "All queries combined using a UNION, INTERSECT or EXCEPT operator must have an equal number of expressions in their target lists."},
	{"WITH r (n, n) AS (SELECT 1, 2 UNION ALL SELECT n + 1, 3 FROM r WHERE n < 3) SELECT * FROM r", 8156, "The column 'n' was specified multiple times for 'r'."},
	{"SELECT * FROM (SELECT 1) AS t (a, b)", 8159, "'t' has fewer columns than were specified in the column list."},
	{"SELECT * FROM (SELECT 1, 2) AS t (a)", 8158, "'t' has more columns than were specified in the column list."},
	{"SELECT * FROM (SELECT 1, 2) AS t (a, a)", 8156, "The column 'a' was specified multiple times for 't'."},
	{"SELECT * FROM (SELECT 1 AS a, 2 AS a) AS t", 8156, "The column 'a' was specified multiple times for 't'."},
	{"WITH c AS (SELECT 1 AS a, 2 AS a, 3 AS a) SELECT * FROM c", 8156, "The column 'a' was specified multiple times for 'c'."},
	{"WITH c AS (SELECT 1, 2) SELECT * FROM c", 8155, "No column name was specified for column 1 of 'c'."},
	{"SELECT * FROM (SELECT 1 AS p) t JOIN (SELECT 2) u ON 1 = 1", 8155, "No column name was specified for column 1 of 'u'."},
	{"SELECT * FROM (SELECT g, SUM(x) FROM W GROUP BY g) AS t", 8155, "No column name was specified for column 2 of 't'."},
}

var columnListErrorLists = []struct {
	sql  string
	want []string
}{
	{"SELECT * FROM (SELECT 1, 2) t", []string{"8155 No column name was specified for column 1 of 't'.", "8155 No column name was specified for column 2 of 't'."}},
	{"SELECT * FROM (SELECT 1, 2, 3) t", []string{"8155 No column name was specified for column 1 of 't'.", "8155 No column name was specified for column 2 of 't'.", "8155 No column name was specified for column 3 of 't'."}},
	{"WITH c AS (SELECT 1, 2 AS q, 3) SELECT * FROM c", []string{"8155 No column name was specified for column 1 of 'c'.", "8155 No column name was specified for column 3 of 'c'."}},
	{"SELECT * FROM (SELECT 1 AS p, 2 AS p, 3) t", []string{"8155 No column name was specified for column 3 of 't'.", "8156 The column 'p' was specified multiple times for 't'."}},
	{"SELECT * FROM (SELECT 1 AS p, 2, 3 AS p) t", []string{"8155 No column name was specified for column 2 of 't'.", "8156 The column 'p' was specified multiple times for 't'."}},
	{"SELECT * FROM (SELECT * FROM T JOIN W ON T.id = W.id) d", []string{"8156 The column 'id' was specified multiple times for 'd'."}},
	{"SELECT * FROM (SELECT T.id, W.id FROM T JOIN W ON T.id = W.id) d", []string{"8156 The column 'id' was specified multiple times for 'd'."}},
	{"WITH c AS (SELECT T.id, W.id FROM T JOIN W ON T.id = W.id) SELECT * FROM c", []string{"8156 The column 'id' was specified multiple times for 'c'."}},
}

func TestAColumnListNamesTheColumnsOfAWithNameAndADerivedTable(t *testing.T) {
	for _, c := range columnListAnswers {
		rows, err := runToError(subSelectSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestTheColumnNamesOfAWithNameOrADerivedTableAreCheckedAsSQLServerChecksThem(t *testing.T) {
	for _, c := range columnListErrors {
		_, err := runToError(subSelectSQL(c.sql))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

func TestEveryErrorOfAWithNameOrADerivedTableColumnsIsSentInSQLServersOrder(t *testing.T) {
	for _, c := range columnListErrorLists {
		_, err := runToError(subSelectSQL(c.sql))
		var got []string
		for _, e := range append([]error{err}, followingErrors(err)...) {
			var num interface{ SQLNumber() int }
			if e == nil || !errors.As(e, &num) {
				got = append(got, fmt.Sprint(e))
				continue
			}
			got = append(got, fmt.Sprintf("%d %s", num.SQLNumber(), e.Error()))
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}

func followingErrors(err error) []error {
	var more interface{ Following() []error }
	if errors.As(err, &more) {
		return more.Following()
	}
	return nil
}

func TestAJoinByASchemaQualifiedNameIsNotAWithName(t *testing.T) {
	rows, err := runToError(subSelectSQL("WITH c (a) AS (SELECT 1) SELECT T.id FROM T JOIN dbo.c ON 1 = 1"))
	if err == nil {
		t.Errorf("a JOIN of dbo.c over the WITH name c answered %s; SQL Server says Msg 208", rowText(rows))
	}
}
