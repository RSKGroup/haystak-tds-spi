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
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// helpBackend is the example store with the tables the sp_helpconstraint answers of SQL Server 2022 were read from (1540).
type helpBackend struct{ *inmem.Backend }

func (b helpBackend) Describe(ctx context.Context) (catalog.Schema, error) {
	s, err := b.Backend.Describe(ctx)
	tables := append([]catalog.Table(nil), s.Tables...)
	for i, t := range tables {
		if t.Name == "products" {
			cols := append([]catalog.Column(nil), t.Columns...)
			for j := range cols {
				if cols[j].Default != "" {
					cols[j].Default = "(getdate())"
				}
			}
			tables[i].Columns = cols
		}
	}
	key := func(name string, cols ...string) catalog.Table {
		t := catalog.Table{Name: name, PrimaryKey: cols}
		for _, c := range cols {
			t.Columns = append(t.Columns, intCol(c, false))
		}
		return t
	}
	withDefault := func(c catalog.Column, def string) catalog.Column { c.Default = def; return c }
	child := catalog.Table{Name: "hc_child",
		Columns:    []catalog.Column{intCol("id", false), withDefault(intCol("pa", true), "((1))"), withDefault(intCol("pb", true), "((2))"), withDefault(intCol("q", false), "((7))"), intCol("r", true)},
		PrimaryKey: []string{"id"},
		Indexes:    []catalog.Index{{Name: "UQ_hc_child", Columns: []string{"q", "r"}, Unique: true}},
		Checks:     []catalog.Check{{Name: "CK_hc_child_r", Expression: "([r]>(0))"}, {Name: "CK_hc_child_tbl", Expression: "([pa] IS NULL OR [q]>(0))"}},
		ForeignKeys: []catalog.ForeignKey{
			{Name: "FK_hc_self", Columns: []string{"id"}, RefTable: "hc_child", RefColumns: []string{"id"}},
			{Name: "FK_hc_setnull", Columns: []string{"r"}, RefTable: "hc_parent2", RefColumns: []string{"a"}, DeleteRule: catalog.SetNull, UpdateRule: catalog.Cascade},
			{Name: "FK_hc_default", Columns: []string{"q"}, RefTable: "hc_parent3", RefColumns: []string{"a"}, DeleteRule: catalog.SetDefault, UpdateRule: catalog.SetDefault},
			{Name: "FK_hc_cascade", Columns: []string{"pa", "pb"}, RefTable: "hc_parent", RefColumns: []string{"a", "b"}, DeleteRule: catalog.Cascade},
		}}
	ord := catalog.Table{Name: "hc_ord",
		Columns: []catalog.Column{intCol("id", false), intCol("x", true), intCol("y", true), withDefault(intCol("z", true), "((1))"), withDefault(intCol("w", true), "((2))"), intCol("v", true), intCol("u", true)},
		Indexes: []catalog.Index{{Name: "pk_x", Columns: []string{"id"}, Unique: true, Primary: true, Clustered: true},
			{Name: "UQ_z", Columns: []string{"u"}, Unique: true}, {Name: "UQ_1", Columns: []string{"v"}, Unique: true}},
		Checks: []catalog.Check{{Name: "ck_b", Expression: "([x]>(0))"}, {Name: "CK_A", Expression: "([y]>(0))"}}}
	hq := key("hq", "id")
	hq.Columns = append(hq.Columns, intCol("p", true))
	hq.ForeignKeys = []catalog.ForeignKey{{Name: "FK_hq_hp", Columns: []string{"p"}, RefTable: "HP"}} // a backend may spell the table and leave the key columns to its primary key
	more := func(name string, fks ...catalog.ForeignKey) catalog.Table {
		t := key(name, "id")
		t.Columns = append(t.Columns, intCol("p", true), intCol("q", true))
		t.ForeignKeys = fks
		return t
	}
	hr := more("hr", catalog.ForeignKey{Name: "FK_hr_hp2", Columns: []string{"q"}, RefTable: "hp", RefColumns: []string{"a"}}, catalog.ForeignKey{Name: "FK_hr_hp", Columns: []string{"p"}, RefTable: "hp", RefColumns: []string{"a"}})
	ha := more("ha", catalog.ForeignKey{Name: "FK_ha_hp", Columns: []string{"p"}, RefTable: "hp", RefColumns: []string{"a"}})
	s.Tables = append(tables, key("hc_parent", "a", "b"), key("hc_parent2", "a"), key("hc_parent3", "a"), key("hp", "a"), hq, hr, ha, child, ord)
	return s, err
}

// helpText is a batch's answer as SQL Server's client prints it without headings: each row on a line, a blank line after each result set, and each message on a line of its own.
func helpText(t *testing.T, sql string) string {
	t.Helper()
	res, _, err := engine.NewSession(helpBackend{inmem.New()}, "testdb").ExecBatch(context.Background(), sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	var sb strings.Builder
	for _, r := range res {
		if r.Info != nil {
			sb.WriteString(r.Info.Message + "\n")
			continue
		}
		for r.Rows.Next() {
			v, err := r.Rows.Values()
			if err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
			cells := make([]string, len(v))
			for i, c := range v {
				cells[i] = "NULL"
				if c != nil {
					cells[i] = fmt.Sprint(c)
				}
			}
			sb.WriteString(strings.Join(cells, "|") + "\n")
		}
		r.Rows.Close()
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// sp_helpconstraint answers the name of the object, the seven columns of its constraints in the order of their names with the table a foreign key references on a row of its own, and the foreign keys that reference it, or the sentence that none does; every answer was read from SQL Server 2022 over the same tables (1540).
func TestSpHelpconstraintAnswersAsSqlServerDoes(t *testing.T) {
	raw, err := os.ReadFile("testdata/helpconstraint_oracle.txt")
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
		if got := helpText(t, head); got != strings.TrimRight(want, "\n") {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", head, got, want)
		}
	}
	if n < 24 {
		t.Fatalf("read %d statements of the SQL Server answers, want at least 24", n)
	}
}

// A call SQL Server refuses is refused with its number, state and text (1540).
func TestSpHelpconstraintRefusesAsSqlServerDoes(t *testing.T) {
	for _, c := range []struct {
		sql, text string
		number    int
		state     uint8
	}{
		{"EXEC sp_helpconstraint", "Procedure or function 'sp_helpconstraint' expects parameter '@objname', which was not supplied.", 201, 4},
		{"EXEC sp_helpconstraint @nomsg = 'nomsg'", "Procedure or function 'sp_helpconstraint' expects parameter '@objname', which was not supplied.", 201, 4},
		{"EXEC sp_helpconstraint 'nosuch'", "The object 'nosuch' does not exist in database 'testdb' or is invalid for this operation.", 15009, 1},
		{"EXEC sp_helpconstraint 'other.products'", "The object 'other.products' does not exist in database 'testdb' or is invalid for this operation.", 15009, 1},
		{"EXEC sp_helpconstraint ''", "The object '' does not exist in database 'testdb' or is invalid for this operation.", 15009, 1},
		{"EXEC sp_helpconstraint NULL", "The object '(null)' does not exist in database 'testdb' or is invalid for this operation.", 15009, 1},
		{"EXEC sp_helpconstraint 'master.dbo.products'", "The database name component of the object qualifier must be the name of the current database.", 15250, 1},
		{"EXEC sp_helpconstraint 'hc_parent', 'nomsg', 'extra'", "Procedure or function sp_helpconstraint has too many arguments specified.", 8144, 2},
	} {
		_, _, err := engine.NewSession(helpBackend{inmem.New()}, "testdb").ExecBatch(context.Background(), c.sql)
		if err == nil {
			t.Errorf("%s: no error", c.sql)
			continue
		}
		ne, ok := err.(interface {
			SQLNumber() int
			SQLState() uint8
		})
		if !ok {
			t.Errorf("%s: %v carries no number", c.sql, err)
			continue
		}
		if err.Error() != c.text || ne.SQLNumber() != c.number || ne.SQLState() != c.state {
			t.Errorf("%s\n got Msg %d State %d %q\nwant Msg %d State %d %q", c.sql, ne.SQLNumber(), ne.SQLState(), err.Error(), c.number, c.state, c.text)
		}
	}
}

// Exec answers the last result set of the statement, not the message after it (1540).
func TestExecAnswersTheLastResultSetNotTheMessageAfterIt(t *testing.T) {
	rs, _, _, err := engine.NewSession(helpBackend{inmem.New()}, "testdb").Exec(context.Background(), "EXEC sp_helpconstraint 'product_tags'")
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	if cols := rs.Columns(); len(cols) != 7 || cols[0].Name != "constraint_type" {
		t.Errorf("the last result set has columns %v; want the seven of the constraint list", cols)
	}
}

// Under SET FMTONLY ON the statement answers the shape of its result sets and no message (1540).
func TestSpHelpconstraintUnderFmtonlySendsNoMessage(t *testing.T) {
	res, _, err := engine.NewSession(helpBackend{inmem.New()}, "testdb").ExecBatch(context.Background(), "SET FMTONLY ON; EXEC sp_helpconstraint 'sales'")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Info != nil {
			t.Errorf("a message %q under FMTONLY", r.Info.Message)
		}
	}
}
