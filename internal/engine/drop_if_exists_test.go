// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

type numbered interface{ SQLNumber() int }

func runBatch(s *engine.Session, sql string) ([][][]any, error) {
	res, _, err := s.ExecBatch(context.Background(), sql)
	var out [][][]any
	for _, r := range res {
		if r.Rows != nil {
			var set [][]any
			for r.Rows.Next() {
				v, _ := r.Rows.Values()
				set = append(set, v)
			}
			r.Rows.Close()
			out = append(out, set)
		}
	}
	return out, err
}

func present(t *testing.T, s *engine.Session, name string) bool {
	t.Helper()
	sets, err := runBatch(s, "SELECT OBJECT_ID('"+name+"')")
	if err != nil || len(sets) != 1 {
		t.Fatalf("OBJECT_ID(%s): %v %v", name, sets, err)
	}
	return sets[0][0][0] != nil
}

// DROP ... IF EXISTS answers nothing for an object that is not there and drops one that is (1509); the answers are SQL Server 2022's.
func TestDropIfExistsOfAMissingObjectAnswersNothing(t *testing.T) {
	for _, sql := range []string{
		"DROP PROCEDURE IF EXISTS dbo.nosuch", "DROP PROC IF EXISTS nosuch", "DROP PROCEDURE IF EXISTS [dbo].[nosuch]", "drop procedure if exists dbo.nosuch",
		"DROP VIEW IF EXISTS dbo.nosuch", "DROP VIEW IF EXISTS nosuch", "DROP VIEW IF EXISTS [dbo].[nosuch]",
		"DROP TABLE IF EXISTS dbo.nosuch", "DROP TABLE IF EXISTS nosuch", "DROP TABLE IF EXISTS [dbo].[nosuch]", "DROP TABLE IF EXISTS master.dbo.nosuch", "DROP TABLE IF EXISTS nodb.dbo.nosuch",
		"DROP TABLE IF EXISTS #nosuch", "DROP TABLE IF EXISTS ##nosuch", "DROP TABLE IF EXISTS tempdb..#nosuch", "DROP TABLE IF EXISTS tempdb.dbo.#nosuch",
		"DROP FUNCTION IF EXISTS dbo.nosuch", "DROP FUNCTION IF EXISTS [dbo].[nosuch]",
		"DROP INDEX IF EXISTS nosuch ON dbo.products", "DROP INDEX IF EXISTS nosuch ON dbo.nosuch", "DROP INDEX IF EXISTS [nosuch] ON [dbo].[nosuch]",
		"DROP SCHEMA IF EXISTS nosuch", "DROP SCHEMA IF EXISTS [nosuch]", "DROP TRIGGER IF EXISTS dbo.nosuch", "DROP SEQUENCE IF EXISTS dbo.nosuch",
		"DROP SYNONYM IF EXISTS dbo.nosuch", "DROP TYPE IF EXISTS dbo.nosuch", "DROP DATABASE IF EXISTS nosuchdb",
		"DROP TABLE IF EXISTS dbo.nosuch1, dbo.nosuch2", "DROP PROCEDURE IF EXISTS nosuch1, nosuch2", "DROP VIEW IF EXISTS nosuch1, nosuch2",
		"DROP   TABLE   IF   EXISTS   dbo.nosuch", "DROP TABLE\nIF EXISTS\ndbo.nosuch", "DROP TABLE /* c */ IF EXISTS -- c\n dbo.nosuch", "DROP TABLE IF EXISTS dbo.nosuch;",
	} {
		s := engine.NewSession(inmem.New(), "master")
		sets, err := runBatch(s, sql)
		if err != nil || len(sets) != 0 {
			t.Errorf("%s = %v, %v; SQL Server answers nothing", sql, sets, err)
		}
	}
}

func TestDropIfExistsDropsAnObjectThatIsThere(t *testing.T) {
	for _, c := range []struct{ name, create, drop, object string }{
		{"procedure", "CREATE PROCEDURE dbo.pDrop AS SELECT 1 AS a", "DROP PROCEDURE IF EXISTS dbo.pDrop", "dbo.pDrop"},
		{"proc keyword", "CREATE PROC dbo.pDrop AS SELECT 1 AS a", "DROP PROC IF EXISTS pDrop", "dbo.pDrop"},
		{"procedure brackets", "CREATE PROCEDURE dbo.pDrop AS SELECT 1 AS a", "DROP PROCEDURE IF EXISTS [dbo].[pDrop]", "dbo.pDrop"},
		{"procedure case", "CREATE PROCEDURE dbo.pDrop AS SELECT 1 AS a", "DROP PROCEDURE IF EXISTS DBO.PDROP", "dbo.pDrop"},
		{"view", "CREATE VIEW dbo.vDrop AS SELECT id FROM users", "DROP VIEW IF EXISTS dbo.vDrop", "dbo.vDrop"},
		{"view bare", "CREATE VIEW dbo.vDrop AS SELECT id FROM users", "DROP VIEW IF EXISTS vDrop", "dbo.vDrop"},
		{"table", "CREATE TABLE dbo.tDrop (a int)", "DROP TABLE IF EXISTS dbo.tDrop", "dbo.tDrop"},
		{"table brackets", "CREATE TABLE dbo.tDrop (a int)", "DROP TABLE IF EXISTS [dbo].[tDrop]", "dbo.tDrop"},
		{"table with the database", "CREATE TABLE dbo.tDrop (a int)", "DROP TABLE IF EXISTS [master].dbo.tDrop", "dbo.tDrop"},
		{"table bare", "CREATE TABLE dbo.tDrop (a int)", "DROP TABLE IF EXISTS tDrop", "dbo.tDrop"},
		{"table trailing semicolon", "CREATE TABLE dbo.tDrop (a int)", "DROP TABLE IF EXISTS dbo.tDrop;", "dbo.tDrop"},
		{"table spread over lines", "CREATE TABLE dbo.tDrop (a int)", "DROP\nTABLE\nIF\nEXISTS\ndbo.tDrop", "dbo.tDrop"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := engine.NewSession(inmem.New(), "master")
			if _, err := runBatch(s, c.create); err != nil {
				t.Fatal(err)
			}
			if !present(t, s, c.object) {
				t.Fatalf("%s is not there before the drop", c.object)
			}
			if sets, err := runBatch(s, c.drop); err != nil || len(sets) != 0 {
				t.Fatalf("%s = %v, %v; SQL Server answers nothing", c.drop, sets, err)
			}
			if present(t, s, c.object) {
				t.Errorf("%s is still there after %s", c.object, c.drop)
			}
			if sets, err := runBatch(s, c.drop); err != nil || len(sets) != 0 {
				t.Errorf("the second %s = %v, %v; SQL Server answers nothing", c.drop, sets, err)
			}
		})
	}
}

func TestDropIfExistsOfATemporaryTable(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for _, sql := range []string{
		"CREATE TABLE #t (a int); DROP TABLE IF EXISTS #t; SELECT OBJECT_ID('tempdb..#t')",
		"CREATE TABLE #t (a int); DROP TABLE IF EXISTS tempdb..#t; SELECT OBJECT_ID('tempdb..#t')",
		"CREATE TABLE #t (a int); DROP TABLE IF EXISTS tempdb.dbo.#t; SELECT OBJECT_ID('tempdb..#t')",
		"DROP TABLE IF EXISTS #t; CREATE TABLE #t (a int); INSERT INTO #t VALUES (4); SELECT OBJECT_ID('tempdb..#t'), (SELECT COUNT(*) FROM #t); DROP TABLE IF EXISTS #t; SELECT OBJECT_ID('tempdb..#t')",
	} {
		sets, err := runBatch(s, sql)
		if err != nil {
			t.Errorf("%s: %v", sql, err)
			continue
		}
		last := sets[len(sets)-1]
		if last[0][0] != nil {
			t.Errorf("%s: the temporary table is still there (%v)", sql, last)
		}
	}
}

func TestDropIfExistsOfSeveralNames(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	if _, err := runBatch(s, "CREATE TABLE dbo.t1 (a int); CREATE TABLE dbo.t2 (a int); CREATE VIEW dbo.v1 AS SELECT id FROM users; CREATE VIEW dbo.v2 AS SELECT id FROM users; CREATE PROCEDURE dbo.p1 AS SELECT 1; CREATE PROCEDURE dbo.p2 AS SELECT 2"); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"DROP TABLE IF EXISTS dbo.t1, dbo.nosuch, dbo.t2", "DROP VIEW IF EXISTS v1, nosuch, v2", "DROP PROCEDURE IF EXISTS p1, nosuch, p2"} {
		if _, err := runBatch(s, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, name := range []string{"dbo.t1", "dbo.t2", "dbo.v1", "dbo.v2", "dbo.p1", "dbo.p2"} {
		if present(t, s, name) {
			t.Errorf("%s is still there", name)
		}
	}
}

// An object of another kind is Msg 3705 and stays: DROP VIEW never drops a procedure.
func TestDropIfExistsOfAnObjectOfAnotherKind(t *testing.T) {
	for _, c := range []struct{ sql, object, want string }{
		{"DROP VIEW IF EXISTS dbo.uspGetUser", "dbo.uspGetUser", "Cannot use DROP VIEW with 'dbo.uspGetUser' because 'dbo.uspGetUser' is a procedure. Use DROP PROCEDURE."},
		{"DROP PROCEDURE IF EXISTS dbo.vActiveProducts", "dbo.vActiveProducts", "Cannot use DROP PROCEDURE with 'dbo.vActiveProducts' because 'dbo.vActiveProducts' is a view. Use DROP VIEW."},
		{"DROP TABLE IF EXISTS dbo.vActiveProducts", "dbo.vActiveProducts", "Cannot use DROP TABLE with 'dbo.vActiveProducts' because 'dbo.vActiveProducts' is a view. Use DROP VIEW."},
		{"DROP TABLE IF EXISTS dbo.uspGetUser", "dbo.uspGetUser", "Cannot use DROP TABLE with 'dbo.uspGetUser' because 'dbo.uspGetUser' is a procedure. Use DROP PROCEDURE."},
		{"DROP FUNCTION IF EXISTS dbo.uspGetUser", "dbo.uspGetUser", "Cannot use DROP FUNCTION with 'dbo.uspGetUser' because 'dbo.uspGetUser' is a procedure. Use DROP PROCEDURE."},
		{"DROP VIEW IF EXISTS vActiveProducts, uspGetUser", "dbo.uspGetUser", "Cannot use DROP VIEW with 'uspGetUser' because 'uspGetUser' is a procedure. Use DROP PROCEDURE."},
		{"DROP PROCEDURE IF EXISTS dbo.products", "dbo.products", "Cannot use DROP PROCEDURE with 'dbo.products' because 'dbo.products' is a table. Use DROP TABLE."},
		{"DROP VIEW IF EXISTS dbo.products", "dbo.products", "Cannot use DROP VIEW with 'dbo.products' because 'dbo.products' is a table. Use DROP TABLE."},
	} {
		s := engine.NewSession(inmem.New(), "master")
		_, err := runBatch(s, c.sql)
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: error %v, want %q", c.sql, err, c.want)
			continue
		}
		if n, ok := err.(numbered); !ok || n.SQLNumber() != 3705 {
			t.Errorf("%s: error number %v, want 3705", c.sql, err)
		}
		if !present(t, s, c.object) {
			t.Errorf("%s dropped %s, which is of another kind", c.sql, c.object)
		}
	}
}

// The scripts SSMS writes for "check for object existence", and the hand-written re-runnable ones; each batch is one GO section.
func TestDropIfExistsInScripts(t *testing.T) {
	for _, c := range []struct {
		name    string
		batches []string
		want    string
	}{
		{"a re-runnable view script", []string{"DROP VIEW IF EXISTS dbo.vRun", "CREATE VIEW dbo.vRun AS SELECT id FROM users", "SELECT COUNT(*) FROM dbo.vRun"}, "[[[2]]]"},
		{"run twice", []string{"DROP VIEW IF EXISTS dbo.vRun", "CREATE VIEW dbo.vRun AS SELECT id FROM users", "DROP VIEW IF EXISTS dbo.vRun", "CREATE VIEW dbo.vRun AS SELECT id FROM users WHERE id = 1", "SELECT COUNT(*) FROM dbo.vRun"}, "[[[1]]]"},
		{"a procedure script", []string{"DROP PROCEDURE IF EXISTS dbo.pRun", "CREATE PROCEDURE dbo.pRun AS SELECT 1 AS a", "DROP PROCEDURE IF EXISTS dbo.pRun", "CREATE PROCEDURE dbo.pRun AS SELECT 2 AS a", "EXEC dbo.pRun"}, "[[[2]]]"},
		{"no semicolons", []string{"DROP TABLE IF EXISTS dbo.tRun\nSELECT 'x' AS a\nDROP VIEW IF EXISTS dbo.vRun\nSELECT 'y' AS b"}, "[[[x]] [[y]]]"},
		{"two drops with no semicolon", []string{"DROP TABLE IF EXISTS dbo.tRun DROP VIEW IF EXISTS dbo.vRun SELECT 1"}, "[[[1]]]"},
		{"a drop and a guard", []string{"DROP TABLE IF EXISTS dbo.tRun IF OBJECT_ID('dbo.tRun') IS NULL SELECT 'gone' ELSE SELECT 'there'"}, "[[[gone]]]"},
		{"in a branch", []string{"IF 1 = 1 DROP TABLE IF EXISTS dbo.nosuch; SELECT 'done'"}, "[[[done]]]"},
		{"in a block", []string{"IF OBJECT_ID('dbo.nosuch') IS NULL BEGIN DROP VIEW IF EXISTS dbo.nosuch; DROP TABLE IF EXISTS #blk; CREATE TABLE #blk (a int); INSERT INTO #blk VALUES (7) END SELECT a FROM #blk"}, "[[[7]]]"},
		{"the older SSMS form of an existing procedure", []string{"CREATE PROCEDURE dbo.pOld AS SELECT 1", "IF EXISTS (SELECT * FROM sys.objects WHERE object_id = OBJECT_ID(N'[dbo].[pOld]') AND type in (N'P', N'PC')) DROP PROCEDURE [dbo].[pOld]", "SELECT OBJECT_ID('dbo.pOld')"}, "[[[<nil>]]]"},
		{"the older SSMS form of a missing one", []string{"IF EXISTS (SELECT * FROM sys.objects WHERE object_id = OBJECT_ID(N'[dbo].[pOld]') AND type in (N'P', N'PC')) DROP PROCEDURE [dbo].[pOld]; SELECT 'ok'"}, "[[[ok]]]"},
		{"temp table guard", []string{"DROP TABLE IF EXISTS #w; CREATE TABLE #w (a int); INSERT INTO #w VALUES (1)", "DROP TABLE IF EXISTS #w; CREATE TABLE #w (a int); SELECT COUNT(*) FROM #w"}, "[[[0]]]"},
		{"drop then declare", []string{"DROP TABLE IF EXISTS #w; DECLARE @n int = 3; SELECT @n"}, "[[[3]]]"},
		{"try catch", []string{"BEGIN TRY DROP TABLE IF EXISTS dbo.nosuch END TRY BEGIN CATCH SELECT 'caught' END CATCH; SELECT 'after'"}, "[[[after]]]"},
		{"while", []string{"DECLARE @i int = 0; WHILE @i < 2 BEGIN DROP TABLE IF EXISTS #loop; CREATE TABLE #loop (a int); SET @i = @i + 1 END; SELECT @i"}, "[[[2]]]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := engine.NewSession(inmem.New(), "master")
			var got [][][]any
			for _, b := range c.batches {
				sets, err := runBatch(s, b)
				if err != nil {
					t.Fatalf("%s: %v", b, err)
				}
				got = sets
			}
			if text(got) != c.want {
				t.Errorf("got %s, want %s", text(got), c.want)
			}
		})
	}
}

// An existing procedure dropped by the older SSMS guard, then created again, reads as one object.
func TestDropIfExistsTheDroppedProcedureIsGone(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	if _, err := runBatch(s, "CREATE PROCEDURE dbo.pOne AS SELECT 1 AS a"); err != nil {
		t.Fatal(err)
	}
	if _, err := runBatch(s, "DROP PROCEDURE IF EXISTS dbo.pOne"); err != nil {
		t.Fatal(err)
	}
	if _, err := runBatch(s, "EXEC dbo.pOne"); err == nil {
		t.Error("EXEC of a dropped procedure answered")
	}
	if _, err := runBatch(s, "CREATE PROCEDURE dbo.pOne AS SELECT 2 AS a"); err != nil {
		t.Fatal(err)
	}
	if got, err := runBatch(s, "EXEC dbo.pOne"); err != nil || text(got) != "[[[2]]]" {
		t.Errorf("EXEC dbo.pOne = %v, %v", got, err)
	}
}

type multiDB struct {
	*inmem.Backend
	mu  sync.Mutex
	dbs []string
}

func (b *multiDB) Databases(context.Context) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string{}, b.dbs...), nil
}

func (b *multiDB) DescribeDatabase(ctx context.Context, _ string) (catalog.Schema, error) {
	return b.Describe(ctx)
}

func (b *multiDB) CreateDatabase(_ context.Context, name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dbs = append(b.dbs, name)
	return nil
}

func (b *multiDB) DropDatabase(_ context.Context, name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, d := range b.dbs {
		if strings.EqualFold(d, name) {
			b.dbs = append(b.dbs[:i], b.dbs[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no database %q", name)
}

func TestDropDatabaseIfExists(t *testing.T) {
	b := &multiDB{Backend: inmem.New(), dbs: []string{"master", "keep"}}
	s := engine.NewSession(b, "master")
	if _, err := runBatch(s, "DROP DATABASE IF EXISTS nosuchdb"); err != nil {
		t.Fatalf("a missing database: %v", err)
	}
	for _, sql := range []string{"DROP DATABASE IF EXISTS scratch", "DROP DATABASE IF EXISTS [scratch]", "DROP DATABASE IF EXISTS SCRATCH"} {
		if _, err := runBatch(s, "CREATE DATABASE scratch"); err != nil {
			t.Fatal(err)
		}
		if _, err := runBatch(s, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		dbs, _ := b.Databases(context.Background())
		if strings.Contains(strings.Join(dbs, ","), "scratch") {
			t.Errorf("%s left %v", sql, dbs)
		}
		if _, err := runBatch(s, sql); err != nil {
			t.Fatalf("the second %s: %v", sql, err)
		}
	}
	if dbs, _ := b.Databases(context.Background()); strings.Join(dbs, ",") != "master,keep" {
		t.Errorf("databases = %v", dbs)
	}
}

// A view, a procedure or a function takes no database name in DROP (Msg 166); a table takes one.
func TestDropIfExistsDatabasePrefix(t *testing.T) {
	for _, c := range []struct{ sql, want string }{
		{"DROP VIEW IF EXISTS [master].dbo.nosuch", "'DROP VIEW' does not allow specifying the database name as a prefix to the object name."},
		{"DROP PROCEDURE IF EXISTS master.dbo.nosuch", "'DROP PROCEDURE' does not allow specifying the database name as a prefix to the object name."},
		{"DROP FUNCTION IF EXISTS master..nosuch", "'DROP FUNCTION' does not allow specifying the database name as a prefix to the object name."},
		{"DROP VIEW IF EXISTS vActiveProducts, master.dbo.nosuch", "'DROP VIEW' does not allow specifying the database name as a prefix to the object name."},
	} {
		s := engine.NewSession(inmem.New(), "master")
		_, err := runBatch(s, c.sql)
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: error %v, want %q", c.sql, err, c.want)
			continue
		}
		if n, ok := err.(numbered); !ok || n.SQLNumber() != 166 {
			t.Errorf("%s: error number %v, want 166", c.sql, err)
		}
	}
	s := engine.NewSession(inmem.New(), "master")
	if _, err := runBatch(s, "DROP TABLE IF EXISTS master.dbo.nosuch"); err != nil {
		t.Errorf("a table may be written with its database: %v", err)
	}
}

// A table is looked for in the database its name gives; a database the backend does not have holds none.
func TestDropTableIfExistsInTheNamedDatabase(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	if _, err := runBatch(s, "CREATE TABLE dbo.tKeep (a int)"); err != nil {
		t.Fatal(err)
	}
	if _, err := runBatch(s, "DROP TABLE IF EXISTS nodb.dbo.tKeep"); err != nil || !present(t, s, "dbo.tKeep") {
		t.Errorf("a table of the session's database was dropped by a name in a database there is not (%v)", err)
	}
	if _, err := runBatch(s, "DROP TABLE IF EXISTS MASTER.dbo.tKeep"); err != nil || present(t, s, "dbo.tKeep") {
		t.Errorf("a table named with its own database was not dropped (%v)", err)
	}

	b := &perDB{Backend: inmem.New()}
	s = engine.NewSession(b, "master")
	for sql, wantDrops := range map[string]string{
		"DROP TABLE IF EXISTS other.dbo.tOther":   "tOther",
		"DROP TABLE IF EXISTS [OTHER].dbo.tOther": "tOther",
		"DROP TABLE IF EXISTS master.dbo.tOther":  "",
		"DROP TABLE IF EXISTS tOther":             "",
		"DROP TABLE IF EXISTS other.dbo.tNone":    "",
	} {
		b.dropped, b.described = nil, nil
		if _, err := runBatch(s, sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
		if len(b.described) != 1 {
			t.Errorf("%s described %v, want the one database it reads", sql, b.described)
		}
		if got := strings.Join(b.dropped, ","); got != wantDrops {
			t.Errorf("%s dropped %q, want %q", sql, got, wantDrops)
		}
	}
}

type perDB struct {
	*inmem.Backend
	dropped   []string
	described []string
}

func (b *perDB) Databases(context.Context) ([]string, error) { return []string{"master", "other"}, nil }

func (b *perDB) DescribeDatabase(ctx context.Context, db string) (catalog.Schema, error) {
	b.described = append(b.described, db)
	if strings.EqualFold(db, "other") {
		return catalog.Schema{Tables: []catalog.Table{{Name: "tOther"}}}, nil
	}
	return b.Describe(ctx)
}

func (b *perDB) DropTable(_ context.Context, table string) error {
	b.dropped = append(b.dropped, table)
	return nil
}

func TestDropIfExistsGoesOnAfterAnError(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	if _, err := runBatch(s, "CREATE VIEW dbo.v1 AS SELECT id FROM users; CREATE VIEW dbo.v2 AS SELECT id FROM users"); err != nil {
		t.Fatal(err)
	}
	_, err := runBatch(s, "DROP VIEW IF EXISTS v1, uspGetUser, v2")
	if n, ok := err.(numbered); !ok || n.SQLNumber() != 3705 {
		t.Fatalf("error %v, want Msg 3705 for the procedure", err)
	}
	_, err = runBatch(s, "DROP VIEW IF EXISTS uspGetUser, products")
	if err == nil || !strings.Contains(err.Error(), "'uspGetUser'") {
		t.Errorf("error %v, want the first refusal (the procedure)", err)
	}
	if present(t, s, "dbo.v1") || present(t, s, "dbo.v2") || !present(t, s, "dbo.uspGetUser") {
		t.Errorf("after the error: v1 there %v, v2 there %v, the procedure there %v; want the views dropped and the procedure kept", present(t, s, "dbo.v1"), present(t, s, "dbo.v2"), present(t, s, "dbo.uspGetUser"))
	}
}
