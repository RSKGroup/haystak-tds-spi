// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// unitsBackend holds the table the answers of SQL Server 2022 below were read over: an nvarchar and a varchar column, rows with a character above U+FFFF (an emoji), without one, empty of it and NULL.
func unitsBackend(t *testing.T) *inmem.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	table := catalog.Table{Name: "u6t", Columns: []catalog.Column{
		{Name: "Id", Type: types.Type{Kind: types.Int32, Name: "int"}},
		{Name: "v", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 40, Nullable: true}},
		{Name: "c", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 40, Nullable: true}},
	}}
	if err := b.CreateTable(ctx, &table); err != nil {
		t.Fatal(err)
	}
	const e = "\U0001F600"
	rows := [][]any{
		{int64(1), "a" + e + "b", "abx"},
		{int64(2), e, "abc"},
		{int64(3), "ab", "xab"},
		{int64(4), e + e + " x", "ab"},
		{int64(5), "x" + e + "y" + e + "z", "a\nb"},
		{int64(6), nil, nil},
	}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "u6t", Rows: rows}); err != nil {
		t.Fatal(err)
	}
	return b
}

// LEN, CHARINDEX, LEFT, RIGHT, SUBSTRING, STUFF, REVERSE and PATINDEX count a character above U+FFFF as two, as SQL Server counts UTF-16 units, and PATINDEX ends where its pattern ends, reads a set of the form [^x] and [%], and lets % and _ take a line break; every answer was read from SQL Server 2022 over the same table and constants.
func TestTextFunctionsCountUTF16UnitsAsSQLServerDoes(t *testing.T) {
	raw, err := os.ReadFile("testdata/utf16_units_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	b := unitsBackend(t)
	n := 0
	for _, block := range strings.Split(string(raw), "<<<\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		head, want, _ := strings.Cut(strings.TrimPrefix(block, ">>> "), "\n")
		n++
		if got := nullabilityText(b, head); got != strings.TrimRight(want, "\n") {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", head, got, want)
		}
	}
	if n < 21 {
		t.Fatalf("read %d statements of the SQL Server answers, want at least 21", n)
	}
}
