// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A CATCH reads an engine error under the number, severity and state SQL Server gives it, not under 50000 (1536). Each answer is SQL Server 2022's for the same batch over the rows of outerBareSetup.
var caughtErrorCases = []struct{ sql, want string }{
	{"BEGIN TRY EXEC ('SELECT * FROM nosuchx') END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st, ERROR_MESSAGE() AS m END CATCH", "208|16|1|Invalid object name 'nosuchx'."},
	{"BEGIN TRY SELECT 1/0 AS a END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st, ERROR_MESSAGE() AS m END CATCH", "8134|16|1|Divide by zero error encountered."},
	{"BEGIN TRY SELECT CAST('x' AS int) AS a END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st END CATCH", "245|16|1"},
	{"BEGIN TRY SELECT CAST(300 AS tinyint) AS a END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st END CATCH", "220|16|2"},
	{"BEGIN TRY SELECT 'a' + 1 AS a END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st END CATCH", "245|16|1"},
	{"BEGIN TRY EXEC nosuchproc END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st, ERROR_MESSAGE() AS m END CATCH", "2812|16|62|Could not find stored procedure 'nosuchproc'."},
	{"BEGIN TRY EXEC ('SELECT * FROM D WHERE nosuchcol = 1') END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st END CATCH", "207|16|1"},
	{"BEGIN TRY THROW 50001, 'boom', 7 END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st, ERROR_MESSAGE() AS m END CATCH", "50001|16|7|boom"},
	{"BEGIN TRY RAISERROR('x', 11, 3) END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st, ERROR_MESSAGE() AS m END CATCH", "50000|11|3|x"},
	{"BEGIN TRY SELECT 1/0 AS a END TRY BEGIN CATCH BEGIN TRY SELECT CAST('x' AS int) AS a END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n END CATCH; SELECT ERROR_NUMBER() AS m END CATCH", "245 ; 8134"},
	{"BEGIN TRY SELECT 1/0 AS a END TRY BEGIN CATCH IF ERROR_NUMBER() = 8134 SELECT 'divide' AS r ELSE SELECT 'other' AS r END CATCH", "divide"},
	{"BEGIN TRY SELECT 1/0 AS a END TRY BEGIN CATCH IF ERROR_SEVERITY() = 16 AND ERROR_STATE() = 1 SELECT 'plain' AS r ELSE SELECT 'other' AS r END CATCH", "plain"},
}

func TestACatchReadsTheNumberSeverityAndStateOfAnEngineError(t *testing.T) {
	s := engine.NewSession(storedFixture(t, outerBareSetup...), "master")
	for _, c := range caughtErrorCases {
		if got := dropAnswer(s, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
