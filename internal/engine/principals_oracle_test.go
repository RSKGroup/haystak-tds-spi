// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// the caller the answers of SQL Server 2022 were read for: a user with a login named haystak (principal 5) that is a member of the role r408 (6), db_datareader and db_datawriter
var principalCaller = tds.Principal{Username: "haystak", Roles: []string{"r408", "db_datareader", "db_datawriter"}}

func principalText(t *testing.T, caller tds.Principal, sql string) string {
	t.Helper()
	ctx := tds.WithPrincipal(context.Background(), caller)
	res, _, err := engine.NewSession(inmem.New(), "testdb").ExecBatch(ctx, sql)
	if err != nil {
		return "error: " + err.Error()
	}
	var sb strings.Builder
	for _, r := range res {
		for r.Rows.Next() {
			v, err := r.Rows.Values()
			if err != nil {
				return "error: " + err.Error()
			}
			cells := make([]string, len(v))
			for i, c := range v {
				switch x := c.(type) {
				case nil:
					cells[i] = "NULL"
				case []byte:
					cells[i] = fmt.Sprintf("0x%X", x)
					if len(x) == 16 {
						cells[i] = "0x<sid16>" // the gateway makes the sid of the caller, SQL Server's is random
					}
				default:
					cells[i] = fmt.Sprint(c)
				}
			}
			sb.WriteString(strings.Join(cells, "|") + "\n")
		}
		r.Rows.Close()
	}
	return strings.TrimRight(sb.String(), "\n")
}

func checkPrincipalAnswers(t *testing.T, caller tds.Principal, file string, atLeast int) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, block := range strings.Split(string(raw), "<<<\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		head, want, _ := strings.Cut(strings.TrimPrefix(block, ">>> "), "\n")
		n++
		if got := principalText(t, caller, head); got != strings.TrimRight(want, "\n") {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", head, got, want)
		}
	}
	if n < atLeast {
		t.Fatalf("read %d statements of the SQL Server answers, want at least %d", n, atLeast)
	}
}

// DATABASE_PRINCIPAL_ID, USER_ID, sp_helprole and sp_helpuser answer what SQL Server 2022 answers over the same principals (1577); every answer was read from it.
func TestPrincipalFunctionsAndProceduresAnswerAsSQLServerDoes(t *testing.T) {
	checkPrincipalAnswers(t, principalCaller, "testdata/principals_oracle.txt", 35)
}

// A role with two members lists both, by user id, and a user that holds four roles has four lines (1577).
func TestARoleWithTwoMembersListsBoth(t *testing.T) {
	owner := tds.Principal{Username: "haystak", Roles: []string{"r408", "db_owner", "db_datareader", "db_datawriter"}}
	checkPrincipalAnswers(t, owner, "testdata/principals_owner_oracle.txt", 5)
}

// A role name and a user name over 25 characters are cut to 25 in the role form of sp_helpuser, and not in the user form (1577).
func TestALongNameIsCutInTheRoleFormOnly(t *testing.T) {
	long := tds.Principal{Username: "caller_with_a_name_over_25_chars", Roles: []string{"role_of_twenty_six_chars_x", "db_datareader"}}
	checkPrincipalAnswers(t, long, "testdata/principals_long_oracle.txt", 6)
}

// A call SQL Server refuses is refused with its number, class, state and text (1577).
func TestPrincipalProceduresRefuseAsSQLServerDoes(t *testing.T) {
	for _, c := range []struct {
		sql, text string
		number    int
		class     uint8
		state     uint8
	}{
		{"EXEC sp_helprole 'nosuch'", "'nosuch' is not a role.", 15409, 11, 1},
		{"EXEC sp_helprole 'dbo'", "'dbo' is not a role.", 15409, 11, 1},
		{"EXEC sp_helprole ''", "'' is not a role.", 15409, 11, 1},
		{"EXEC sp_helprole 'a', 'b'", "Procedure or function sp_helprole has too many arguments specified.", 8144, 16, 2},
		{"EXEC sp_helpuser 'nosuch'", "The name supplied (nosuch) is not a user, role, or aliased login.", 15198, 16, 1},
		{"EXEC sp_helpuser ''", "The name supplied () is not a user, role, or aliased login.", 15198, 16, 1},
		{"EXEC sp_helpuser 'a', 'b'", "Procedure or function sp_helpuser has too many arguments specified.", 8144, 16, 2},
		{"SELECT DATABASE_PRINCIPAL_ID('a', 'b')", "The database_principal_id function requires 0 to 1 arguments.", 189, 15, 1},
	} {
		ctx := tds.WithPrincipal(context.Background(), principalCaller)
		_, _, err := engine.NewSession(inmem.New(), "testdb").ExecBatch(ctx, c.sql)
		if err == nil {
			t.Errorf("%s: no error", c.sql)
			continue
		}
		ne, ok := err.(interface{ SQLNumber() int })
		if !ok {
			t.Errorf("%s: %v carries no number", c.sql, err)
			continue
		}
		class, state := sqlerr.ClassState(err, ne.SQLNumber(), err.Error())
		if err.Error() != c.text || ne.SQLNumber() != c.number || class != c.class || state != c.state {
			t.Errorf("%s\n got Msg %d Level %d State %d %q\nwant Msg %d Level %d State %d %q", c.sql, ne.SQLNumber(), class, state, err.Error(), c.number, c.class, c.state, c.text)
		}
	}
}

// The columns of sp_helpuser are as wide as the longest value in them in bytes, nine where none holds a value, and the role form has its own four (1577; widths read from SQL Server 2022 through a driver).
func TestSpHelpuserColumnsAreAsWideAsSQLServerMakesThem(t *testing.T) {
	ctx := tds.WithPrincipal(context.Background(), principalCaller)
	for _, c := range []struct {
		sql   string
		width []int
	}{
		{"EXEC sp_helpuser", []int{36, 26, 14, 12, 10}},
		{"EXEC sp_helpuser 'dbo'", []int{6, 16, 4, 12, 6}},
		{"EXEC sp_helpuser 'sys'", []int{6, 12, 9, 9, 9}},
		{"EXEC sp_helpuser 'guest'", []int{10, 12, 9, 9, 10}},
		{"EXEC sp_helpuser 'INFORMATION_SCHEMA'", []int{36, 12, 9, 9, 9}},
		{"EXEC sp_helpuser 'haystak'", []int{14, 26, 14, 12, 6}},
	} {
		res, _, err := engine.NewSession(inmem.New(), "testdb").ExecBatch(ctx, c.sql)
		if err != nil || len(res) != 1 {
			t.Fatalf("%s: %v (%d results)", c.sql, err, len(res))
		}
		cols := res[0].Rows.Columns()
		res[0].Rows.Close()
		if len(cols) != 7 {
			t.Fatalf("%s: %d columns, want 7", c.sql, len(cols))
		}
		for i, w := range c.width {
			if cols[i].Type.MaxLen != w || !cols[i].Type.Nullable {
				t.Errorf("%s: column %s is width %d nullable %v, want %d nullable", c.sql, cols[i].Name, cols[i].Type.MaxLen, cols[i].Type.Nullable, w)
			}
		}
		if cols[5].Type.MaxLen != 10 || cols[6].Type.MaxLen != 85 {
			t.Errorf("%s: UserID %d and SID %d wide, want 10 and 85", c.sql, cols[5].Type.MaxLen, cols[6].Type.MaxLen)
		}
	}
	res, _, err := engine.NewSession(inmem.New(), "testdb").ExecBatch(ctx, "EXEC sp_helpuser 'db_owner'")
	if err != nil || len(res) != 1 {
		t.Fatalf("role form: %v", err)
	}
	cols := res[0].Rows.Columns()
	res[0].Rows.Close()
	if len(cols) != 4 || cols[0].Type.MaxLen != 25 || cols[2].Type.MaxLen != 25 || cols[1].Type.Kind != types.Int32 || cols[3].Type.Kind != types.Int32 {
		t.Errorf("role form columns = %+v, want nvarchar(25), int, nvarchar(25), int", cols)
	}
	res, _, err = engine.NewSession(inmem.New(), "testdb").ExecBatch(ctx, "EXEC sp_helprole")
	if err != nil || len(res) != 1 {
		t.Fatalf("sp_helprole: %v", err)
	}
	cols = res[0].Rows.Columns()
	res[0].Rows.Close()
	if len(cols) != 3 || cols[0].Type.MaxLen != 128 || cols[0].Type.Nullable || cols[1].Type.Nullable || cols[2].Type.Nullable {
		t.Errorf("sp_helprole columns = %+v, want nvarchar(128) and two ints, none nullable", cols)
	}
}

// DATABASE_PRINCIPAL_ID answers an int and USER_ID a smallint, as SQL Server types them (1577).
func TestThePrincipalIDFunctionsAnswerAnInt(t *testing.T) {
	ctx := tds.WithPrincipal(context.Background(), principalCaller)
	res, _, err := engine.NewSession(inmem.New(), "testdb").ExecBatch(ctx, "SELECT USER_ID(), DATABASE_PRINCIPAL_ID('dbo'), DATABASE_PRINCIPAL_ID(NULL)")
	if err != nil || len(res) != 1 {
		t.Fatalf("%v (%d results)", err, len(res))
	}
	cols := res[0].Rows.Columns()
	res[0].Rows.Close()
	for i, want := range []types.Kind{types.Int16, types.Int32, types.Int32} {
		if cols[i].Type.Kind != want {
			t.Errorf("column %d is %v, want %v", i, cols[i].Type.Kind, want)
		}
	}
}
