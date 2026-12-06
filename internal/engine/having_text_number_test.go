// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A text beside the value of an aggregate in a HAVING is read as a number of the aggregate's type, as it is beside a column: a text that is no number is Msg 245 or 8114 where a group reaches it (1332). Each answer is SQL Server 2022's for the same rows; where SQL Server sends rows and then the error, the answer here is the error.
var havingTextSetup = []string{
	"CREATE TABLE T3 (Id INT, x INT, b BIGINT, f FLOAT, d DECIMAL(9,2), g VARCHAR(10), u NVARCHAR(10))",
	"INSERT INTO T3 (Id, x, b, f, d, g, u) VALUES (1, 1, 1, 1.0, 1.00, '1', N'1')",
	"INSERT INTO T3 (Id, x, b, f, d, g, u) VALUES (2, 2, 2, 2.0, 2.00, 'x', N'x')",
	"INSERT INTO T3 (Id, x, b, f, d, g, u) VALUES (3, 3, 3, 3.0, 3.00, '3', N'3')",
	"INSERT INTO T3 (Id, x, b, f, d, g, u) VALUES (4, NULL, NULL, NULL, NULL, '4', N'4')",
	"CREATE TABLE N3 (Id INT, x INT, g VARCHAR(10))",
	"INSERT INTO N3 (Id, x, g) VALUES (1, 1, '1')",
	"INSERT INTO N3 (Id, x, g) VALUES (2, 2, '2')",
	"INSERT INTO N3 (Id, x, g) VALUES (3, 5, '5')",
	"INSERT INTO N3 (Id, x, g) VALUES (4, NULL, NULL)",
}

var havingTextCases = []struct{ sql, want string }{
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) = g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING g = MAX(x) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) < g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) <> g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) >= g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) IN (g, 1) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) NOT IN (g, 1) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) BETWEEN 1 AND g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) = 'x' ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) = N'x' ORDER BY g", "245 Conversion failed when converting the nvarchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) IN ('1', 'x') ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) BETWEEN '1' AND 'x' ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, COUNT(*) FROM T3 GROUP BY g HAVING COUNT(*) = g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, COUNT(*) FROM T3 GROUP BY g HAVING COUNT(*) = 'x' ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, COUNT(x) FROM T3 GROUP BY g HAVING COUNT(x) > g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, SUM(x) FROM T3 GROUP BY g HAVING SUM(x) = g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, AVG(x) FROM T3 GROUP BY g HAVING AVG(x) = g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MIN(x) FROM T3 GROUP BY g HAVING MIN(x) = g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(b) FROM T3 GROUP BY g HAVING MAX(b) = g ORDER BY g", "8114 Error converting data type varchar to bigint."},
	{"SELECT g, MAX(f) FROM T3 GROUP BY g HAVING MAX(f) = g ORDER BY g", "8114 Error converting data type varchar to float."},
	{"SELECT g, MAX(d) FROM T3 GROUP BY g HAVING MAX(d) = g ORDER BY g", "8114 Error converting data type varchar to numeric."},
	{"SELECT g, SUM(b) FROM T3 GROUP BY g HAVING SUM(b) = g ORDER BY g", "8114 Error converting data type varchar to bigint."},
	{"SELECT g, SUM(f) FROM T3 GROUP BY g HAVING SUM(f) = g ORDER BY g", "8114 Error converting data type varchar to float."},
	{"SELECT g, SUM(d) FROM T3 GROUP BY g HAVING SUM(d) = g ORDER BY g", "8114 Error converting data type varchar to numeric."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) + 1 = g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT COUNT(*) FROM T3 HAVING COUNT(*) = 'x'", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT COUNT(*) FROM T3 HAVING COUNT(*) = '4'", "4"},
	{"SELECT COUNT(*) FROM T3 HAVING MAX(x) = MAX(g)", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT COUNT(*) FROM T3 WHERE 1 = 0 HAVING COUNT(*) = 'x'", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g FROM T3 WHERE 1 = 0 GROUP BY g HAVING COUNT(*) = 'x'", ""},
	{"SELECT g, MAX(g) FROM T3 GROUP BY g HAVING MIN(g) IN (1, 2) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(g) = 5 ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 WHERE Id <> 2 GROUP BY g HAVING MAX(x) = g ORDER BY g", "1|1 ; 3|3"},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) = '3' ORDER BY g", "3|3"},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) > '1' AND g <> 'x' ORDER BY g", "3|3"},
	{"SELECT g, MAX(x) FROM T3 WHERE g <> 'x' GROUP BY g HAVING MAX(x) IN ('1', '3') ORDER BY g", "1|1 ; 3|3"},
	{"SELECT g, COUNT(*) FROM T3 GROUP BY g HAVING COUNT(*) = '1' ORDER BY g", "1|1 ; 3|1 ; 4|1 ; x|1"},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) = CAST(g AS int) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g FROM T3 GROUP BY g HAVING SUM(x) = '2.5' ORDER BY g", "245 Conversion failed when converting the varchar value '2.5' to data type int."},
	{"SELECT g FROM T3 GROUP BY g HAVING SUM(x) = 2.5 ORDER BY g", ""},
	{"SELECT g, MAX(x) FROM N3 GROUP BY g HAVING MAX(x) = g ORDER BY g", "1|1 ; 2|2 ; 5|5"},
	{"SELECT g, MAX(x) FROM N3 GROUP BY g HAVING MAX(x) <> g ORDER BY g", ""},
	{"SELECT g, MAX(x) FROM N3 GROUP BY g HAVING MAX(x) IN (g, 7) ORDER BY g", "1|1 ; 2|2 ; 5|5"},
	{"SELECT g, MAX(x) FROM N3 GROUP BY g HAVING MAX(x) + 1 = g ORDER BY g", ""},
	{"SELECT x, MAX(g) FROM N3 GROUP BY x HAVING MAX(g) = x ORDER BY x", "1|1 ; 2|2 ; 5|5"},
	{"SELECT x, MAX(g) FROM N3 GROUP BY x HAVING MAX(g) > x ORDER BY x", ""},
	{"SELECT g, COUNT(*) FROM N3 GROUP BY g HAVING COUNT(*) = g ORDER BY g", "1|1"},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) = g AND g = '1' ORDER BY g", "1|1"},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING g = '1' AND MAX(x) = g ORDER BY g", "1|1"},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) = g OR g = '1' ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING g = '1' OR MAX(x) = g ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING g IN (1, 3) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING g IN ('1', '3') ORDER BY g", "1|1 ; 3|3"},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING g = 1 ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING g > 0 ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING g IN (1, 3) AND MAX(x) > 0 ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g, MAX(x) FROM T3 GROUP BY g HAVING MAX(x) > 0 AND g IN (1, 3) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT COUNT(*) FROM T3 HAVING COUNT(*) = ANY (SELECT g FROM T3)", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT COUNT(*) FROM T3 HAVING COUNT(*) > ALL (SELECT g FROM T3)", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT COUNT(*) FROM T3 HAVING COUNT(*) = ANY (SELECT g FROM N3)", ""},
	{"SELECT COUNT(*) FROM T3 HAVING COUNT(*) > ALL (SELECT g FROM N3 WHERE g IS NOT NULL)", ""},
	{"SELECT g FROM T3 GROUP BY g HAVING MAX(x) = ANY (SELECT g FROM N3) ORDER BY g", "1 ; x"},
	{"SELECT g FROM T3 GROUP BY g HAVING MAX(x) IN (SELECT g FROM N3) ORDER BY g", "1 ; x"},
	{"SELECT g FROM T3 GROUP BY g HAVING MAX(x) IN (SELECT g FROM T3) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g FROM T3 GROUP BY g HAVING MAX(g) IN (SELECT x FROM T3) ORDER BY g", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT g FROM N3 GROUP BY g HAVING MAX(g) IN (SELECT x FROM T3) ORDER BY g", "1 ; 2"},
	{"SELECT g FROM T3 WHERE g <> 'x' GROUP BY g HAVING MAX(x) IN (SELECT g FROM N3) ORDER BY g", "1"},
}

func TestATextBesideAnAggregateInAHavingIsReadAsThatNumber(t *testing.T) {
	b := storedFixture(t, havingTextSetup...)
	for _, c := range havingTextCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// A text column beside a number stops the statement with Msg 245 (8114 for another number type) at the first value that is no number, in a WHERE, an IN list and a join condition, and answers where no such value reaches the comparison (1497, 1332). Each answer is SQL Server 2022's for the rows of T3 and N3; where SQL Server sends rows and then the error, the answer here is the error.
var textColumnCases = []struct{ sql, want string }{
	{"SELECT Id FROM T3 WHERE g = 5 ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE g IN (1, 2) ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE g <> 5 ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE g > 5 ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE 5 = g ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE g NOT IN (1, 2) ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE g BETWEEN 1 AND 5 ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE g = CAST(5 AS bigint) ORDER BY Id", "8114 Error converting data type varchar to bigint."},
	{"SELECT Id FROM T3 WHERE g = CAST(5 AS float) ORDER BY Id", "8114 Error converting data type varchar to float."},
	{"SELECT Id FROM T3 WHERE g = CAST(5 AS decimal(5,2)) ORDER BY Id", "8114 Error converting data type varchar to numeric."},
	{"SELECT Id FROM T3 WHERE g = CAST(1 AS bit) ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type bit."},
	{"SELECT Id FROM T3 WHERE Id = 1 AND g = 5", ""},
	{"SELECT Id FROM T3 WHERE Id <> 2 AND g IN (1, 3) ORDER BY Id", "1 ; 3"},
	{"SELECT Id FROM T3 WHERE x = g ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT T3.Id FROM T3 JOIN N3 ON T3.x = N3.g ORDER BY T3.Id", "1 ; 2"},
	{"SELECT T3.Id FROM T3 JOIN N3 ON N3.g = T3.x ORDER BY T3.Id", "1 ; 2"},
	{"SELECT T3.Id FROM T3 LEFT JOIN N3 ON T3.x = N3.g ORDER BY T3.Id", "1 ; 2 ; 3 ; 4"},
	{"SELECT T3.Id FROM T3 JOIN N3 ON T3.g = N3.x ORDER BY T3.Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT T3.Id FROM T3 JOIN N3 ON N3.x = T3.g ORDER BY T3.Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT T3.Id FROM T3 LEFT JOIN N3 ON T3.g = N3.x ORDER BY T3.Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT T3.Id FROM T3 JOIN T3 t ON T3.x = t.g ORDER BY T3.Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT T3.Id FROM T3 JOIN T3 t ON T3.b = t.g ORDER BY T3.Id", "8114 Error converting data type varchar to bigint."},
	{"SELECT T3.Id FROM T3 JOIN T3 t ON T3.f = t.g ORDER BY T3.Id", "8114 Error converting data type varchar to float."},
	{"SELECT T3.Id FROM T3 JOIN N3 ON T3.Id = N3.x AND T3.g = N3.x ORDER BY T3.Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE x IN (N'x') ORDER BY Id", "245 Conversion failed when converting the nvarchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE x IN (N'1', N'x') ORDER BY Id", "245 Conversion failed when converting the nvarchar value 'x' to data type int."},
	{"SELECT Id FROM T3 WHERE x IN (N'1', 3) ORDER BY Id", "1 ; 3"},
	{"SELECT Id FROM T3 WHERE x IN (N'1', N'3') ORDER BY Id", "1 ; 3"},
	{"SELECT Id FROM T3 WHERE b IN (N'x') ORDER BY Id", "8114 Error converting data type nvarchar to bigint."},
	{"SELECT Id FROM T3 WHERE f IN (N'x') ORDER BY Id", "8114 Error converting data type nvarchar to float."},
	{"SELECT Id FROM T3 WHERE g IN (N'x', 1) ORDER BY Id", "245 Conversion failed when converting the varchar value 'x' to data type int."},
}

func TestATextColumnBesideANumberIsReadAsThatNumber(t *testing.T) {
	b := storedFixture(t, havingTextSetup...)
	for _, c := range textColumnCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
