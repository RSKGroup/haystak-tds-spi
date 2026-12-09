// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// STRING_AGG takes no DISTINCT (1560): SQL Server reads the DISTINCT as no part of the call, so the comma that follows the one argument is Msg 102 near it and the call of one argument is Msg 313, whatever the argument, the separator, the clause after the call or the place of the call (a select list, an expression, a HAVING, an ORDER BY, a sub-select, a derived table). Each answer is SQL Server 2022's over the rows of lazyProjectionSetup (W); the last rows are the calls that were right and stay so.
var stringAggDistinctCases = []struct{ sql, want string }{
	{"SELECT STRING_AGG(DISTINCT t, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT Id, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(distinct t, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t,',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, N',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, '') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, NULL) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT (t), ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT CAST(Id AS varchar(5)), ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT CONCAT(t, 'a'), ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT 'a' + t, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT 1, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT NULL, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, t) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, ',', 1) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, 'a', 'b') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, ',') AS s FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, ',') WITHIN GROUP (ORDER BY t) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, ',') OVER (PARTITION BY Id) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT Id, STRING_AGG(DISTINCT t, ',') FROM W GROUP BY Id", "102 Incorrect syntax near ','."},
	{"SELECT UPPER(STRING_AGG(DISTINCT t, ',')) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT 1 + LEN(STRING_AGG(DISTINCT t, ',')) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, ',') + 'x' FROM W", "102 Incorrect syntax near ','."},
	{"SELECT 'x' + STRING_AGG(DISTINCT t, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT CAST(STRING_AGG(DISTINCT t, ',') AS varchar(10)) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT (SELECT STRING_AGG(DISTINCT t, ',') FROM W)", "102 Incorrect syntax near ','."},
	{"SELECT * FROM (SELECT STRING_AGG(DISTINCT t, ',') AS s FROM W) x", "102 Incorrect syntax near ','."},
	{"SELECT 1 WHERE (SELECT STRING_AGG(DISTINCT t, ',') FROM W) IS NOT NULL", "102 Incorrect syntax near ','."},
	{"SELECT Id FROM W GROUP BY Id HAVING STRING_AGG(DISTINCT t, ',') > 'a'", "102 Incorrect syntax near ','."},
	{"SELECT Id FROM W ORDER BY STRING_AGG(DISTINCT t, ',')", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, ',') FROM nosuchtable", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT nosuchcol, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, ',') FROM W WHERE 1 = 0", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t, ','), 1/0 FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT t) FROM W", "313 An insufficient number of arguments were supplied for the procedure or function string_agg."},
	{"SELECT STRING_AGG(DISTINCT t) FROM W WHERE 1 = 0", "313 An insufficient number of arguments were supplied for the procedure or function string_agg."},
	{"SELECT STRING_AGG(DISTINCT 1) FROM W", "313 An insufficient number of arguments were supplied for the procedure or function string_agg."},
	{"SELECT STRING_AGG(DISTINCT CONCAT(t, 'a')) FROM W", "313 An insufficient number of arguments were supplied for the procedure or function string_agg."},
	{"SELECT STRING_AGG(DISTINCT t) AS s FROM W", "313 An insufficient number of arguments were supplied for the procedure or function string_agg."},
	{"SELECT UPPER(STRING_AGG(DISTINCT t)) FROM W", "313 An insufficient number of arguments were supplied for the procedure or function string_agg."},
	{"SELECT Id FROM W GROUP BY Id HAVING STRING_AGG(DISTINCT t) > 'a'", "313 An insufficient number of arguments were supplied for the procedure or function string_agg."},
	{"SELECT STRING_AGG(DISTINCT t), 1/0 FROM W", "313 An insufficient number of arguments were supplied for the procedure or function string_agg."},
	{"SELECT STRING_AGG(DISTINCT t) WITHIN GROUP (ORDER BY t) FROM W", "102 Incorrect syntax near 'WITHIN'."},
	{"SELECT STRING_AGG(DISTINCT t FROM W", "156 Incorrect syntax near the keyword 'FROM'."},
	{"SELECT STRING_AGG(DISTINCT t ,", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT * , ',') FROM W", "102 Incorrect syntax near '*'."},
	{"SELECT STRING_AGG(DISTINCT, ',') FROM W", "102 Incorrect syntax near ','."},
	{"SELECT STRING_AGG(DISTINCT) FROM W", "102 Incorrect syntax near ')'."},
	{"SELECT STRING_AGG(t, ',') FROM W", "10,20,x,40,50,60,70,80"},
	{"SELECT STRING_AGG(Id, ',') WITHIN GROUP (ORDER BY Id DESC) FROM W", "8,7,6,5,4,3,2,1"},
	{"SELECT COUNT(DISTINCT t) FROM W", "8"},
	{"SELECT COUNT(DISTINCT t), STRING_AGG(t, ',') FROM W", "8|10,20,x,40,50,60,70,80"},
	{"SELECT SUM(DISTINCT Id) FROM W", "36"},
	{"SELECT 1 + COUNT(DISTINCT t) FROM W", "9"},
	{"SELECT Id FROM W GROUP BY Id HAVING COUNT(DISTINCT t) > 0", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
	{"SELECT SUM(DISTINCT Id) + 1 FROM W", "37"},
	{"SELECT UPPER(STRING_AGG(t, ',')) FROM W", "10,20,X,40,50,60,70,80"},
	{"SELECT 1 + LEN(STRING_AGG(t, ',')) FROM W", "23"},
	{"SELECT Id FROM W GROUP BY Id HAVING STRING_AGG(t, ',') > 'a'", "3"},
	{"SELECT STRING_AGG(t) FROM W", "174 The STRING_AGG function requires 2 argument(s)."},
	{"SELECT UPPER(STRING_AGG(t)) FROM W", "174 The STRING_AGG function requires 2 argument(s)."},
	{"SELECT UPPER(STRING_AGG(DISTINCT t, ',', 1)) FROM W", "102 Incorrect syntax near ','."},
	{"SELECT UPPER(STRING_AGG(DISTINCT t ,", "102 Incorrect syntax near ','."},
	{"SELECT UPPER(STRING_AGG(DISTINCT t) FROM W", "102 Incorrect syntax near 'W'."},
}

func TestStringAggTakesNoDistinct(t *testing.T) {
	b := storedFixture(t, lazyProjectionSetup...)
	for _, c := range stringAggDistinctCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
