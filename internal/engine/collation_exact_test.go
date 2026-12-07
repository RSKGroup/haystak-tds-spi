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

// exactBackend is the table called name of rows: their texts in a varchar column g and an nvarchar column u. CM holds nineteen spellings of eleven words and a NULL, CH hyphens, an apostrophe, an underscore, a space and accents.
func exactBackend(t *testing.T, name string, rows []exactRow) tds.Backend {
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
	for _, r := range rows {
		sql := fmt.Sprintf("INSERT INTO %s (Id) VALUES (%d)", name, r.id)
		if !r.null {
			text := strings.ReplaceAll(r.text, "'", "''")
			sql = fmt.Sprintf("INSERT INTO %s (Id, g, u) VALUES (%d, '%s', N'%s')", name, r.id, text, text)
		}
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	return b
}

// A text under a _CS_ or _BIN collation keeps its letters of another case apart in DISTINCT, COUNT(DISTINCT), a window PARTITION BY and a set operation (1529): COUNT(DISTINCT g COLLATE Latin1_General_CS_AS) over nineteen spellings is 19, not 11. Each answer is SQL Server 2022's for the statement as written (gen_cases.py).
func TestACaseSensitiveCollationKeepsTheCaseVariantsOfADistinctText(t *testing.T) {
	b := exactBackend(t, "CM", exactRows)
	for _, c := range exactCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}

// A * in a select list that holds the COLLATE keeps its place: the rows share one Id, so only the texts tell them apart.
func TestACaseSensitiveCollationAmongStarColumnsKeepsItsPlace(t *testing.T) {
	b := exactBackend(t, "CM", exactStarRows)
	for _, c := range exactStarCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}

// An ORDER BY of the position or the alias of a select item written with a COLLATE orders by that collation, in a plain, a DISTINCT, a TOP, a grouped, a windowed and a set-operation SELECT (1530): over `jones, Jones, ...` `SELECT g COLLATE Latin1_General_CS_AS AS v FROM CM ORDER BY v` is `jones ; Jones`, not the order of Id.
func TestAnOrderByOfAPositionOrAnAliasReadsTheCollateOfItsSelectItem(t *testing.T) {
	b := exactBackend(t, "CM", exactRows)
	for _, c := range selOrderCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}

// MIN and MAX of a text under a COLLATE compare by the collation (1531): over `Zed` and `zed` `MAX(g COLLATE Latin1_General_CS_AS)` is `Zed`, a capital after its small letter, and under `_BIN` it is `zed`; a window MIN and MAX, a grouped one, one in an expression, in HAVING and in a window ORDER BY follow it.
func TestMinAndMaxOfATextUnderACollateCompareByTheCollation(t *testing.T) {
	b := exactBackend(t, "CM", exactRows)
	for _, c := range minMaxCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}

// A COLLATE orders the punctuation as its own family does: a _CS_ name by the Windows word sort (a hyphen weighs nothing before the letters), a SQL_ name by the SQL sort order of a varchar and the word sort of an nvarchar, a _BIN name by code point, for MIN, MAX, ORDER BY, DISTINCT and a set operation through UPPER, LOWER and a window (1529, 1530, 1531).
func TestACollateOrdersPunctuationAsItsFamilyDoes(t *testing.T) {
	b := exactBackend(t, "CH", kindRows)
	for _, c := range kindCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
