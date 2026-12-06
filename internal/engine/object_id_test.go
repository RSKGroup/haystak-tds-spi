// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// OBJECT_ID answers the id of an object that exists and NULL for a name that names none (1503); the answers are SQL Server 2022's.
func TestObjectIDOfAMissingNameIsNull(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for _, c := range []struct {
		expr string
		want bool // true: an id
	}{
		{"OBJECT_ID('nosuch')", false}, {"OBJECT_ID('dbo.nosuch')", false}, {"OBJECT_ID('[dbo].[nosuch]')", false},
		{"OBJECT_ID('products')", true}, {"OBJECT_ID('dbo.products')", true}, {"OBJECT_ID('[dbo].[products]')", true},
		{"OBJECT_ID('PRODUCTS')", true}, {"OBJECT_ID('master.dbo.products')", true}, {"OBJECT_ID('master..products')", true},
		{"OBJECT_ID('otherdb.dbo.products')", false}, {"OBJECT_ID('guest.products')", false},
		{"OBJECT_ID('products', 'U')", true}, {"OBJECT_ID('products', 'u')", true}, {"OBJECT_ID('products', 'U ')", true},
		{"OBJECT_ID('products', ' U')", false}, {"OBJECT_ID('products', 'V')", false}, {"OBJECT_ID('products', 'XX')", false},
		{"OBJECT_ID('products', NULL)", false}, {"OBJECT_ID(NULL)", false}, {"OBJECT_ID('')", false},
		{"OBJECT_ID('vActiveProducts', 'V')", true}, {"OBJECT_ID('vActiveProducts', 'U')", false},
		{"OBJECT_ID('uspGetUser', 'P')", true}, {"OBJECT_ID('uspGetUser', 'V')", false}, {"OBJECT_ID('dbo.uspGetUser')", true},
		{"OBJECT_ID('sys.tables')", true}, {"OBJECT_ID('sys.nosuch')", false}, {"OBJECT_ID('master.sys.tables')", true},
		{"OBJECT_ID('INFORMATION_SCHEMA.TABLES')", true}, {"OBJECT_ID('INFORMATION_SCHEMA.NOSUCH')", false},
		{"OBJECT_ID('#t')", false}, {"OBJECT_ID('tempdb..#t')", false},
	} {
		sets := batchSets(t, s, "SELECT "+c.expr)
		got := sets[0][0][0]
		if (got != nil) != c.want {
			t.Errorf("%s = %v, want an id: %v", c.expr, got, c.want)
		}
	}
}

// The usual script guards read a missing object as missing and a present one as present.
func TestObjectIDGuards(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for sql, want := range map[string]string{
		"IF OBJECT_ID('dbo.nosuch') IS NULL SELECT 'create' ELSE SELECT 'skip'":                                   "[[[create]]]",
		"IF OBJECT_ID('dbo.products') IS NULL SELECT 'create' ELSE SELECT 'skip'":                                 "[[[skip]]]",
		"IF OBJECT_ID('dbo.nosuch') IS NOT NULL SELECT 'drop' ELSE SELECT 'nothing'":                              "[[[nothing]]]",
		"SELECT CASE WHEN OBJECT_ID('dbo.nosuch', 'U') IS NULL THEN 'missing' ELSE 'x' END":                       "[[[missing]]]",
		"SELECT COUNT(*) FROM sys.columns WHERE object_id = OBJECT_ID('dbo.nosuch')":                              "[[[0]]]",
		"SELECT CASE WHEN COUNT(*) > 0 THEN 1 ELSE 0 END FROM sys.tables WHERE OBJECT_ID('dbo.nosuch') IS NULL":   "[[[1]]]",
		"SELECT CASE WHEN COUNT(*) > 0 THEN 1 ELSE 0 END FROM sys.tables WHERE OBJECT_ID('dbo.products') IS NULL": "[[[0]]]",
		"SELECT OBJECTPROPERTY(OBJECT_ID('dbo.nosuch'), 'IsUserTable')":                                           "[[[<nil>]]]",
		"SELECT OBJECTPROPERTY(OBJECT_ID('dbo.products'), 'IsUserTable')":                                         "[[[1]]]",
		"SELECT COUNT(*) FROM sys.tables WHERE object_id = OBJECT_ID('dbo.products')":                             "[[[1]]]",
		"SELECT COUNT(*) FROM sys.objects WHERE object_id = OBJECT_ID('dbo.uspGetUser')":                          "[[[1]]]",
	} {
		if got := text(batchSets(t, s, sql)); got != want {
			t.Errorf("%s = %s, want %s", sql, got, want)
		}
	}
}

// OBJECT_ID reads the session's temporary tables as tempdb..#t, and only those.
func TestObjectIDReadsTemporaryTables(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	got := batchSets(t, s, "CREATE TABLE #t (a int); SELECT OBJECT_ID('tempdb..#t'), OBJECT_ID('tempdb.dbo.#t'), OBJECT_ID('#t'), OBJECT_ID('tempdb..#nosuch'), OBJECT_ID('tempdb..#t', 'U'), OBJECT_ID('tempdb..#t', 'V'), OBJECT_ID('tempdb..products'); DROP TABLE #t; SELECT OBJECT_ID('tempdb..#t')")
	if len(got) != 2 {
		t.Fatalf("sets = %v", got)
	}
	row := got[0][0]
	for i, wantID := range []bool{true, true, false, false, true, false, false} {
		if (row[i] != nil) != wantID {
			t.Errorf("column %d = %v, want an id: %v", i, row[i], wantID)
		}
	}
	if id, ok := row[0].(int64); !ok || id >= 0 {
		t.Errorf("the id of a temporary table = %v, want a negative number as SQL Server's", row[0])
	}
	if got[1][0][0] != nil {
		t.Errorf("OBJECT_ID of a dropped temporary table = %v, want NULL", got[1][0][0])
	}
}

// The object-id functions are described the integer type SQL Server names.
func TestObjectIDFunctionsAreDescribedInteger(t *testing.T) {
	for expr, want := range map[string]types.Kind{
		"OBJECT_ID('products')": types.Int32, "OBJECT_ID('nosuch')": types.Int32,
		"OBJECTPROPERTY(OBJECT_ID('products'), 'IsUserTable')": types.Int32, "TYPE_ID('money')": types.Int32,
		"SCHEMA_ID('dbo')": types.Int32, "HAS_PERMS_BY_NAME('x', 'OBJECT', 'SELECT')": types.Int32, "DB_ID()": types.Int16, "DB_ID('master')": types.Int16,
	} {
		rs, err := engine.Query(context.Background(), inmem.New(), "SELECT "+expr)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		cols := rs.Columns()
		rs.Close()
		if len(cols) != 1 || cols[0].Type.Kind != want {
			t.Errorf("%s described %v, want %v", expr, fmt.Sprint(cols[0].Type.Kind), want)
		}
	}
}
