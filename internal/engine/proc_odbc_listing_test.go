// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A call of sp_stored_procedures that names no procedure lists the stored procedures and functions under dbo, then the system procedures this gateway answers under sys, each group in order of name, with the group number SQL Server gives: 1 for a procedure, 0 for a function.
func TestSpStoredProceduresListsTheProceduresOfTheDatabaseThenTheSystemOnes(t *testing.T) {
	b := newOdbcBackend(t)
	ctx := engine.WithDatabase(context.Background(), "testdb")
	user := "testdb|dbo|fn1;0|-1|-1|-1|NULL|2 ; testdb|dbo|pall;1|-1|-1|-1|NULL|2 ; testdb|dbo|pdef;1|-1|-1|-1|NULL|2 ; testdb|dbo|pdflt;1|-1|-1|-1|NULL|2 ; testdb|dbo|pflt;1|-1|-1|-1|NULL|2 ; testdb|dbo|pnop;1|-1|-1|-1|NULL|2 ; testdb|dbo|pp;1|-1|-1|-1|NULL|2 ; testdb|dbo|pparse;1|-1|-1|-1|NULL|2 ; testdb|dbo|pq;1|-1|-1|-1|NULL|2 ; testdb|dbo|pu_a;1|-1|-1|-1|NULL|2 ; testdb|dbo|puxa;1|-1|-1|-1|NULL|2 ; testdb|dbo|ufnPriceWithTax;0|-1|-1|-1|NULL|2 ; testdb|dbo|uspAddOrder;1|-1|-1|-1|NULL|2 ; testdb|dbo|uspGetUser;1|-1|-1|-1|NULL|2"
	for _, sql := range []string{
		`EXEC sp_stored_procedures`,
		`EXEC sp_stored_procedures @sp_name = N'%', @sp_owner = N'%'`,
		`EXEC sp_stored_procedures @sp_name = NULL, @fUsePattern = 0`,
		`EXEC sp_stored_procedures @sp_name = N'%', @fUsePattern = 0, @sp_owner = N'dbo'`,
	} {
		rows, err := queryRowsCtx(ctx, b, sql)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		got := strings.Split(rowText(rows), " ; ")
		if len(got) < 20 || strings.Join(got[:14], " ; ") != user {
			t.Errorf("%s: the first rows are\n%s\nwant\n%s", sql, strings.Join(got[:min(14, len(got))], " ; "), user)
			continue
		}
		var names []string
		for _, r := range got[14:] {
			f := strings.Split(r, "|")
			if f[1] != "sys" || !strings.HasSuffix(f[2], ";1") || len(f) != 8 {
				t.Errorf("%s: %q is not a system procedure row", sql, r)
			}
			names = append(names, strings.ToLower(f[2]))
		}
		if !sort.StringsAreSorted(names) || !strings.Contains(strings.Join(names, " "), "sp_sproc_columns;1") {
			t.Errorf("%s: the system procedures are %v", sql, names)
		}
	}
}

// The system procedures are listed when the name is a pattern that could name one, as SQL Server lists them for fn_, sp_ and xp_ names, and only for an owner that matches sys.
func TestSpStoredProceduresListsTheSystemProceduresOfThePatterns(t *testing.T) {
	b := newOdbcBackend(t)
	ctx := engine.WithDatabase(context.Background(), "testdb")
	for _, c := range []struct{ sql, want string }{
		{`EXEC sp_stored_procedures @sp_name = N'sp_col%'`, "testdb|sys|sp_column_privileges;1|-1|-1|-1|NULL|2 ; testdb|sys|sp_columns;1|-1|-1|-1|NULL|2 ; testdb|sys|sp_columns_100;1|-1|-1|-1|NULL|2 ; testdb|sys|sp_columns_90;1|-1|-1|-1|NULL|2 ; testdb|sys|sp_columns_managed;1|-1|-1|-1|NULL|2"},
		{`EXEC sp_stored_procedures @sp_name = N'sp_col%', @sp_owner = N'sys'`, "testdb|sys|sp_column_privileges;1|-1|-1|-1|NULL|2 ; testdb|sys|sp_columns;1|-1|-1|-1|NULL|2 ; testdb|sys|sp_columns_100;1|-1|-1|-1|NULL|2 ; testdb|sys|sp_columns_90;1|-1|-1|-1|NULL|2 ; testdb|sys|sp_columns_managed;1|-1|-1|-1|NULL|2"},
		{`EXEC sp_stored_procedures @sp_name = N'sp_col%', @sp_owner = N'dbo'`, ""},
		{`EXEC sp_stored_procedures @sp_name = N'sp_columns', @sp_owner = N's%'`, "testdb|sys|sp_columns;1|-1|-1|-1|NULL|2"},
		{`EXEC sp_stored_procedures @sp_name = N'sp_col%', @sp_owner = N'dbo', @fUsePattern = 0`, ""},
		{`EXEC sp_stored_procedures @sp_name = N'p%', @sp_owner = N'%'`, "testdb|dbo|pall;1|-1|-1|-1|NULL|2 ; testdb|dbo|pdef;1|-1|-1|-1|NULL|2 ; testdb|dbo|pdflt;1|-1|-1|-1|NULL|2 ; testdb|dbo|pflt;1|-1|-1|-1|NULL|2 ; testdb|dbo|pnop;1|-1|-1|-1|NULL|2 ; testdb|dbo|pp;1|-1|-1|-1|NULL|2 ; testdb|dbo|pparse;1|-1|-1|-1|NULL|2 ; testdb|dbo|pq;1|-1|-1|-1|NULL|2 ; testdb|dbo|pu_a;1|-1|-1|-1|NULL|2 ; testdb|dbo|puxa;1|-1|-1|-1|NULL|2"},
		{`EXEC sp_stored_procedures @sp_name = N'xp_%'`, "testdb|sys|xp_instance_regread;1|-1|-1|-1|NULL|2 ; testdb|sys|xp_msver;1|-1|-1|-1|NULL|2 ; testdb|sys|xp_regread;1|-1|-1|-1|NULL|2"},
	} {
		rows, err := queryRowsCtx(ctx, b, c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}

// sp_sproc_columns with no name lists the return value and the parameters of every stored procedure, and the return value and the parameters of every function whose text names what it returns, in order of name and of position.
func TestSpSprocColumnsWithNoNameListsEveryProcedure(t *testing.T) {
	b := newOdbcBackend(t)
	ctx := engine.WithDatabase(context.Background(), "testdb")
	rows, err := queryRowsCtx(ctx, b, `EXEC sp_sproc_columns @procedure_owner = N'dbo'`)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, r := range rows {
		seen = append(seen, cell(r[2])+" "+cell(r[3]))
	}
	got := strings.Join(seen, ",")
	for _, want := range []string{"uspAddOrder;1 @RETURN_VALUE,uspAddOrder;1 @user_id,uspAddOrder;1 @amount", "ufnPriceWithTax;0 @RETURN_VALUE,ufnPriceWithTax;0 @price", "pall;1 @RETURN_VALUE,pall;1 @p_int,pall;1 @p_big"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	if strings.Contains(got, "fn1") {
		t.Errorf("fn1 holds no parameter, yet %s", got)
	}
	if want := 1 + 3 + 2 + 35 + 22 + 8 + 5 + 10 + 2 + 2 + 7 + 4 + 1 + 1; len(rows) != want {
		t.Errorf("%d rows, want %d", len(rows), want)
	}
}

// sp_databases lists the databases of the server in order of name, with no size and no remark, as the gateway knows no size.
func TestSpDatabasesListsTheDatabases(t *testing.T) {
	b := namedDatabases{newOdbcBackend(t), []string{"tempdb", "testdb", "master", "msdb", "Zeta", "alpha"}}
	ctx := engine.WithDatabase(context.Background(), "testdb")
	rows, err := queryRowsCtx(ctx, b, `EXEC sp_databases`)
	if err != nil {
		t.Fatal(err)
	}
	want := "alpha|NULL|NULL ; master|NULL|NULL ; msdb|NULL|NULL ; tempdb|NULL|NULL ; testdb|NULL|NULL ; Zeta|NULL|NULL"
	if got := rowText(rows); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	rows, err = queryRowsCtx(ctx, newOdbcBackend(t), `EXEC sp_databases`)
	if err != nil {
		t.Fatal(err)
	}
	if got := rowText(rows); got != "testdb|NULL|NULL" {
		t.Errorf("a backend that names no database answers %q, want the session's own", got)
	}
}
