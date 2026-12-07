// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// defaultOrderBackend is the table CL: the texts of defaultRows in a varchar column g and an nvarchar column u, and a row of NULLs.
func defaultOrderBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	col := func(name string, k types.Kind, typeName string, n int) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: k, Name: typeName, MaxLen: n, Nullable: true}}
	}
	def := &catalog.Table{Name: "CL", Columns: []catalog.Column{
		col("Id", types.Int32, "int", 0), col("g", types.String, "varchar", 40), col("u", types.String, "nvarchar", 40),
	}}
	if err := b.CreateTable(context.Background(), def); err != nil {
		t.Fatal(err)
	}
	for _, r := range defaultRows {
		sql := fmt.Sprintf("INSERT INTO CL (Id) VALUES (%d)", r.id)
		if !r.null {
			text := strings.ReplaceAll(r.text, "'", "''")
			sql = fmt.Sprintf("INSERT INTO CL (Id, g, u) VALUES (%d, '%s', N'%s')", r.id, text, text)
		}
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	return b
}

// The default collation (SQL_Latin1_General_CP1_CI_AS) orders and equates a varchar by the SQL sort order of code page 1252 (1533): punctuation before the digits, the digits before the letters, an accented letter inside its base letter, a capital equal to its small letter. Each answer is SQL Server 2022's for the statement as written (gen_cases.py).
func TestTheDefaultCollationOrdersAVarcharAsSQLServerDoes(t *testing.T) {
	b := defaultOrderBackend(t)
	for _, c := range defaultCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}

// The same texts in an nvarchar column u: the Windows rules of the same locale (1533), under which a hyphen, an apostrophe and a control character count only to break a tie by their place, Æ equals ae and ß equals ss, and a text beside an N'..' operand is read as an nvarchar. Each answer is SQL Server 2022's (gen_cases.py).
func TestTheDefaultCollationOrdersAnNvarcharAsSQLServerDoes(t *testing.T) {
	b := defaultOrderBackend(t)
	for _, c := range nationalCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
