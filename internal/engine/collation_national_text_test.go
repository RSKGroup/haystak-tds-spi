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

type nationalRow = struct {
	id   int
	g, u string
	null bool
}

// textBackend is a table of an int Id, a varchar g and an nvarchar u, each row with its own texts.
func textBackend(t *testing.T, name string, rows []nationalRow) tds.Backend {
	t.Helper()
	b := inmem.New()
	col := func(name string, k types.Kind, typeName string, n int) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: k, Name: typeName, MaxLen: n, Nullable: true}}
	}
	def := &catalog.Table{Name: name, Columns: []catalog.Column{
		col("Id", types.Int32, "int", 0), col("g", types.String, "varchar", 40), col("u", types.String, "nvarchar", 40),
	}}
	if err := b.CreateTable(context.Background(), def); err != nil {
		t.Fatal(err)
	}
	q := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	for _, r := range rows {
		sql := fmt.Sprintf("INSERT INTO %s (Id) VALUES (%d)", name, r.id)
		if !r.null {
			sql = fmt.Sprintf("INSERT INTO %s (Id, g, u) VALUES (%d, '%s', N'%s')", name, r.id, q(r.g), q(r.u))
		}
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	return b
}

// LIKE, CHARINDEX, PATINDEX, REPLACE and NULLIF of an nvarchar find text equal by its expansions (ae and the ligature, ss and the sharp s) and count a trailing blank of the text (1558): LIKE N'aesop' takes AESOP and the ligature spelling, a _ or a [set] takes the whole ligature, CHARINDEX(N'a', ligature) is 0, a varchar keeps its own rules. Each answer is SQL Server 2022's for the statement as written (gen2.py).
func TestAnNvarcharSearchFindsTextItsExpansionsEqual(t *testing.T) {
	b := textBackend(t, "CN", nationalTextRows)
	for _, c := range nationalTextCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
