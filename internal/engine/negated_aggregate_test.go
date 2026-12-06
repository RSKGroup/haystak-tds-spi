// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A unary minus over an aggregate negates the aggregate's value, typed as the aggregate is typed, and one over a text still stops with Msg 8117 (1490). Each answer is SQL Server 2022's for the rows of outerBareSetup.
var negatedAggregateCases = []struct{ sql, want string }{
	{"SELECT -SUM(n) FROM D", "-55"},
	{"SELECT -COUNT(*) FROM D", "-5"},
	{"SELECT -COUNT(n) FROM D", "-4"},
	{"SELECT -MAX(n) FROM D", "-20"},
	{"SELECT -MIN(n) FROM D", "-5"},
	{"SELECT -AVG(n) FROM D", "-13"},
	{"SELECT -SUM(n) AS x FROM D", "-55"},
	{"SELECT -(SUM(n)) FROM D", "-55"},
	{"SELECT +SUM(n) FROM D", "55"},
	{"SELECT ~COUNT(*) FROM D", "-6"},
	{"SELECT -SUM(n) + 1 FROM D", "-54"},
	{"SELECT 1 - -SUM(n) FROM D", "56"},
	{"SELECT ABS(-SUM(n)) FROM D", "55"},
	{"SELECT -SUM(n) * 2, -COUNT(*) FROM D", "-110|-5"},
	{"SELECT s, -SUM(n) FROM D GROUP BY s ORDER BY s", "a|-15 ; b|-20 ; c|-20 ; d|NULL"},
	{"SELECT s FROM D GROUP BY s HAVING -SUM(n) < -10 ORDER BY s", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s ORDER BY -SUM(n), s", "d ; b ; c ; a"},
	{"SELECT s, -COUNT(*) FROM D GROUP BY s ORDER BY s", "a|-2 ; b|-1 ; c|-1 ; d|-1"},
	{"SELECT -SUM(n) OVER () FROM D", "-55 ; -55 ; -55 ; -55 ; -55"},
	{"SELECT -SUM(n) OVER (PARTITION BY s) FROM D ORDER BY Id", "-15 ; -20 ; -20 ; NULL ; -15"},
	{"SELECT -SUM(CAST(n AS decimal(9,2))) FROM D", "-55.00"},
	{"SELECT -SUM(CAST(n AS float)) FROM D", "-55"},
	{"SELECT -SUM(CAST(n AS bigint)) FROM D", "-55"},
	{"SELECT -SUM(n) FROM D WHERE Id > 100", "NULL"},
	{"SELECT -COUNT(*) FROM D WHERE Id > 100", "0"},
	{"SELECT -STDEV(n) FROM D", "-7.5"},
	{"SELECT -MAX(s) FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -MAX(CAST('2026-01-01' AS date)) FROM D", "8117 Operand data type date is invalid for minus operator."},
	{"SELECT -SUM(n) FROM D JOIN R ON D.Id = R.Id", "209 Ambiguous column name 'n'."},
	{"SELECT -CAST(SUM(n) AS decimal(9,2)) FROM D", "-55.00"},
	{"SELECT -(SELECT SUM(n) FROM D)", "-55"},
	{"SELECT CASE WHEN -SUM(n) < 0 THEN 1 ELSE 0 END FROM D", "1"},
	{"SELECT -SUM(DISTINCT n) FROM D", "-35"},
	{"SELECT -COUNT_BIG(*) FROM D", "-5"},
	{"SELECT -SUM(n) FROM (SELECT n FROM D) x", "-55"},
	{"SELECT -x FROM (SELECT SUM(n) AS x FROM D) q", "-55"},
	{"SELECT -MAX(n) + -MIN(n) FROM D", "-25"},
	{"SELECT -NULLIF(SUM(n), 0) FROM D", "-55"},
	{"SELECT -COALESCE(SUM(n), 0) FROM D", "-55"},
	{"SELECT -s FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -CAST(s AS varchar(3)) FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -'a'", "403 Invalid operator for data type. Operator equals minus, type equals varchar."},
	{"SELECT -LEFT(s, 1) FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -UPPER(s) FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -LEN(s) FROM D", "-1 ; -1 ; -1 ; -1 ; -1"},
	{"SELECT -MAX(s) FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -MIN(s) FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT s, -MAX(s) FROM D GROUP BY s", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -MAX(CAST(n AS bit)) FROM D", "8117 Operand data type bit is invalid for max operator."},
	{"SELECT -NULLIF(MAX(s), 'a') FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -(MAX(s) + 'x') FROM D", "8117 Operand data type varchar is invalid for minus operator."},
	{"SELECT -SUM(n) OVER (ORDER BY Id) FROM D", "-10 ; -30 ; -50 ; -50 ; -55"},
	{"SELECT -LAG(s) OVER (ORDER BY Id) FROM D", "8117 Operand data type varchar is invalid for minus operator."},
}

func TestAUnaryMinusOverAnAggregateNegatesItsValue(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range negatedAggregateCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
