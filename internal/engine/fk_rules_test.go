// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

type fkBackend struct{ typedBackend }

func (b fkBackend) Describe(ctx context.Context) (catalog.Schema, error) {
	s, err := b.typedBackend.Describe(ctx)
	pk := func(name string) catalog.Table {
		return catalog.Table{Name: name, Columns: []catalog.Column{intCol("a", false)}, PrimaryKey: []string{"a"}}
	}
	fa := catalog.Table{Name: "fa", Columns: []catalog.Column{intCol("a", false), intCol("b", false)}, PrimaryKey: []string{"a"},
		Indexes: []catalog.Index{{Name: "UQ_fa_ab", Columns: []string{"a", "b"}, Unique: true}}}
	fb := catalog.Table{Name: "fb", Columns: []catalog.Column{intCol("id", false), intCol("x", false), intCol("y", false), intCol("p", true), intCol("q", false)}, PrimaryKey: []string{"id"},
		ForeignKeys: []catalog.ForeignKey{
			{Name: "fk_cascade", Columns: []string{"p"}, RefTable: "fa", RefColumns: []string{"a"}, UpdateRule: catalog.SetNull, DeleteRule: catalog.Cascade},
			{Name: "fk_default", Columns: []string{"q"}, RefTable: "fa2", RefColumns: []string{"a"}, UpdateRule: catalog.SetDefault, DeleteRule: catalog.SetDefault},
			{Name: "my_fk_two", Columns: []string{"x", "y"}, RefTable: "fa", RefColumns: []string{"a", "b"}},
		}}
	fc := catalog.Table{Name: "fc", Columns: []catalog.Column{intCol("id", false), intCol("parent", true), intCol("parent2", true)}, PrimaryKey: []string{"id"},
		ForeignKeys: []catalog.ForeignKey{
			{Name: "fk_self", Columns: []string{"parent"}, RefTable: "fc", RefColumns: []string{"id"}},
			{Name: "fk_self2", Columns: []string{"parent2"}, RefTable: "fc", RefColumns: []string{"id"}},
		}}
	fd := catalog.Table{Name: "fd", Columns: []catalog.Column{intCol("id", false), intCol("p", true), intCol("q", true), intCol("r", true)}, PrimaryKey: []string{"id"},
		ForeignKeys: []catalog.ForeignKey{
			{Name: "fk_uc", Columns: []string{"p"}, RefTable: "fa2", RefColumns: []string{"a"}, UpdateRule: catalog.Cascade},
			{Name: "fk_dn", Columns: []string{"q"}, RefTable: "fa3", RefColumns: []string{"a"}, DeleteRule: catalog.SetNull},
			{Name: "fk_both", Columns: []string{"r"}, RefTable: "fa4", RefColumns: []string{"a"}, UpdateRule: catalog.Cascade, DeleteRule: catalog.Cascade},
		}}
	fe := catalog.Table{Name: "fe", Columns: []catalog.Column{intCol("id", false), intCol("p", true)}, PrimaryKey: []string{"id"},
		ForeignKeys: []catalog.ForeignKey{{Columns: []string{"p"}, RefTable: "fa5", RefColumns: []string{"a"}}}}
	s.Tables = append(s.Tables, fa, pk("fa2"), pk("fa3"), pk("fa4"), pk("fa5"), fb, fc, fd, fe)
	return s, err
}

func fkeysText(rows [][]any) string {
	var out [][]any
	for _, r := range rows {
		out = append(out, []any{r[2], r[3], r[6], r[7], r[8], r[9], r[10], r[11], r[12]})
	}
	return rowText(out)
}

type fkCase struct{ sql, want string }

func runFkCases(t *testing.T, cases []fkCase, text func([][]any) string) {
	t.Helper()
	b := fkBackend{typedBackend{inmem.New()}}
	for _, c := range cases {
		rows, err := queryRows(b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := text(rows); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}

// A foreign key answers its own name and its ON UPDATE and ON DELETE rules in the views and procedures that list it (1477); every expected row was read from SQL Server 2022 over the same tables.
func TestForeignKeyNamesAndRulesAreSqlServers(t *testing.T) {
	runFkCases(t, []fkCase{
		{`SELECT name, update_referential_action, update_referential_action_desc, delete_referential_action, delete_referential_action_desc FROM sys.foreign_keys WHERE parent_object_id IN (OBJECT_ID('fb'), OBJECT_ID('fc'), OBJECT_ID('fd')) ORDER BY name`,
			"fk_both|1|CASCADE|1|CASCADE ; fk_cascade|2|SET_NULL|1|CASCADE ; fk_default|3|SET_DEFAULT|3|SET_DEFAULT ; fk_dn|0|NO_ACTION|2|SET_NULL ; fk_self|0|NO_ACTION|0|NO_ACTION ; fk_self2|0|NO_ACTION|0|NO_ACTION ; fk_uc|1|CASCADE|0|NO_ACTION ; my_fk_two|0|NO_ACTION|0|NO_ACTION"},
		{`SELECT name, type, type_desc FROM sys.objects WHERE type = 'F' AND name IN ('fk_cascade','my_fk_two','fk_both') ORDER BY name`,
			"fk_both|F |FOREIGN_KEY_CONSTRAINT ; fk_cascade|F |FOREIGN_KEY_CONSTRAINT ; my_fk_two|F |FOREIGN_KEY_CONSTRAINT"},
		{`SELECT fk.name, OBJECT_NAME(fk.parent_object_id), OBJECT_NAME(fk.referenced_object_id) FROM sys.foreign_keys fk WHERE fk.parent_object_id = OBJECT_ID('fb') ORDER BY fk.name`,
			"fk_cascade|fb|fa ; fk_default|fb|fa2 ; my_fk_two|fb|fa"},
		{`SELECT CASE WHEN OBJECT_ID('fk_cascade') IS NULL THEN 0 ELSE 1 END, CASE WHEN OBJECT_ID('FK_FB_FA') IS NULL THEN 0 ELSE 1 END, CASE WHEN OBJECT_ID('FK_fb_fa') IS NULL THEN 0 ELSE 1 END, CASE WHEN OBJECT_ID('my_fk_two','F') IS NULL THEN 0 ELSE 1 END, CASE WHEN OBJECT_ID('MY_FK_TWO') IS NULL THEN 0 ELSE 1 END`,
			"1|0|0|1|1"},
		{`SELECT OBJECT_NAME(OBJECT_ID('fk_cascade')), OBJECTPROPERTY(OBJECT_ID('fk_cascade'), 'IsForeignKey')`, "fk_cascade|1"},
		{`SELECT OBJECTPROPERTY(OBJECT_ID('fk_cascade'), 'CnstIsDeleteCascade'), OBJECTPROPERTY(OBJECT_ID('fk_cascade'), 'CnstIsUpdateCascade'), OBJECTPROPERTY(OBJECT_ID('fk_uc'), 'CnstIsDeleteCascade'), OBJECTPROPERTY(OBJECT_ID('fk_uc'), 'CnstIsUpdateCascade'), OBJECTPROPERTY(OBJECT_ID('fk_both'), 'CnstIsDeleteCascade'), OBJECTPROPERTY(OBJECT_ID('fk_both'), 'CnstIsUpdateCascade'), OBJECTPROPERTY(OBJECT_ID('my_fk_two'), 'CnstIsDeleteCascade'), OBJECTPROPERTY(OBJECT_ID('fk_default'), 'CnstIsUpdateCascade')`, "1|0|0|1|1|1|0|0"},
		{`SELECT OBJECT_NAME(OBJECT_ID('my_fk_two')), OBJECT_NAME(OBJECT_ID('PK_fb')), OBJECT_NAME(OBJECT_ID('fb'))`, "my_fk_two|PK_fb|fb"},
		{`SELECT CONSTRAINT_NAME, UPDATE_RULE, DELETE_RULE FROM INFORMATION_SCHEMA.REFERENTIAL_CONSTRAINTS WHERE CONSTRAINT_NAME IN ('fk_both','fk_cascade','fk_default','fk_dn','fk_self','fk_self2','fk_uc','my_fk_two') ORDER BY CONSTRAINT_NAME`,
			"fk_both|CASCADE|CASCADE ; fk_cascade|SET NULL|CASCADE ; fk_default|SET DEFAULT|SET DEFAULT ; fk_dn|NO ACTION|SET NULL ; fk_self|NO ACTION|NO ACTION ; fk_self2|NO ACTION|NO ACTION ; fk_uc|CASCADE|NO ACTION ; my_fk_two|NO ACTION|NO ACTION"},
		{`SELECT CONSTRAINT_NAME, UNIQUE_CONSTRAINT_NAME, MATCH_OPTION FROM INFORMATION_SCHEMA.REFERENTIAL_CONSTRAINTS WHERE CONSTRAINT_NAME IN ('fk_both','fk_cascade','fk_default','fk_dn','fk_self','fk_self2','fk_uc','my_fk_two') ORDER BY CONSTRAINT_NAME`,
			"fk_both|PK_fa4|SIMPLE ; fk_cascade|PK_fa|SIMPLE ; fk_default|PK_fa2|SIMPLE ; fk_dn|PK_fa3|SIMPLE ; fk_self|PK_fc|SIMPLE ; fk_self2|PK_fc|SIMPLE ; fk_uc|PK_fa2|SIMPLE ; my_fk_two|UQ_fa_ab|SIMPLE"},
		{`SELECT CONSTRAINT_NAME, TABLE_NAME, CONSTRAINT_TYPE FROM INFORMATION_SCHEMA.TABLE_CONSTRAINTS WHERE CONSTRAINT_TYPE = 'FOREIGN KEY' AND TABLE_NAME IN ('fb','fc','fd') ORDER BY CONSTRAINT_NAME`,
			"fk_both|fd|FOREIGN KEY ; fk_cascade|fb|FOREIGN KEY ; fk_default|fb|FOREIGN KEY ; fk_dn|fd|FOREIGN KEY ; fk_self|fc|FOREIGN KEY ; fk_self2|fc|FOREIGN KEY ; fk_uc|fd|FOREIGN KEY ; my_fk_two|fb|FOREIGN KEY"},
		{`SELECT CONSTRAINT_NAME, TABLE_NAME, COLUMN_NAME, ORDINAL_POSITION FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE WHERE TABLE_NAME = 'fb' ORDER BY CONSTRAINT_NAME, ORDINAL_POSITION`,
			"fk_cascade|fb|p|1 ; fk_default|fb|q|1 ; my_fk_two|fb|x|1 ; my_fk_two|fb|y|2 ; PK_fb|fb|id|1"},
		{`SELECT CONSTRAINT_NAME, COLUMN_NAME FROM INFORMATION_SCHEMA.CONSTRAINT_COLUMN_USAGE WHERE TABLE_NAME = 'fb' ORDER BY CONSTRAINT_NAME, COLUMN_NAME`,
			"fk_cascade|p ; fk_default|q ; my_fk_two|x ; my_fk_two|y ; PK_fb|id"},
		{`SELECT CONSTRAINT_NAME FROM INFORMATION_SCHEMA.CONSTRAINT_TABLE_USAGE WHERE TABLE_NAME = 'fb' ORDER BY 1`, "fk_cascade ; fk_default ; my_fk_two ; PK_fb"},
		{`SELECT OBJECT_NAME(constraint_object_id), constraint_column_id, COL_NAME(parent_object_id, parent_column_id), COL_NAME(referenced_object_id, referenced_column_id) FROM sys.foreign_key_columns WHERE parent_object_id = OBJECT_ID('fb') ORDER BY 1, 2`,
			"fk_cascade|1|p|a ; fk_default|1|q|a ; my_fk_two|1|x|a ; my_fk_two|2|y|b"},
	}, rowText)
}

// sp_fkeys answers the key's name and its rules as numbers; a call that names the referenced table reads the four rules, one that names only the referencing table reads CASCADE as 0 and every other rule as 1, as SQL Server does.
func TestSpFkeysAnswersTheKeysNameAndRules(t *testing.T) {
	runFkCases(t, []fkCase{
		{"EXEC sp_fkeys @pktable_name='fa'", "fa|a|fb|p|1|2|0|fk_cascade|PK_fa ; fa|a|fb|x|1|1|1|my_fk_two|UQ_fa_ab ; fa|b|fb|y|2|1|1|my_fk_two|UQ_fa_ab"},
		{"EXEC sp_fkeys @pktable_name='fa2'", "fa2|a|fb|q|1|3|3|fk_default|PK_fa2 ; fa2|a|fd|p|1|0|1|fk_uc|PK_fa2"},
		{"EXEC sp_fkeys @pktable_name='fa', @fktable_name='fb'", "fa|a|fb|p|1|2|0|fk_cascade|PK_fa ; fa|a|fb|x|1|1|1|my_fk_two|UQ_fa_ab ; fa|b|fb|y|2|1|1|my_fk_two|UQ_fa_ab"},
		{"EXEC sp_fkeys @fktable_name='fb'", "fa|a|fb|p|1|1|0|fk_cascade|PK_fa ; fa|a|fb|x|1|1|1|my_fk_two|UQ_fa_ab ; fa|b|fb|y|2|1|1|my_fk_two|UQ_fa_ab ; fa2|a|fb|q|1|1|1|fk_default|PK_fa2"},
		{"EXEC sp_fkeys @fktable_name='fc'", "fc|id|fc|parent|1|1|1|fk_self|PK_fc ; fc|id|fc|parent2|1|1|1|fk_self2|PK_fc"},
		{"EXEC sp_fkeys @pktable_name='fc'", "fc|id|fc|parent|1|1|1|fk_self|PK_fc ; fc|id|fc|parent2|1|1|1|fk_self2|PK_fc"},
		{"EXEC sp_fkeys @fktable_name='fd'", "fa2|a|fd|p|1|0|1|fk_uc|PK_fa2 ; fa3|a|fd|q|1|1|1|fk_dn|PK_fa3 ; fa4|a|fd|r|1|0|0|fk_both|PK_fa4"},
		{"EXEC sp_fkeys @pktable_name='fa2', @fktable_name='fd'", "fa2|a|fd|p|1|0|1|fk_uc|PK_fa2"},
		{"EXEC sp_fkeys @pktable_name='fa3'", "fa3|a|fd|q|1|1|2|fk_dn|PK_fa3"},
		{"EXEC sp_fkeys @pktable_name='fa4'", "fa4|a|fd|r|1|0|0|fk_both|PK_fa4"},
	}, fkeysText)
}

// A key the backend gives no name or rule answers what it answered before (1477): FK_<table>_<parent> and NO ACTION.
func TestAForeignKeyWithNoNameOrRuleKeepsItsSynthesizedName(t *testing.T) {
	runFkCases(t, []fkCase{
		{"EXEC sp_fkeys @fktable_name='fe'", "fa5|a|fe|p|1|1|1|FK_fe_fa5|PK_fa5"},
		{"EXEC sp_fkeys @pktable_name='fa5', @fktable_name='fe'", "fa5|a|fe|p|1|1|1|FK_fe_fa5|PK_fa5"},
		{`SELECT name, update_referential_action_desc, delete_referential_action_desc FROM sys.foreign_keys WHERE parent_object_id = OBJECT_ID('fe')`, "FK_fe_fa5|NO_ACTION|NO_ACTION"},
		{`SELECT CONSTRAINT_NAME, UPDATE_RULE, DELETE_RULE FROM INFORMATION_SCHEMA.REFERENTIAL_CONSTRAINTS WHERE CONSTRAINT_NAME = 'FK_fe_fa5'`, "FK_fe_fa5|NO ACTION|NO ACTION"},
		{`SELECT CASE WHEN OBJECT_ID('FK_fe_fa5') IS NULL THEN 0 ELSE 1 END`, "1"},
	}, func(rows [][]any) string {
		if len(rows) > 0 && len(rows[0]) == 14 {
			return fkeysText(rows)
		}
		return rowText(rows)
	})
}

// sp_helpconstraint lists each foreign key under its own name, in the order the table declares them.
func TestSpHelpconstraintNamesTheForeignKeys(t *testing.T) {
	b := fkBackend{typedBackend{inmem.New()}}
	rows, err := queryRows(b, "EXEC sp_helpconstraint 'fb'")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range rows {
		if r[0] == "FOREIGN KEY" {
			names = append(names, r[1].(string))
		}
	}
	if got := strings.Join(names, ","); got != "fk_cascade,fk_default,my_fk_two" {
		t.Errorf("foreign keys listed %q; want fk_cascade,fk_default,my_fk_two", got)
	}
}

func TestReferentialActionText(t *testing.T) {
	for a, want := range map[catalog.ReferentialAction]string{catalog.NoAction: "NO ACTION", catalog.Cascade: "CASCADE", catalog.SetNull: "SET NULL", catalog.SetDefault: "SET DEFAULT", catalog.ReferentialAction(9): "NO ACTION"} {
		if got := a.String(); got != want {
			t.Errorf("ReferentialAction(%d) = %q; want %q", int(a), got, want)
		}
	}
}
