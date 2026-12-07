// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

// Each answer is SQL Server 2022's after a batch that carries the reset-connection bit; the step --RESET resets the session before the batch that follows it.
var sessionResetCases = []sessionCase{
	{"reset_tables", []sessionStep{
		{"1", "CREATE TABLE #r1 (a int); INSERT #r1 VALUES (1); CREATE TABLE ##rg (a int); INSERT ##rg VALUES (1)", "(no rows)"},
		{"1", "SELECT a FROM #r1", "1"},
		{"1", "--RESET", ""},
		{"1", "SELECT a FROM #r1", "208 Invalid object name '#r1'."},
		{"1", "SELECT a FROM ##rg", "208 Invalid object name '##rg'."},
		{"1", "CREATE TABLE #r1 (a int); INSERT #r1 VALUES (5); SELECT a FROM #r1", "5"},
	}},
	{"reset_carrying_batch", []sessionStep{
		{"1", "CREATE TABLE #r2 (a int); INSERT #r2 VALUES (2); SET ROWCOUNT 1", "(no rows)"},
		{"1", "--RESET", ""},
		{"1", "CREATE TABLE #r2 (a int); INSERT #r2 VALUES (3); SELECT a FROM #r2", "3"},
		{"1", "SELECT a FROM (VALUES (1),(2),(3)) v(a)", "1 ; 2 ; 3"},
	}},
	{"reset_rowcount", []sessionStep{
		{"1", "SET ROWCOUNT 1", "(no rows)"},
		{"1", "SELECT a FROM (VALUES (1),(2),(3)) v(a)", "1"},
		{"1", "--RESET", ""},
		{"1", "SELECT a FROM (VALUES (1),(2),(3)) v(a)", "1 ; 2 ; 3"},
	}},
	{"reset_options", []sessionStep{
		{"1", "SET ANSI_WARNINGS OFF", "(no rows)"},
		{"1", "SET ARITHABORT OFF", "(no rows)"},
		{"1", "SELECT 1/0", "NULL"},
		{"1", "--RESET", ""},
		{"1", "SELECT 1/0", "8134 Divide by zero error encountered."},
		{"1", "SET ARITHABORT ON", "(no rows)"},
		{"1", "--RESET", ""},
		{"1", "SET ANSI_WARNINGS OFF", "(no rows)"},
		{"1", "SELECT 1/0", "NULL"},
		{"1", "--RESET", ""},
		{"1", "SET ANSI_WARNINGS OFF", "(no rows)"},
		{"1", "SET ARITHABORT OFF", "(no rows)"},
		{"1", "SELECT 1/0", "NULL"},
	}},
	{"reset_database", []sessionStep{
		{"1", "SELECT DB_NAME()", "t407db"},
		{"1", "USE master", "(no rows)"},
		{"1", "SELECT DB_NAME()", "master"},
		{"1", "--RESET", ""},
		{"1", "SELECT DB_NAME()", "t407db"},
	}},
	{"reset_first_batch", []sessionStep{
		{"1", "--RESET", ""},
		{"1", "CREATE TABLE #q (a int); INSERT #q VALUES (1); SELECT a FROM #q", "1"},
		{"1", "--RESET", ""},
		{"1", "SELECT a FROM #q", "208 Invalid object name '#q'."},
	}},
	{"reset_keeps_routines", []sessionStep{
		{"1", "DROP PROCEDURE IF EXISTS dbo.p8a", "(no rows)"},
		{"1", "CREATE PROCEDURE dbo.p8a AS SELECT 1 AS a", "(no rows)"},
		{"1", "CREATE TABLE #z (a int)", "(no rows)"},
		{"1", "--RESET", ""},
		{"1", "EXEC dbo.p8a", "1"},
		{"1", "SELECT a FROM #z", "208 Invalid object name '#z'."},
	}},
	{"reset_scoped", []sessionStep{
		{"1", "CREATE TABLE #c (a int); INSERT #c VALUES (1)", "(no rows)"},
		{"1", "--RESET", ""},
		{"1", "EXEC('SELECT a FROM #c')", "208 Invalid object name '#c'."},
		{"1", "EXEC('CREATE TABLE #d (a int); INSERT #d VALUES (4); SELECT a FROM #d')", "4"},
		{"1", "CREATE TABLE #d (a int); INSERT #d VALUES (6); SELECT a FROM #d", "6"},
	}},
	{"reset_row_counter", []sessionStep{
		{"1", "SELECT a FROM (VALUES (1),(2),(3)) v(a)", "1 ; 2 ; 3"},
		{"1", "SELECT @@ROWCOUNT", "3"},
		{"1", "SELECT a FROM (VALUES (1),(2),(3)) v(a)", "1 ; 2 ; 3"},
		{"1", "--RESET", ""},
		{"1", "SELECT @@ROWCOUNT", "0"},
	}},
}
