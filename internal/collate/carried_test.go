// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package collate_test

import (
	"maps"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/collate"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// The columns a derived table or a WITH name answers carry the COLLATE of the select item they came from, by name: through an alias, a nested derived table, a * and a function that keeps the collation, in the first or any SELECT of a set operation, and not where two sources answer one name with another COLLATE each (1559).
func TestACarriedCollateFollowsTheNameOfItsColumn(t *testing.T) {
	const cs, bin, ci = "Latin1_General_CS_AS", "Latin1_General_BIN", "Latin1_General_CI_AS"
	inner := "(SELECT g COLLATE " + cs + " AS v, h AS plain FROM t) x"
	for _, c := range []struct {
		sql  string
		want map[string]string
	}{
		{"SELECT g COLLATE " + cs + " AS v, h FROM t", map[string]string{"v": cs}},
		{"SELECT g COLLATE " + cs + " FROM t", nil}, // a column with no name is read by nobody
		{"SELECT v FROM " + inner, map[string]string{"v": cs}},
		{"SELECT V FROM " + inner, map[string]string{"v": cs}},
		{"SELECT x.v FROM " + inner, map[string]string{"v": cs}},
		{"SELECT v AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT v, plain FROM " + inner, map[string]string{"v": cs}},
		{"SELECT * FROM " + inner, map[string]string{"v": cs}},
		{"SELECT UPPER(v) AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT LEN(v) AS w FROM " + inner, nil},
		{"SELECT v COLLATE " + bin + " AS w FROM " + inner, map[string]string{"w": bin}},
		{"SELECT MAX(v) AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT MIN(g COLLATE " + bin + ") AS w FROM t", map[string]string{"w": bin}},
		{"SELECT COUNT(v) AS w FROM " + inner, nil},
		{"SELECT x.* FROM " + inner, map[string]string{"v": cs}},
		{"SELECT LAG(v) OVER (ORDER BY plain) AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT MAX(v) OVER () AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT FIRST_VALUE(v) OVER (ORDER BY plain) AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT MIN(v) OVER () AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT LAST_VALUE(v) OVER (ORDER BY plain) AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT LEAD(v) OVER (ORDER BY plain) AS w FROM " + inner, map[string]string{"w": cs}},
		{"SELECT g AS v FROM t UNION SELECT g, g COLLATE " + bin + " AS z FROM t", nil}, // a later SELECT with more columns than the first
		{"SELECT ROW_NUMBER() OVER (ORDER BY v) AS w FROM " + inner, nil},
		{"SELECT COUNT(v) OVER () AS w FROM " + inner, nil},
		{"SELECT x.v AS p, y.z AS q FROM " + inner + " JOIN (SELECT g COLLATE " + bin + " AS z FROM t) y ON 1 = 1", map[string]string{"p": cs, "q": bin}},
		{"SELECT g COLLATE " + cs + " AS v FROM t UNION SELECT g COLLATE " + bin + " FROM t", map[string]string{"v": cs}},
		{"SELECT g AS v FROM t UNION SELECT g COLLATE " + bin + " FROM t", map[string]string{"v": bin}},
		{"SELECT g AS v, h AS w FROM t UNION SELECT h, g COLLATE " + ci + " FROM t", map[string]string{"w": ci}},
		{"SELECT g AS v FROM t UNION SELECT * FROM (SELECT g COLLATE " + bin + " AS v FROM t) y", nil},
		{"SELECT g AS v FROM t UNION SELECT y.* FROM (SELECT g COLLATE " + bin + " AS v FROM t) y", nil},
		{"SELECT g, h AS w FROM t UNION SELECT * FROM (SELECT g COLLATE " + bin + " AS v, g COLLATE " + cs + " AS z FROM t) y", nil},
		{"SELECT *, h AS z FROM " + inner + " UNION SELECT g, g COLLATE " + bin + ", g FROM t", map[string]string{"v": cs}},
		{"WITH w AS (SELECT g COLLATE " + cs + " AS v FROM t) SELECT v FROM w", map[string]string{"v": cs}},
	} {
		q, err := tsql.Parse(c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		// The first column list is read of the whole statement as a derived table would be.
		got := collate.Carried(q)
		if !maps.Equal(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("%s\n got  %v\n want %v", c.sql, got, c.want)
		}
	}
}

// A WITH name and a derived table of the FROM, of the first SELECT of a set operation or of a later one, hand their columns on.
func TestACarriedCollateIsReadFromTheFromOfEachSelect(t *testing.T) {
	const cs, bin = "Latin1_General_CS_AS", "Latin1_General_BIN"
	for _, c := range []struct {
		sql  string
		want map[string]string
	}{
		{"WITH w AS (SELECT g COLLATE " + cs + " AS v FROM t) SELECT v FROM w", map[string]string{"v": cs}},
		{"WITH w AS (SELECT g COLLATE " + cs + " AS v FROM t), x AS (SELECT v FROM w) SELECT v FROM x", map[string]string{"v": cs}},
		{"WITH w AS (SELECT g COLLATE " + cs + " AS v FROM t) SELECT v, z FROM w JOIN (SELECT g COLLATE " + bin + " AS z FROM t) y ON 1 = 1", map[string]string{"v": cs, "z": bin}},
		{"WITH w AS (SELECT g COLLATE " + cs + " AS v FROM t) SELECT g FROM t UNION SELECT v FROM w", map[string]string{"g": cs}},
		{"WITH w AS (SELECT g COLLATE " + cs + " AS v FROM t) SELECT v FROM w UNION SELECT v FROM w", map[string]string{"v": cs}},
		{"WITH w AS (SELECT g COLLATE " + cs + " AS v FROM t) SELECT g AS v FROM t UNION SELECT v FROM w", map[string]string{"v": cs}},
		{"SELECT g AS v FROM t UNION SELECT v FROM (SELECT g COLLATE " + bin + " AS v FROM t) y", map[string]string{"v": bin}},
		{"WITH w AS (SELECT g COLLATE " + cs + " AS v FROM t) SELECT v FROM dbo.w", nil},                                              // a name with a schema is a table, not the WITH name
		{"SELECT v FROM (SELECT g COLLATE " + cs + " AS v FROM t) x JOIN (SELECT g COLLATE " + bin + " AS v FROM t) y ON 1 = 1", nil}, // two sources answer v with another COLLATE each
		{"SELECT v FROM (SELECT g COLLATE " + cs + " AS v FROM t) x JOIN (SELECT g COLLATE " + cs + " AS v FROM t) y ON 1 = 1", map[string]string{"v": cs}},
	} {
		q, err := tsql.Parse(c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		// Carried of the whole statement is what its select list hands on to whoever reads it as a derived table.
		got := collate.Carried(q)
		if !maps.Equal(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("%s\n got  %v\n want %v", c.sql, got, c.want)
		}
	}
}

// A WITH name that reads itself, as a recursive one does, ends the reading where it has gone far enough.
func TestACarriedCollateOfARecursiveNameEnds(t *testing.T) {
	q := &tds.Query{Table: "r", Select: []tds.SelectItem{{Column: "n"}}}
	q.CTEs = map[string]*tds.Query{"r": q}
	if got := collate.Carried(q); len(got) != 0 {
		t.Errorf("Carried = %v, want none", got)
	}
}

// A window function is read by its name in any case, and one without an argument carries nothing (1559).
func TestACarriedCollateOfAWindowFunctionReadsItsName(t *testing.T) {
	const cs = "Latin1_General_CS_AS"
	q, err := tsql.Parse("SELECT LAG(v) OVER (ORDER BY plain) AS w FROM (SELECT g COLLATE " + cs + " AS v, h AS plain FROM t) x")
	if err != nil {
		t.Fatal(err)
	}
	q.Select[0].Window.Func = "lag"
	if got := collate.Carried(q); !maps.Equal(got, map[string]string{"w": cs}) {
		t.Errorf("lower case: Carried = %v", got)
	}
	q.Select[0].Window.Func, q.Select[0].Window.Args = "MAX", nil
	if got := collate.Carried(q); len(got) != 0 {
		t.Errorf("no argument: Carried = %v, want none", got)
	}
}

// A select item that takes a COLLATE from its FROM is handed to a set operation with it written on it, one that has its own or none stays as it is, and a * or an aggregate is left alone (1559).
func TestCarryingWritesTheCollateOfTheFromOnTheItem(t *testing.T) {
	const cs, bin = "Latin1_General_CS_AS", "Latin1_General_BIN"
	from := " FROM (SELECT g COLLATE " + cs + " AS v, h AS plain FROM t) x"
	for _, c := range []struct {
		sql  string
		want []string
	}{
		{"SELECT v, plain" + from, []string{cs, ""}},
		{"SELECT UPPER(v), plain" + from, []string{cs, ""}},
		{"SELECT v COLLATE " + bin + ", plain" + from, []string{bin, ""}},
		{"SELECT MAX(v), plain" + from, []string{"", ""}},
		{"SELECT g, h FROM t", []string{"", ""}},
		{"SELECT v AS w, plain" + from, []string{cs, ""}},
		{"SELECT LAG(v) OVER (ORDER BY plain), plain" + from, []string{cs, ""}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY plain), plain" + from, []string{"", ""}},
	} {
		q, err := tsql.Parse(c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		var got []string
		for _, it := range collate.Carrying(q) {
			got = append(got, collate.Of(it.Expr))
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: %d items, want %d", c.sql, len(got), len(c.want))
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: item %d carries %q, want %q", c.sql, i, got[i], c.want[i])
			}
		}
	}
	q, _ := tsql.Parse("SELECT * FROM (SELECT g COLLATE " + cs + " AS v FROM t) x")
	if got := collate.Carrying(q); len(got) != 0 {
		t.Errorf("SELECT * has %d items, want none", len(got))
	}
}
