// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// The plain DROP TABLE, DROP VIEW, DROP PROCEDURE and DROP FUNCTION of a name that is not there are Msg 3701 and of an object of another kind Msg 3705, and a list of names drops each one that is there and raises an error for each that is not (1536). Each answer is SQL Server 2022's over the same objects (tables tDrop and tDrop2, view vDrop, procedure pDrop, function fDrop); then is a second batch that reads what is left of them. The info message SQL Server sends for a tempdb prefix is not compared.
var dropPlainCases = []struct{ sql, want, then, wantThen string }{
	{"DROP TABLE nosuchx", "3701 Cannot drop the table 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE dbo.nosuchx", "3701 Cannot drop the table 'dbo.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE [dbo].[nosuchx]", "3701 Cannot drop the table 'dbo.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE [nosuchx]", "3701 Cannot drop the table 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE [nosuch x]", "3701 Cannot drop the table 'nosuch x', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE #nosuchx", "3701 Cannot drop the table '#nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE ##nosuchx", "3701 Cannot drop the table '##nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE tempdb..#nosuchx", "3701 Cannot drop the table '#nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE tempdb.dbo.#nosuchx", "3701 Cannot drop the table '#nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE nosuchdb.dbo.nosuchx", "3701 Cannot drop the table 'nosuchdb.dbo.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE master.dbo.nosuchx", "3701 Cannot drop the table 'master.dbo.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE dbo.tDrop.x", "3701 Cannot drop the table 'dbo.tDrop.x', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE nosch.nosuchx", "3701 Cannot drop the table 'nosch.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE nosch.tDrop", "3701 Cannot drop the table 'nosch.tDrop', because it does not exist or you do not have permission.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP TABLE sys.objects", "3701 Cannot drop the table 'sys.objects', because it does not exist or you do not have permission.", "", ""},
	{"DROP VIEW nosuchx", "3701 Cannot drop the view 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP VIEW dbo.nosuchx", "3701 Cannot drop the view 'dbo.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP VIEW [dbo].[Nosuch]", "3701 Cannot drop the view 'dbo.Nosuch', because it does not exist or you do not have permission.", "", ""},
	{"DROP VIEW #nosuchx", "3701 Cannot drop the view '#nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP VIEW nosch.x", "3701 Cannot drop the view 'nosch.x', because it does not exist or you do not have permission.", "", ""},
	{"DROP VIEW sys.objects", "3701 Cannot drop the view 'sys.objects', because it does not exist or you do not have permission.", "", ""},
	{"DROP VIEW INFORMATION_SCHEMA.TABLES", "3701 Cannot drop the view 'INFORMATION_SCHEMA.TABLES', because it does not exist or you do not have permission.", "", ""},
	{"DROP PROCEDURE nosuchx", "3701 Cannot drop the procedure 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP PROC nosuchx", "3701 Cannot drop the procedure 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP PROC dbo.nosuchx", "3701 Cannot drop the procedure 'dbo.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP PROCEDURE [dbo].[nosuchx]", "3701 Cannot drop the procedure 'dbo.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP PROCEDURE sys.sp_help", "3701 Cannot drop the procedure 'sys.sp_help', because it does not exist or you do not have permission.", "", ""},
	{"DROP FUNCTION nosuchx", "3701 Cannot drop the function 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP FUNCTION dbo.nosuchx", "3701 Cannot drop the function 'dbo.nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP VIEW tDrop", "3705 Cannot use DROP VIEW with 'tDrop' because 'tDrop' is a table. Use DROP TABLE.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP VIEW dbo.tDrop", "3705 Cannot use DROP VIEW with 'dbo.tDrop' because 'dbo.tDrop' is a table. Use DROP TABLE.", "", ""},
	{"DROP PROCEDURE tDrop", "3705 Cannot use DROP PROCEDURE with 'tDrop' because 'tDrop' is a table. Use DROP TABLE.", "", ""},
	{"DROP PROC [dbo].[tDrop]", "3705 Cannot use DROP PROCEDURE with 'dbo.tDrop' because 'dbo.tDrop' is a table. Use DROP TABLE.", "", ""},
	{"DROP FUNCTION tDrop", "3705 Cannot use DROP FUNCTION with 'tDrop' because 'tDrop' is a table. Use DROP TABLE.", "", ""},
	{"DROP TABLE vDrop", "3705 Cannot use DROP TABLE with 'vDrop' because 'vDrop' is a view. Use DROP VIEW.", "SELECT CASE WHEN OBJECT_ID('vDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP PROCEDURE vDrop", "3705 Cannot use DROP PROCEDURE with 'vDrop' because 'vDrop' is a view. Use DROP VIEW.", "", ""},
	{"DROP FUNCTION vDrop", "3705 Cannot use DROP FUNCTION with 'vDrop' because 'vDrop' is a view. Use DROP VIEW.", "", ""},
	{"DROP TABLE pDrop", "3705 Cannot use DROP TABLE with 'pDrop' because 'pDrop' is a procedure. Use DROP PROCEDURE.", "SELECT CASE WHEN OBJECT_ID('pDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP TABLE dbo.pDrop", "3705 Cannot use DROP TABLE with 'dbo.pDrop' because 'dbo.pDrop' is a procedure. Use DROP PROCEDURE.", "", ""},
	{"DROP VIEW pDrop", "3705 Cannot use DROP VIEW with 'pDrop' because 'pDrop' is a procedure. Use DROP PROCEDURE.", "", ""},
	{"DROP VIEW [dbo].[pDrop]", "3705 Cannot use DROP VIEW with 'dbo.pDrop' because 'dbo.pDrop' is a procedure. Use DROP PROCEDURE.", "", ""},
	{"DROP FUNCTION pDrop", "3705 Cannot use DROP FUNCTION with 'pDrop' because 'pDrop' is a procedure. Use DROP PROCEDURE.", "", ""},
	{"DROP TABLE fDrop", "3705 Cannot use DROP TABLE with 'fDrop' because 'fDrop' is a function. Use DROP FUNCTION.", "SELECT CASE WHEN OBJECT_ID('fDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP VIEW fDrop", "3705 Cannot use DROP VIEW with 'fDrop' because 'fDrop' is a function. Use DROP FUNCTION.", "", ""},
	{"DROP PROCEDURE fDrop", "3705 Cannot use DROP PROCEDURE with 'fDrop' because 'fDrop' is a function. Use DROP FUNCTION.", "", ""},
	{"DROP VIEW master.dbo.vDrop", "166 'DROP VIEW' does not allow specifying the database name as a prefix to the object name.", "SELECT CASE WHEN OBJECT_ID('vDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP PROCEDURE master.dbo.pDrop", "166 'DROP PROCEDURE' does not allow specifying the database name as a prefix to the object name.", "SELECT CASE WHEN OBJECT_ID('pDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP FUNCTION master.dbo.fDrop", "166 'DROP FUNCTION' does not allow specifying the database name as a prefix to the object name.", "SELECT CASE WHEN OBJECT_ID('fDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP TABLE tDrop", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE dbo.tDrop", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE [dbo].[tDrop]", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"drop table tdrop", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE tDrop;", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE tDrop -- c", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP /* c */ TABLE tDrop", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP VIEW vDrop", "", "SELECT CASE WHEN OBJECT_ID('vDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP VIEW dbo.vDrop", "", "SELECT CASE WHEN OBJECT_ID('vDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP PROCEDURE pDrop", "", "SELECT CASE WHEN OBJECT_ID('pDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP PROC dbo.pDrop", "", "SELECT CASE WHEN OBJECT_ID('pDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP PROC [dbo].[pDrop]", "", "SELECT CASE WHEN OBJECT_ID('pDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP FUNCTION fDrop", "", "SELECT CASE WHEN OBJECT_ID('fDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP FUNCTION dbo.fDrop", "", "SELECT CASE WHEN OBJECT_ID('fDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE tDrop, tDrop2", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL AND OBJECT_ID('tDrop2') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE tDrop, nosuchx", "3701 Cannot drop the table 'nosuchx', because it does not exist or you do not have permission.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE nosuchx, tDrop", "3701 Cannot drop the table 'nosuchx', because it does not exist or you do not have permission.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE nosuchx, nosuchy", "3701 Cannot drop the table 'nosuchx', because it does not exist or you do not have permission. | 3701 Cannot drop the table 'nosuchy', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE tDrop, tDrop", "3701 Cannot drop the table 'tDrop', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE nosuchx, tDrop, nosuchy", "3701 Cannot drop the table 'nosuchx', because it does not exist or you do not have permission. | 3701 Cannot drop the table 'nosuchy', because it does not exist or you do not have permission.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP VIEW vDrop, nosuchx", "3701 Cannot drop the view 'nosuchx', because it does not exist or you do not have permission.", "SELECT CASE WHEN OBJECT_ID('vDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP VIEW pDrop, vDrop", "3705 Cannot use DROP VIEW with 'pDrop' because 'pDrop' is a procedure. Use DROP PROCEDURE.", "SELECT CASE WHEN OBJECT_ID('vDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP PROCEDURE pDrop, nosuchx, tDrop", "3701 Cannot drop the procedure 'nosuchx', because it does not exist or you do not have permission. | 3705 Cannot use DROP PROCEDURE with 'tDrop' because 'tDrop' is a table. Use DROP TABLE.", "SELECT CASE WHEN OBJECT_ID('pDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE tDrop , tDrop2", "", "SELECT CASE WHEN OBJECT_ID('tDrop2') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE tDrop,tDrop2", "", "SELECT CASE WHEN OBJECT_ID('tDrop2') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"CREATE TABLE #t (a int); DROP TABLE #t", "", "", ""},
	{"CREATE TABLE #t (a int); DROP TABLE #t; DROP TABLE #t", "3701 Cannot drop the table '#t', because it does not exist or you do not have permission.", "", ""},
	{"CREATE TABLE #t (a int); DROP TABLE tempdb..#t", "", "", ""},
	{"CREATE TABLE #t (a int); DROP TABLE tempdb.dbo.#t", "", "", ""},
	{"CREATE TABLE #t (a int); DROP TABLE #t; SELECT OBJECT_ID('tempdb..#t') AS o", "NULL", "", ""},
	{"CREATE TABLE #t (a int); DROP VIEW #t", "3705 Cannot use DROP VIEW with '#t' because '#t' is a table. Use DROP TABLE.", "", ""},
	{"CREATE TABLE #t (a int); DROP PROCEDURE #t", "3705 Cannot use DROP PROCEDURE with '#t' because '#t' is a table. Use DROP TABLE.", "", ""},
	{"CREATE TABLE #t (a int); DROP FUNCTION #t", "3705 Cannot use DROP FUNCTION with '#t' because '#t' is a table. Use DROP TABLE.", "", ""},
	{"CREATE TABLE #t (a int); DROP TABLE #t, nosuchx", "3701 Cannot drop the table 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"BEGIN TRY DROP TABLE nosuchx END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_MESSAGE() AS m, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st END CATCH", "3701|Cannot drop the table 'nosuchx', because it does not exist or you do not have permission.|11|5", "", ""},
	{"BEGIN TRY DROP VIEW tDrop END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_MESSAGE() AS m, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st END CATCH", "3705|Cannot use DROP VIEW with 'tDrop' because 'tDrop' is a table. Use DROP TABLE.|16|1", "", ""},
	{"BEGIN TRY DROP PROCEDURE nosuchx END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_SEVERITY() AS sv, ERROR_STATE() AS st END CATCH", "3701|11|5", "", ""},
	{"BEGIN TRY DROP TABLE nosuchx, nosuchy END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_MESSAGE() AS m END CATCH", "3701|Cannot drop the table 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"BEGIN TRY DROP TABLE nosuchx END TRY BEGIN CATCH SELECT 'caught' AS c END CATCH", "caught", "", ""},
	{"BEGIN TRY DROP TABLE tDrop END TRY BEGIN CATCH SELECT 'caught' AS c END CATCH", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"BEGIN TRY DROP TABLE nosuchx END TRY BEGIN CATCH IF ERROR_NUMBER() = 3701 SELECT 'missing' AS r ELSE SELECT 'other' AS r END CATCH", "missing", "", ""},
	{"BEGIN TRY DROP VIEW tDrop END TRY BEGIN CATCH IF ERROR_NUMBER() = 3701 SELECT 'missing' AS r ELSE SELECT 'other' AS r END CATCH", "other", "", ""},
	{"BEGIN TRY DROP TABLE nosuchx END TRY BEGIN CATCH SELECT 'caught' AS c END CATCH; SELECT 1 AS after", "caught ; 1", "", ""},
	{"BEGIN TRY DROP TABLE tDrop, nosuchx END TRY BEGIN CATCH SELECT 'caught' AS c END CATCH", "caught", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"IF OBJECT_ID('dbo.nosuchx') IS NOT NULL DROP TABLE dbo.nosuchx", "", "", ""},
	{"IF OBJECT_ID('tDrop') IS NOT NULL DROP TABLE tDrop", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"IF OBJECT_ID('nosuchx') IS NULL DROP TABLE nosuchx", "3701 Cannot drop the table 'nosuchx', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE IF EXISTS nosuchx", "", "", ""},
	{"DROP TABLE IF EXISTS tDrop", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP VIEW IF EXISTS tDrop", "3705 Cannot use DROP VIEW with 'tDrop' because 'tDrop' is a table. Use DROP TABLE.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP PROCEDURE IF EXISTS nosuchx, tDrop", "3705 Cannot use DROP PROCEDURE with 'tDrop' because 'tDrop' is a table. Use DROP TABLE.", "", ""},
	{"DROP VIEW IF EXISTS vDrop", "", "SELECT CASE WHEN OBJECT_ID('vDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP FUNCTION IF EXISTS fDrop", "", "SELECT CASE WHEN OBJECT_ID('fDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP PROCEDURE IF EXISTS nosuchx, tDrop, vDrop", "3705 Cannot use DROP PROCEDURE with 'tDrop' because 'tDrop' is a table. Use DROP TABLE. | 3705 Cannot use DROP PROCEDURE with 'vDrop' because 'vDrop' is a view. Use DROP VIEW.", "", ""},
	{"DROP VIEW IF EXISTS tDrop, pDrop, vDrop", "3705 Cannot use DROP VIEW with 'tDrop' because 'tDrop' is a table. Use DROP TABLE. | 3705 Cannot use DROP VIEW with 'pDrop' because 'pDrop' is a procedure. Use DROP PROCEDURE.", "SELECT CASE WHEN OBJECT_ID('vDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE IF EXISTS tDrop, vDrop, pDrop, fDrop", "3705 Cannot use DROP TABLE with 'vDrop' because 'vDrop' is a view. Use DROP VIEW. | 3705 Cannot use DROP TABLE with 'pDrop' because 'pDrop' is a procedure. Use DROP PROCEDURE. | 3705 Cannot use DROP TABLE with 'fDrop' because 'fDrop' is a function. Use DROP FUNCTION.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE IF EXISTS nosuchx, tDrop, nosuchy", "", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP FUNCTION IF EXISTS pDrop, fDrop", "3705 Cannot use DROP FUNCTION with 'pDrop' because 'pDrop' is a procedure. Use DROP PROCEDURE.", "SELECT CASE WHEN OBJECT_ID('fDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "gone"},
	{"DROP TABLE nosuchdb.dbo.tDrop", "3701 Cannot drop the table 'nosuchdb.dbo.tDrop', because it does not exist or you do not have permission.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP TABLE nosuchdb..tDrop", "3701 Cannot drop the table 'nosuchdb..tDrop', because it does not exist or you do not have permission.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP TABLE a.b.c.tDrop", "117 The object name 'a.b.c.tDrop' contains more than the maximum number of prefixes. The maximum is 2.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP TABLE a.b.c.nosuchx", "117 The object name 'a.b.c.nosuchx' contains more than the maximum number of prefixes. The maximum is 2.", "", ""},
	{"DROP VIEW a.b.c.x", "117 The object name 'a.b.c.x' contains more than the maximum number of prefixes. The maximum is 2.", "", ""},
	{"DROP PROCEDURE a.b.c.x", "117 The object name 'a.b.c.x' contains more than the maximum number of prefixes. The maximum is 2.", "", ""},
	{"DROP FUNCTION a.b.c.x", "117 The object name 'a.b.c.x' contains more than the maximum number of prefixes. The maximum is 2.", "", ""},
	{"DROP TABLE [a.b].c.d.e", "117 The object name 'a.b.c.d.e' contains more than the maximum number of prefixes. The maximum is 2.", "", ""},
	{"DROP TABLE tDrop, a.b.c.d", "117 The object name 'a.b.c.d' contains more than the maximum number of prefixes. The maximum is 2.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP TABLE a.b.c.d, e.f.g.h", "117 The object name 'a.b.c.d' contains more than the maximum number of prefixes. The maximum is 2.", "", ""},
	{"DROP TABLE IF EXISTS a.b.c.d", "117 The object name 'a.b.c.d' contains more than the maximum number of prefixes. The maximum is 2.", "", ""},
	{"DROP TABLE IF EXISTS tDrop, a.b.c.d", "117 The object name 'a.b.c.d' contains more than the maximum number of prefixes. The maximum is 2.", "SELECT CASE WHEN OBJECT_ID('tDrop') IS NULL THEN 'gone' ELSE 'there' END AS s", "there"},
	{"DROP TABLE a.b.c", "3701 Cannot drop the table 'a.b.c', because it does not exist or you do not have permission.", "", ""},
	{"DROP TABLE", "102 Incorrect syntax near 'TABLE'.", "", ""},
	{"DROP TABLE ,", "102 Incorrect syntax near ','.", "", ""},
}

func dropFixture(t *testing.T) *engine.Session {
	t.Helper()
	return engine.NewSession(dropBackend(t), "master")
}

func dropBackend(t *testing.T) *inmem.Backend {
	t.Helper()
	b := inmem.New()
	for _, sql := range []string{"CREATE TABLE dbo.tDrop (a int)", "CREATE TABLE dbo.tDrop2 (a int)", "CREATE VIEW dbo.vDrop AS SELECT 1 AS a", "CREATE PROCEDURE dbo.pDrop AS SELECT 1 AS a"} {
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if err := b.PutRoutine(context.Background(), &tds.Routine{Database: "master", Schema: "dbo", Name: "fDrop", Kind: tds.RoutineFunc, Body: "RETURNS int\nAS\nBEGIN\nRETURN 1\nEND"}); err != nil {
		t.Fatal(err)
	}
	return b
}

// dropAnswer is the rows of every result set, joined as the oracle prints them, or the errors the batch ends with, each as its number and text, joined by " | ".
func dropAnswer(s *engine.Session, sql string) string {
	res, _, err := s.ExecBatch(context.Background(), sql)
	var sets []string
	for _, r := range res {
		if r.Rows == nil {
			continue
		}
		var out [][]any
		for r.Rows.Next() {
			v, _ := r.Rows.Values()
			out = append(out, v)
		}
		r.Rows.Close()
		sets = append(sets, rowText(out))
	}
	if err == nil {
		return strings.Join(sets, " ; ")
	}
	var errs []string
	for _, e := range exec.SplitErrors(err) {
		errs = append(errs, sqlErrorText(e))
	}
	return strings.Join(errs, " | ")
}

func TestAPlainDropOfAMissingNameOrAWrongKindIsMsg3701OrMsg3705(t *testing.T) {
	for _, c := range dropPlainCases {
		s := dropFixture(t)
		if got := dropAnswer(s, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
		if c.then == "" {
			continue
		}
		if got := dropAnswer(s, c.then); got != c.wantThen {
			t.Errorf("%s then %s\n got %s\nwant %s", c.sql, c.then, got, c.wantThen)
		}
	}
}

// A name that carries the session's database drops the object, as SQL Server does for the database the session is in.
func TestAPlainDropOfATableNamedWithItsDatabaseDropsIt(t *testing.T) {
	for _, sql := range []string{"DROP TABLE master.dbo.tDrop", "DROP TABLE [master].[dbo].[tDrop]", "DROP TABLE master..tDrop"} {
		s := dropFixture(t)
		if got := dropAnswer(s, sql); got != "" {
			t.Errorf("%s answered %s", sql, got)
		}
		if got := dropAnswer(s, "SELECT OBJECT_ID('tDrop') AS o"); got != "NULL" {
			t.Errorf("%s left the table (%s)", sql, got)
		}
	}
}

type unreadable struct{ *inmem.Backend }

func (unreadable) Describe(context.Context) (catalog.Schema, error) {
	return catalog.Schema{}, errors.New("describe: the store is down")
}

// A backend whose tables cannot be listed drops what a plain DROP names as it did before 1536, and answers its own error for a name that is not there; the IF EXISTS forms answer nothing.
func TestAPlainDropOverABackendThatCannotListItsTablesIsTriedAsBefore(t *testing.T) {
	inner := dropBackend(t)
	s := engine.NewSession(unreadable{inner}, "master")
	probe := engine.NewSession(inner, "master")
	for _, c := range []struct{ sql, want, object, wantGone string }{
		{"DROP TABLE tDrop", "", "tDrop", "NULL"},
		{"DROP VIEW vDrop", "", "vDrop", "NULL"},
		{"DROP PROCEDURE pDrop", "", "pDrop", "NULL"},
		{"DROP TABLE nosuchx", "0 inmem: unknown table \"nosuchx\"", "tDrop2", ""},
		{"DROP TABLE IF EXISTS nosuchx", "", "tDrop2", ""},
	} {
		if got := dropAnswer(s, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
		if c.wantGone != "" {
			if got := dropAnswer(probe, "SELECT OBJECT_ID('"+c.object+"') AS o"); got != c.wantGone {
				t.Errorf("%s left %s: %s", c.sql, c.object, got)
			}
		}
	}
}
