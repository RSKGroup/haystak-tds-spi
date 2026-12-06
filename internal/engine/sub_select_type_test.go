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
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A scalar sub-select has the type of the column it answers, as SQL Server types it before a row is read: a number, a date and a text of the outer row keep the type of the column, and a NULL is an int; every type, answer and error below is SQL Server 2022's for the same statement.

func sqlTypeText(t types.Type) string {
	switch t.Kind {
	case types.Bool:
		return "bit"
	case types.Int8:
		return "tinyint"
	case types.Int16:
		return "smallint"
	case types.Int32:
		return "int"
	case types.Int64:
		return "bigint"
	case types.Float64:
		return "float"
	case types.Decimal:
		if t.Name == "money" || t.Name == "smallmoney" {
			return t.Name
		}
		return fmt.Sprintf("decimal(%d,%d)", t.Precision, t.Scale)
	case types.String:
		return fmt.Sprintf("varchar(%d)", t.MaxLen)
	case types.Time:
		if t.Name == "datetime2" {
			return fmt.Sprintf("datetime2(%d)", t.Scale)
		}
		return t.Name
	}
	return fmt.Sprint(t.Kind)
}

func runTyped(sql string) ([]catalog.Column, error) {
	cols, err := runColumns(sql)
	if isSubqueryMany(err) {
		return runColumns(strings.Replace(sql, "SELECT ", "SELECT TOP 0 ", 1))
	}
	return cols, err
}

func runColumns(sql string) ([]catalog.Column, error) {
	rs, err := engine.Query(context.Background(), inmem.New(), sql)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols := rs.Columns()
	for rs.Next() {
		if _, err := rs.Values(); err != nil {
			return nil, err
		}
	}
	return cols, rs.Err()
}

// isSubqueryMany is Msg 512, which SQL Server sends after the column types of a statement whose sub-select answers more than one row; the types of such a statement are read with no row.
func isSubqueryMany(err error) bool {
	var n interface{ SQLNumber() int }
	return errors.As(err, &n) && n.SQLNumber() == 512
}

var subSelectTypes = []struct{ sql, want string }{
	{"SELECT W.id, (SELECT W.x * 1000) AS k FROM W", "int int"},
	{"SELECT W.id, (SELECT MAX(T.x) FROM T WHERE T.g = W.g) AS m FROM W", "int int"},
	{"SELECT W.id, (SELECT COUNT(*) FROM T WHERE T.g = W.g) AS c FROM W", "int int"},
	{"SELECT W.id, (SELECT SUM(T.x) FROM T WHERE T.g = W.g) AS s FROM W", "int int"},
	{"SELECT W.id, (SELECT AVG(T.x) FROM T WHERE T.g = W.g) AS a FROM W", "int int"},
	{"SELECT W.id, (SELECT W.dt) AS v FROM W", "int date"},
	{"SELECT W.id, (SELECT W.d) AS v FROM W", "int decimal(10,2)"},
	{"SELECT W.id, (SELECT W.d * 2) AS v FROM W", "int decimal(12,2)"},
	{"SELECT W.id, (SELECT W.x + 1.5) AS v FROM W", "int decimal(12,1)"},
	{"SELECT W.id, CAST((SELECT W.dt) AS varchar(30)) AS v FROM W", "int varchar(30)"},
	{"SELECT W.id, (SELECT NULL) AS v FROM W", "int int"},
	{"SELECT W.id, (SELECT MAX(x) FROM T) AS v FROM W", "int int"},
	{"SELECT W.id, (SELECT NULL) FROM W", "int int"},
	{"SELECT W.id, (SELECT CAST(W.id AS bigint)) AS v FROM W", "int bigint"},
	{"SELECT W.id, (SELECT TOP 1 T.x FROM T WHERE T.id = W.id ORDER BY T.id) AS v FROM W", "int int"},
	{"SELECT W.id, (SELECT COUNT(*) FROM T WHERE T.id <= W.id) + 1 AS v FROM W", "int int"},
	{"SELECT W.id, ISNULL((SELECT MAX(T.x) FROM T WHERE T.id = W.id), 0) AS v FROM W", "int int"},
	{"SELECT W.id, (SELECT W.x) + 1 AS v FROM W", "int int"},
	{"SELECT W.id, (SELECT CAST(W.g AS varchar(5))) AS v FROM W", "int varchar(5)"},
	{"SELECT W.id, (SELECT TOP 1 CAST(T.g AS varchar(7)) FROM T WHERE T.id = W.id) AS v FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT MAX(CAST(T.g AS varchar(7))) FROM T WHERE T.id <= W.id) AS v FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT CAST(W.x AS float)) AS v FROM W", "int float"},
	{"SELECT W.id, (SELECT CAST(W.x AS smallint)) AS v FROM W", "int smallint"},
	{"SELECT W.id, (SELECT CAST(W.x AS tinyint)) AS v FROM W", "int tinyint"},
	{"SELECT W.id, (SELECT CAST(W.d AS money)) AS v FROM W", "int money"},
	{"SELECT W.id, (SELECT CAST(W.dt AS datetime2(3))) AS v FROM W", "int datetime2(3)"},
	{"SELECT W.id, (SELECT CAST(W.dt AS datetime)) AS v FROM W", "int datetime"},
	{"SELECT W.id, (SELECT CAST(W.id AS bit)) AS v FROM W", "int bit"},
	{"SELECT W.id, (SELECT W.d + W.d) AS v FROM W", "int decimal(11,2)"},
	{"SELECT W.id, (SELECT MAX(T.x) FROM T WHERE T.g = W.g) * 1.5 AS v FROM W", "int decimal(13,1)"},
	{"SELECT W.id, CASE WHEN W.id > 3 THEN (SELECT W.d) ELSE 0 END AS v FROM W", "int decimal(10,2)"},
	{"SELECT W.id, COALESCE((SELECT W.d), 0) AS v FROM W", "int decimal(10,2)"},
	{"SELECT W.id, (SELECT (SELECT W.x)) AS v FROM W", "int int"},
	{"SELECT W.id, (SELECT (SELECT MAX(T.x) FROM T WHERE T.g = W.g)) AS v FROM W", "int int"},
	{"SELECT W.id, W.dt, (SELECT W.dt) AS v FROM W", "int date date"},
	{"SELECT d.id, (SELECT d.dt) AS v FROM (SELECT id, dt FROM W) d", "int date"},
	{"SELECT DISTINCT (SELECT W.dt) AS v FROM W", "date"},
	{"SELECT TOP 3 W.id, (SELECT W.d * 2) AS v FROM W ORDER BY W.id", "int decimal(12,2)"},
	{"SELECT W.id, (SELECT W.d * 2) AS v FROM W ORDER BY (SELECT W.d * 2) DESC, W.id", "int decimal(12,2)"},
	{"SELECT W.id, (SELECT W.dt) AS v FROM W UNION ALL SELECT W.id, CAST('2000-01-01' AS date) FROM W", "int date"},
	{"SELECT W.id, (SELECT NULL FROM T WHERE T.id = W.id) AS v FROM W", "int int"},
	{"SELECT W.id, (SELECT W.dt UNION SELECT W.dt) AS v FROM W", "int date"},
	{"SELECT W.id, (SELECT W.x UNION SELECT 1.5) AS v FROM W", "int decimal(11,1)"},
	{"SELECT W.id, (SELECT W.x UNION ALL SELECT 2) AS v FROM W", "int int"},
	{"SELECT W.id, (SELECT TOP 1 T.x FROM T WHERE T.id = W.id UNION SELECT 7) AS v FROM W", "int int"},
	{"SELECT W.id, X.id AS xid, (SELECT W.dt) AS v, (SELECT MAX(T.x) FROM T WHERE T.id = X.id) AS m FROM W JOIN (VALUES (1,'a',10),(2,'a',20),(3,'a',20),(4,'a',40),(5,'b',5),(6,'b',NULL),(7,'b',15)) AS X(id,g,x) ON X.id = W.id", "int int date int"},
	{"SELECT W.id, (SELECT W.dt) AS v, (SELECT X.x + 1) AS w FROM W CROSS JOIN (VALUES (1,'a',10),(2,'a',20),(3,'a',20),(4,'a',40),(5,'b',5),(6,'b',NULL),(7,'b',15)) AS X(id,g,x) WHERE X.id = 1", "int date int"},
}

var subSelectTypedErrors = []struct{ sql, want string }{
	{"SELECT W.id, ISNULL((SELECT NULL FROM T WHERE T.id = W.id), 'x') AS v FROM W", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT W.id, (SELECT W.dt) + 1 AS v FROM W", "206 Operand type clash: date is incompatible with int"},
	{"SELECT W.id, ISNULL((SELECT NULL), 'x') AS v FROM W", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT W.id, COALESCE((SELECT NULL), 'x') AS v FROM W", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT W.id, CASE WHEN W.id > 3 THEN (SELECT NULL) ELSE 'x' END AS v FROM W", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT W.id, CAST(W.dt AS date) + (SELECT W.x) AS v FROM W", "206 Operand type clash: date is incompatible with int"},
	{"SELECT W.id, CAST(W.dt AS date) + (SELECT W.d) AS v FROM W", "206 Operand type clash: date is incompatible with decimal"},
	{"SELECT W.id, CAST(W.dt AS date) + (SELECT CAST(W.id AS bigint)) AS v FROM W", "206 Operand type clash: date is incompatible with bigint"},
	{"SELECT W.id, CAST(W.dt AS date) + (SELECT CAST(W.x AS float)) AS v FROM W", "206 Operand type clash: date is incompatible with float"},
	{"SELECT W.id, (SELECT W.dt) - CAST(W.dt AS date) AS v FROM W", "8117 Operand data type date is invalid for subtract operator."},
	{"SELECT W.id, (SELECT W.dt) + (SELECT W.dt) AS v FROM W", "8117 Operand data type date is invalid for add operator."},
	{"SELECT W.id, (SELECT W.dt) + (SELECT NULL) AS v FROM W", "206 Operand type clash: date is incompatible with int"},
	{"SELECT W.id, (SELECT W.dt) + 'x' AS v FROM W", "402 The data types date and varchar are incompatible in the add operator."},
}

var subSelectTypedAnswers = []struct{ sql, want string }{
	{"SELECT W.id, (SELECT W.dt) AS v FROM W", "1|2026-03-01 ; 2|2026-03-05 ; 3|2026-03-03 ; 4|NULL ; 5|2026-03-09 ; 6|2026-03-02 ; 7|2026-03-04"},
	{"SELECT W.id, CAST((SELECT W.dt) AS varchar(30)) AS v FROM W", "1|2026-03-01 ; 2|2026-03-05 ; 3|2026-03-03 ; 4|NULL ; 5|2026-03-09 ; 6|2026-03-02 ; 7|2026-03-04"},
	{"SELECT W.id, (SELECT W.d) AS v FROM W", "1|1.10 ; 2|2.25 ; 3|NULL ; 4|4.00 ; 5|0.05 ; 6|6.50 ; 7|7.75"},
	{"SELECT W.id, (SELECT W.d) * 2 AS v FROM W", "1|2.20 ; 2|4.50 ; 3|NULL ; 4|8.00 ; 5|0.10 ; 6|13.00 ; 7|15.50"},
	{"SELECT W.id, DATEADD(day, 1, (SELECT W.dt)) AS v FROM W", "1|2026-03-02 ; 2|2026-03-06 ; 3|2026-03-04 ; 4|NULL ; 5|2026-03-10 ; 6|2026-03-03 ; 7|2026-03-05"},
	{"SELECT W.id, ISNULL((SELECT W.dt), '2000-01-01') AS v FROM W", "1|2026-03-01 ; 2|2026-03-05 ; 3|2026-03-03 ; 4|2000-01-01 ; 5|2026-03-09 ; 6|2026-03-02 ; 7|2026-03-04"},
	{"SELECT W.id, (SELECT W.x) + 1 AS v FROM W", "1|11 ; 2|21 ; 3|21 ; 4|41 ; 5|6 ; 6|NULL ; 7|16"},
	{"SELECT W.id, (SELECT NULL) + 1 AS v FROM W", "1|NULL ; 2|NULL ; 3|NULL ; 4|NULL ; 5|NULL ; 6|NULL ; 7|NULL"},
	{"SELECT W.id, ISNULL((SELECT NULL), 5) AS v FROM W", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5 ; 6|5 ; 7|5"},
	{"SELECT W.id, COALESCE((SELECT NULL), 5) AS v FROM W", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5 ; 6|5 ; 7|5"},
	{"SELECT W.id, CONVERT(varchar(10), (SELECT NULL)) AS v FROM W", "1|NULL ; 2|NULL ; 3|NULL ; 4|NULL ; 5|NULL ; 6|NULL ; 7|NULL"},
	{"SELECT W.id, (SELECT CAST(W.x AS float)) / 3 AS v FROM W", "1|3.3333333333333335 ; 2|6.666666666666667 ; 3|6.666666666666667 ; 4|13.333333333333334 ; 5|1.6666666666666667 ; 6|NULL ; 7|5"},
	{"SELECT W.id, (SELECT W.x) / 3 AS v FROM W", "1|3 ; 2|6 ; 3|6 ; 4|13 ; 5|1 ; 6|NULL ; 7|5"},
	{"SELECT W.id, (SELECT W.x) * 1.5 AS v FROM W", "1|15.0 ; 2|30.0 ; 3|30.0 ; 4|60.0 ; 5|7.5 ; 6|NULL ; 7|22.5"},
	{"SELECT W.id, (SELECT TOP 1 T.x FROM T WHERE T.id = W.id) * 2 AS v FROM W", "1|20 ; 2|40 ; 3|40 ; 4|80 ; 5|10 ; 6|NULL ; 7|30"},
	{"SELECT W.id, (SELECT MAX(T.x) FROM T WHERE T.g = W.g) + W.x AS v FROM W", "1|50 ; 2|60 ; 3|60 ; 4|80 ; 5|20 ; 6|NULL ; 7|30"},
	{"SELECT W.id, (SELECT SUM(T.x) FROM T WHERE T.g = W.g) AS v FROM W", "1|90 ; 2|90 ; 3|90 ; 4|90 ; 5|20 ; 6|20 ; 7|20"},
	{"SELECT W.id, (SELECT AVG(T.x) FROM T WHERE T.g = W.g) AS v FROM W", "1|22 ; 2|22 ; 3|22 ; 4|22 ; 5|10 ; 6|10 ; 7|10"},
	{"SELECT W.id, (SELECT COUNT(*) FROM T WHERE T.g = W.g) AS v FROM W", "1|4 ; 2|4 ; 3|4 ; 4|4 ; 5|3 ; 6|3 ; 7|3"},
	{"SELECT W.id, (SELECT MIN(T.g) FROM T WHERE T.id <= W.id) AS v FROM W", "1|a ; 2|a ; 3|a ; 4|a ; 5|a ; 6|a ; 7|a"},
	{"SELECT W.id, (SELECT CAST(W.id AS bigint)) + 1 AS v FROM W", "1|2 ; 2|3 ; 3|4 ; 4|5 ; 5|6 ; 6|7 ; 7|8"},
	{"SELECT W.id, ABS((SELECT W.x * -1)) AS v FROM W", "1|10 ; 2|20 ; 3|20 ; 4|40 ; 5|5 ; 6|NULL ; 7|15"},
	{"SELECT W.id, (SELECT W.g) + 'z' AS v FROM W", "1|az ; 2|az ; 3|az ; 4|az ; 5|bz ; 6|bz ; 7|bz"},
	{"SELECT W.id, UPPER((SELECT W.g)) AS v FROM W", "1|A ; 2|A ; 3|A ; 4|A ; 5|B ; 6|B ; 7|B"},
	{"SELECT W.id, LEN((SELECT W.g)) AS v FROM W", "1|1 ; 2|1 ; 3|1 ; 4|1 ; 5|1 ; 6|1 ; 7|1"},
	{"SELECT W.id, (SELECT CAST(W.d AS money)) AS v FROM W", "1|1.1000 ; 2|2.2500 ; 3|NULL ; 4|4.0000 ; 5|0.0500 ; 6|6.5000 ; 7|7.7500"},
	{"SELECT W.id, (SELECT NULL) AS a, (SELECT NULL) AS b FROM W", "1|NULL|NULL ; 2|NULL|NULL ; 3|NULL|NULL ; 4|NULL|NULL ; 5|NULL|NULL ; 6|NULL|NULL ; 7|NULL|NULL"},
	{"SELECT W.id FROM W WHERE (SELECT NULL) = 'a'", ""},
	{"SELECT W.id, DATEDIFF(day, (SELECT W.dt), '2026-03-31') AS v FROM W", "1|30 ; 2|26 ; 3|28 ; 4|NULL ; 5|22 ; 6|29 ; 7|27"},
	{"SELECT W.id, DATEPART(year, (SELECT W.dt)) AS v FROM W", "1|2026 ; 2|2026 ; 3|2026 ; 4|NULL ; 5|2026 ; 6|2026 ; 7|2026"},
	{"SELECT W.id, FORMAT((SELECT W.dt), 'yyyy/MM/dd') AS v FROM W", "1|2026/03/01 ; 2|2026/03/05 ; 3|2026/03/03 ; 4|NULL ; 5|2026/03/09 ; 6|2026/03/02 ; 7|2026/03/04"},
	{"SELECT W.id, CONVERT(varchar(10), (SELECT W.dt), 103) AS v FROM W", "1|01/03/2026 ; 2|05/03/2026 ; 3|03/03/2026 ; 4|NULL ; 5|09/03/2026 ; 6|02/03/2026 ; 7|04/03/2026"},
	{"SELECT W.id, CONVERT(varchar(20), (SELECT W.d)) AS v FROM W", "1|1.10 ; 2|2.25 ; 3|NULL ; 4|4.00 ; 5|0.05 ; 6|6.50 ; 7|7.75"},
	{"SELECT W.id, CAST((SELECT W.d) AS varchar(20)) AS v FROM W", "1|1.10 ; 2|2.25 ; 3|NULL ; 4|4.00 ; 5|0.05 ; 6|6.50 ; 7|7.75"},
	{"SELECT W.id, STR((SELECT W.d), 8, 3) AS v FROM W", "1|   1.100 ; 2|   2.250 ; 3|NULL ; 4|   4.000 ; 5|   0.050 ; 6|   6.500 ; 7|   7.750"},
	{"SELECT W.id, ROUND((SELECT W.d), 1) AS v FROM W", "1|1.10 ; 2|2.30 ; 3|NULL ; 4|4.00 ; 5|0.10 ; 6|6.50 ; 7|7.80"},
	{"SELECT W.id, (SELECT W.d) / 3 AS v FROM W", "1|0.366666 ; 2|0.750000 ; 3|NULL ; 4|1.333333 ; 5|0.016666 ; 6|2.166666 ; 7|2.583333"},
	{"SELECT W.id, (SELECT W.d) + (SELECT W.x) AS v FROM W", "1|11.10 ; 2|22.25 ; 3|NULL ; 4|44.00 ; 5|5.05 ; 6|NULL ; 7|22.75"},
	{"SELECT W.g, (SELECT MAX(T.x) FROM T WHERE T.g = W.g) AS m FROM W GROUP BY W.g", "a|40 ; b|15"},
	{"SELECT W.g, (SELECT MAX(T.x) FROM T WHERE T.g = W.g) + COUNT(*) AS m FROM W GROUP BY W.g", "a|44 ; b|18"},
	{"SELECT W.g, COUNT(*) AS c, (SELECT CAST(W.g AS varchar(4))) AS m FROM W GROUP BY W.g", "a|4|a ; b|3|b"},
	{"SELECT W.id, W.dt, (SELECT W.dt) AS v FROM W", "1|2026-03-01|2026-03-01 ; 2|2026-03-05|2026-03-05 ; 3|2026-03-03|2026-03-03 ; 4|NULL|NULL ; 5|2026-03-09|2026-03-09 ; 6|2026-03-02|2026-03-02 ; 7|2026-03-04|2026-03-04"},
	{"SELECT d.id, (SELECT d.dt) AS v FROM (SELECT id, dt FROM W) d", "1|2026-03-01 ; 2|2026-03-05 ; 3|2026-03-03 ; 4|NULL ; 5|2026-03-09 ; 6|2026-03-02 ; 7|2026-03-04"},
	{"SELECT DISTINCT (SELECT W.dt) AS v FROM W", "2026-03-01 ; 2026-03-02 ; 2026-03-03 ; 2026-03-04 ; 2026-03-05 ; 2026-03-09 ; NULL"},
	{"SELECT TOP 3 W.id, (SELECT W.d * 2) AS v FROM W ORDER BY W.id", "1|2.20 ; 2|4.50 ; 3|NULL"},
	{"SELECT W.id, (SELECT W.d * 2) AS v FROM W ORDER BY (SELECT W.d * 2) DESC, W.id", "1|2.20 ; 2|4.50 ; 3|NULL ; 4|8.00 ; 5|0.10 ; 6|13.00 ; 7|15.50"},
	{"SELECT W.id, (SELECT W.dt) AS v FROM W UNION ALL SELECT W.id, CAST('2000-01-01' AS date) FROM W", "1|2000-01-01 ; 1|2026-03-01 ; 2|2000-01-01 ; 2|2026-03-05 ; 3|2000-01-01 ; 3|2026-03-03 ; 4|2000-01-01 ; 4|NULL ; 5|2000-01-01 ; 5|2026-03-09 ; 6|2000-01-01 ; 6|2026-03-02 ; 7|2000-01-01 ; 7|2026-03-04"},
	{"SELECT W.id, X.id AS xid, (SELECT W.dt) AS v, (SELECT MAX(T.x) FROM T WHERE T.id = X.id) AS m FROM W JOIN (VALUES (1,'a',10),(2,'a',20),(3,'a',20),(4,'a',40),(5,'b',5),(6,'b',NULL),(7,'b',15)) AS X(id,g,x) ON X.id = W.id", "1|1|2026-03-01|10 ; 2|2|2026-03-05|20 ; 3|3|2026-03-03|20 ; 4|4|NULL|40 ; 5|5|2026-03-09|5 ; 6|6|2026-03-02|NULL ; 7|7|2026-03-04|15"},
	{"SELECT W.id, (SELECT W.dt) AS v, (SELECT X.x + 1) AS w FROM W CROSS JOIN (VALUES (1,'a',10),(2,'a',20),(3,'a',20),(4,'a',40),(5,'b',5),(6,'b',NULL),(7,'b',15)) AS X(id,g,x) WHERE X.id = 1", "1|2026-03-01|11 ; 2|2026-03-05|11 ; 3|2026-03-03|11 ; 4|NULL|11 ; 5|2026-03-09|11 ; 6|2026-03-02|11 ; 7|2026-03-04|11"},
}

func TestAScalarSubSelectHasTheTypeOfItsColumn(t *testing.T) {
	for _, c := range subSelectTypes {
		rs, err := runTyped(subSelectSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		var got []string
		for _, col := range rs {
			got = append(got, sqlTypeText(col.Type))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, strings.Join(got, " "), c.want)
		}
	}
}

func TestAScalarSubSelectAnswersAsSQLServerDoesIt(t *testing.T) {
	for _, c := range subSelectTypedAnswers {
		rows, err := runToError(subSelectSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := sortedRows(rowText(rows)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAScalarSubSelectOfAnotherTypeIsRefusedAsSQLServerRefusesIt(t *testing.T) {
	for _, c := range subSelectTypedErrors {
		_, err := runToError(subSelectSQL(c.sql))
		if err == nil {
			t.Errorf("%s: no error, want %s", c.sql, c.want)
			continue
		}
		if got := errorSequence(err); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// SQL Server describes the column of a scalar sub-select as nullable, whatever it answers.
func TestAScalarSubSelectColumnIsNullable(t *testing.T) {
	for _, sql := range []string{
		"SELECT (SELECT 5) FROM W",
		"SELECT (SELECT COUNT(*) FROM T) FROM W",
		"SELECT (SELECT NULL) FROM W",
		"SELECT (SELECT W.id) FROM W",
		"SELECT (SELECT W.x * 1000) FROM W",
		"SELECT (SELECT COUNT(*) FROM T WHERE T.g = W.g) FROM W",
	} {
		cols, err := runTyped(subSelectSQL(sql))
		if err != nil {
			t.Errorf("%s: %v", sql, err)
			continue
		}
		if !cols[0].Type.Nullable {
			t.Errorf("%s: column is not nullable", sql)
		}
	}
}

// The type of a correlated sub-select is read from the sub-query run for no row, so a backend gives it no row of its table for a statement whose outer rows are none.
func TestTheTypeOfACorrelatedSubSelectReadsNoRowOfTheBackend(t *testing.T) {
	nexts := 0
	rs, err := engine.Query(context.Background(), countingScan{inmem.New(), &nexts}, "SELECT o.id, (SELECT MAX(u.id) FROM users u WHERE u.name = o.name) AS m, (SELECT COUNT(*) FROM users u WHERE u.name = o.name) AS c, (SELECT u.id FROM users u WHERE u.name = o.name UNION SELECT u.id FROM users u WHERE u.id = 1) AS s FROM (SELECT TOP 0 id, name FROM users) o")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	n := len(collect(t, rs))
	if nexts != 0 || n != 0 {
		t.Errorf("%d reads of the backend and %d rows, want none of either", nexts, n)
	}
	if got := sqlTypeText(cols[1].Type) + " " + sqlTypeText(cols[2].Type) + " " + sqlTypeText(cols[3].Type); got != "bigint int bigint" {
		t.Errorf("types %s, want bigint int bigint", got)
	}
}

// A backend that counts the rows it reads and the aggregates it is asked for.
type probeCounter struct {
	*inmem.Backend
	nexts *int
	aggs  *int
}

func (c probeCounter) Capabilities() tds.Caps {
	caps := c.Backend.Capabilities()
	caps.Aggregate = true
	return caps
}

func (c probeCounter) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	rs, err := c.Backend.Scan(ctx, q)
	if err != nil {
		return nil, err
	}
	return countedRows{rs, c.nexts}, nil
}

func (c probeCounter) Aggregate(context.Context, *tds.Query) (tds.Rows, error) {
	*c.aggs++
	return nil, tds.ErrAggregateUnsupported
}

// The sub-queries inside the sub-select (a nested sub-select, a derived table, a join, an IN or an EXISTS in its WHERE, a set operation, an aggregate a backend could answer) are run for no row as well: the probe reads no row and asks for no aggregate.
func TestTheTypeOfACorrelatedSubSelectReadsNothingInTheQueriesInsideIt(t *testing.T) {
	const outer = " FROM (SELECT TOP 0 id, name FROM users) o"
	cases := []struct{ item, want string }{
		{"(SELECT (SELECT MAX(u.id) FROM users u WHERE u.name = o.name))", "bigint"},
		{"(SELECT MAX(d.id) FROM (SELECT u.id FROM users u WHERE u.name = o.name) d)", "bigint"},
		{"(SELECT MAX(a.id) FROM users a JOIN users b ON b.id = a.id WHERE a.name = o.name)", "bigint"},
		{"(SELECT MAX(a.id) FROM users a LEFT JOIN users b ON b.id = a.id WHERE a.name = o.name)", "bigint"},
		{"(SELECT MAX(u.id) FROM users u WHERE u.id IN (SELECT id FROM users) AND u.name = o.name)", "bigint"},
		{"(SELECT MAX(u.id) FROM users u WHERE EXISTS (SELECT 1 FROM users v WHERE v.id = u.id) AND u.name = o.name)", "bigint"},
		{"(SELECT MAX(u.id) FROM users u WHERE u.id = (SELECT MAX(v.id) FROM users v) AND u.name = o.name)", "bigint"},
		{"(SELECT COUNT(*) FROM users u WHERE u.name = o.name)", "int"},
		{"(SELECT MAX(u.id) FROM users u WHERE u.name = o.name UNION ALL SELECT MAX(v.id) FROM users v)", "bigint"},
		{"(SELECT MAX(u.id) + (SELECT COUNT(*) FROM users v) FROM users u WHERE u.name = o.name)", "bigint"},
	}
	for _, c := range cases {
		nexts, aggs := 0, 0
		rs, err := engine.Query(context.Background(), probeCounter{inmem.New(), &nexts, &aggs}, "SELECT o.id, "+c.item+" AS v"+outer)
		if err != nil {
			t.Errorf("%s: %v", c.item, err)
			continue
		}
		cols := rs.Columns()
		n := len(collect(t, rs))
		if nexts != 0 || aggs != 0 || n != 0 {
			t.Errorf("%s: %d reads, %d aggregates and %d rows, want none of the three", c.item, nexts, aggs, n)
		}
		if got := sqlTypeText(cols[1].Type); got != c.want {
			t.Errorf("%s: type %s, want %s", c.item, got, c.want)
		}
	}
}
