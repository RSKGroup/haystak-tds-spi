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

type exactRow = struct {
	id   int
	text string
	null bool
}

// exactBackend is the table CM of rows: their texts (nineteen spellings of eleven words, and a NULL) in a varchar column g and an nvarchar column u.
func exactBackend(t *testing.T, rows []exactRow) tds.Backend {
	t.Helper()
	b := inmem.New()
	col := func(name string, k types.Kind, typeName string, n int) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: k, Name: typeName, MaxLen: n, Nullable: true}}
	}
	def := &catalog.Table{Name: "CM", Columns: []catalog.Column{
		col("Id", types.Int32, "int", 0), col("g", types.String, "varchar", 40), col("u", types.String, "nvarchar", 40),
	}}
	if err := b.CreateTable(context.Background(), def); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		sql := fmt.Sprintf("INSERT INTO CM (Id) VALUES (%d)", r.id)
		if !r.null {
			text := strings.ReplaceAll(r.text, "'", "''")
			sql = fmt.Sprintf("INSERT INTO CM (Id, g, u) VALUES (%d, '%s', N'%s')", r.id, text, text)
		}
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	return b
}

// A text under a _CS_ or _BIN collation keeps its letters of another case apart in DISTINCT, COUNT(DISTINCT), a window PARTITION BY and a set operation (1529): COUNT(DISTINCT g COLLATE Latin1_General_CS_AS) over nineteen spellings is 19, not 11. Each answer is SQL Server 2022's for the statement as written (gen_cases.py).
func TestACaseSensitiveCollationKeepsTheCaseVariantsOfADistinctText(t *testing.T) {
	b := exactBackend(t, exactRows)
	for _, c := range exactCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}

// A * in a select list that holds the COLLATE keeps its place: the rows share one Id, so only the texts tell them apart.
func TestACaseSensitiveCollationAmongStarColumnsKeepsItsPlace(t *testing.T) {
	b := exactBackend(t, exactStarRows)
	for _, c := range exactStarCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}

// An ORDER BY of the position or the alias of a select item written with a COLLATE orders by that collation, in a plain, a DISTINCT, a TOP, a grouped, a windowed and a set-operation SELECT (1530): over `jones, Jones, ...` `SELECT g COLLATE Latin1_General_CS_AS AS v FROM CM ORDER BY v` is `jones ; Jones`, not the order of Id.
func TestAnOrderByOfAPositionOrAnAliasReadsTheCollateOfItsSelectItem(t *testing.T) {
	b := exactBackend(t, exactRows)
	for _, c := range selOrderCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
