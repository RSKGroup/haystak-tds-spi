// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

// Each answer is SQL Server 2022's for the same batch of the same connection (login database t408db), as a driver reads it; the message 5701 of a USE that works is left out (the gateway sends the context change as the ENVCHANGE alone).
var useGrid = []nameGridCase{
	{"u1560_h1", []nameGridStep{
		{"USE nosuchdb", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
	}},
	{"u1560_h2", []nameGridStep{
		{"SELECT 1 AS a; USE nosuchdb; SELECT 2 AS b", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
	}},
	{"u1560_h3", []nameGridStep{
		{"BEGIN TRAN", ""},
		{"USE nosuchdb", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT @@TRANCOUNT AS n", "ROWS[0] | AFF 1"},
		{"ROLLBACK", "ERR 3903 s1 c16 The ROLLBACK TRANSACTION request has no corresponding BEGIN TRANSACTION."},
	}},
	{"u1560_h4", []nameGridStep{
		{"BEGIN TRY USE nosuchdb END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n END CATCH", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT 3 AS c", "ROWS[3] | AFF 1"},
	}},
	{"u1560_h5", []nameGridStep{
		{"IF 1 = 1 USE nosuchdb; SELECT 2 AS b", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
	}},
	{"u1560_h6", []nameGridStep{
		{"EXEC('USE nosuchdb'); SELECT 2 AS b", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
	}},
	{"u1560_h7", []nameGridStep{
		{"USE master; SELECT DB_NAME() AS d", "ROWS[master] | AFF 1"},
		{"USE t408db", ""},
		{"SELECT DB_NAME() AS d", "ROWS[t408db] | AFF 1"},
	}},
	{"u1560_h8", []nameGridStep{
		{"USE [nosuchdb]", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"USE [no such db]", "ERR 911 s1 c16 Database 'no such db' does not exist. Make sure that the name is entered correctly."},
		{"USE NOSUCHDB", "ERR 911 s1 c16 Database 'NOSUCHDB' does not exist. Make sure that the name is entered correctly."},
	}},
	{"u1560_h9", []nameGridStep{
		{"BEGIN TRAN; USE nosuchdb; SELECT @@TRANCOUNT AS n", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT @@TRANCOUNT AS n", "ROWS[0] | AFF 1"},
	}},
	{"u1560_h10", []nameGridStep{
		{"SELECT 1 AS a; USE nosuchdb", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT DB_NAME() AS d", "ROWS[t408db] | AFF 1"},
	}},
	{"u1560_h12", []nameGridStep{
		{"USE tempdb; SELECT DB_NAME() AS d", "ROWS[tempdb] | AFF 1"},
		{"USE t408db", ""},
	}},
	{"u1560_h13", []nameGridStep{
		{"BEGIN TRAN", ""},
		{"SELECT @@TRANCOUNT AS n", "ROWS[1] | AFF 1"},
		{"USE nosuchdb", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT @@TRANCOUNT AS n, @@ERROR AS e", "ROWS[0|911] | AFF 1"},
	}},
	{"u1560_h14", []nameGridStep{
		{"USE nosuchdb; SELECT @@ERROR AS e", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT @@ERROR AS e", "ROWS[911] | AFF 1"},
	}},
	{"u1560_i1", []nameGridStep{
		{"BEGIN TRY EXEC('USE nosuchdb') END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n END CATCH", "ROWS[911] | AFF 1"},
	}},
	{"u1560_i2", []nameGridStep{
		{"EXEC('SELECT 1 AS a; USE nosuchdb; SELECT 2 AS b')", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
	}},
	{"u1560_i3", []nameGridStep{
		{"EXEC sp_executesql N'USE nosuchdb'", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT DB_NAME() AS d", "ROWS[t408db] | AFF 1"},
	}},
	{"u1560_i4", []nameGridStep{
		{"USE master", ""},
		{"USE t408db", ""},
		{"SELECT DB_NAME() AS d", "ROWS[t408db] | AFF 1"},
	}},
	{"u1560_i5", []nameGridStep{
		{"BEGIN TRAN", ""},
		{"EXEC('USE nosuchdb')", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT @@TRANCOUNT AS n", "ROWS[0] | AFF 1"},
	}},
	{"u1560_i6", []nameGridStep{
		{"BEGIN TRAN", ""},
		{"SELECT 1 AS a; USE nosuchdb", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT @@TRANCOUNT AS n", "ROWS[0] | AFF 1"},
	}},
	{"u1560_i7", []nameGridStep{
		{"DECLARE @i int = 1; WHILE @i < 3 BEGIN SELECT @i AS i; SET @i += 1; USE nosuchdb END", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
	}},
	{"u1560_i8", []nameGridStep{
		{"BEGIN TRY SELECT 1 AS a; USE nosuchdb END TRY BEGIN CATCH SELECT 9 AS c END CATCH", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
	}},
	{"u1560_i9", []nameGridStep{
		{"CREATE TABLE #u (a int)", ""},
		{"INSERT #u VALUES (1)", "AFF 1"},
		{"BEGIN TRAN; INSERT #u VALUES (2)", "AFF 1"},
		{"USE nosuchdb", "ERR 911 s1 c16 Database 'nosuchdb' does not exist. Make sure that the name is entered correctly."},
		{"SELECT COUNT(*) AS c FROM #u", "ROWS[1] | AFF 1"},
	}},
}
