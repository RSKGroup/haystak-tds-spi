// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func textResultBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tx", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "c3", Type: types.Type{Kind: types.String, MaxLen: 3}},
		{Name: "c9", Type: types.Type{Kind: types.String, MaxLen: 9}},
		{Name: "n5", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 5}},
		{Name: "u", Type: types.Type{Kind: types.String}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	rows := [][]any{{int64(1), "abc", "abcdefghi", "uvwxy", "unbounded"}, {int64(2), nil, nil, nil, nil}}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "tx", Rows: rows}); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTheTextOfACaseCoalesceOrChooseTakesTheLongestBranch(t *testing.T) {
	b := textResultBackend(t)
	cases := []struct {
		sql    string
		maxLen int
		name   string
		want   string
	}{
		{"SELECT COALESCE(CAST(NULL AS varchar(3)), CAST('abcdef' AS varchar(10)))", 10, "", "abcdef"},
		{"SELECT COALESCE(CAST(NULL AS varchar(3)), CAST('abcdef' AS varchar(5)), 'x')", 255, "", "abcde"},
		{"SELECT CASE WHEN 1 = 2 THEN CAST('a' AS varchar(3)) WHEN 1 = 2 THEN CAST('a' AS varchar(5)) ELSE CAST('abcdefgh' AS varchar(9)) END", 9, "", "abcdefgh"},
		{"SELECT CASE WHEN 1 = 2 THEN CAST('a' AS varchar(9)) WHEN 1 = 2 THEN CAST('a' AS varchar(5)) ELSE CAST('abc' AS varchar(3)) END", 9, "", "abc"},
		{"SELECT IIF(1 = 2, CAST('a' AS varchar(3)), CAST('abcdef' AS varchar(6)))", 6, "", "abcdef"},
		{"SELECT CHOOSE(2, CAST('a' AS varchar(3)), CAST('abcdef' AS varchar(6)))", 6, "", "abcdef"},
		{"SELECT COALESCE(CAST(NULL AS varchar(3)), CAST('ab' AS varchar(max)))", -1, "", "ab"},
		{"SELECT COALESCE(CAST(NULL AS varchar(3)), CAST('abcdef' AS nvarchar(7)))", 7, "nvarchar", "abcdef"},
		{"SELECT COALESCE(CAST(NULL AS nvarchar(3)), CAST('abcdef' AS varchar(6)))", 6, "nvarchar", "abcdef"},
		{"SELECT COALESCE(c3, c9) FROM tx WHERE id = 2", 9, "", ""},
		{"SELECT COALESCE(c3, CAST('abcdef' AS varchar(6))) FROM tx WHERE id = 2", 6, "", "abcdef"},
		{"SELECT COALESCE(c3, n5) FROM tx WHERE id = 1", 5, "nvarchar", "abc"},
		{"SELECT COALESCE(CAST(NULL AS varchar(3)), u) FROM tx WHERE id = 1", 0, "", "unbounded"},
		{"SELECT COALESCE(CAST(NULL AS varchar(3)), CAST(NULL AS nvarchar(4)), CAST('abcdef' AS varchar(6)))", 6, "nvarchar", "abcdef"},
		{"SELECT COALESCE(NULL, CAST(NULL AS varchar(3)), CAST('abcdef' AS varchar(10)))", 10, "", "abcdef"},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if cols[0].Kind != types.String || cols[0].MaxLen != c.maxLen || cols[0].Name != c.name {
			t.Errorf("%s: type %+v, want string %q length %d", c.sql, cols[0], c.name, c.maxLen)
		}
		got := ""
		if rows[0][0] != nil {
			got = fmt.Sprint(rows[0][0])
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.sql, got, c.want)
		}
	}
}

func TestTheTextOfAnIsnullIsCutToTheLengthOfItsFirstArgument(t *testing.T) {
	b := textResultBackend(t)
	long := strings.Repeat("x", 300)
	cases := []struct {
		sql    string
		maxLen int
		want   string
	}{
		{"SELECT ISNULL(CAST(NULL AS varchar(3)), 'abcdef')", 3, "abc"},
		{"SELECT ISNULL(CAST(NULL AS varchar(3)), CAST('abcdef' AS varchar(6)))", 3, "abc"},
		{"SELECT ISNULL(CAST(NULL AS varchar(10)), 'abc')", 10, "abc"},
		{"SELECT ISNULL(CAST('xy' AS varchar(3)), 'abcdef')", 3, "xy"},
		{"SELECT ISNULL(NULL, 'abcdef')", 255, "abcdef"},
		{"SELECT ISNULL(c3, 'abcdef') FROM tx WHERE id = 2", 3, "abc"},
		{"SELECT ISNULL(c3, 'abcdef') FROM tx WHERE id = 1", 3, "abc"},
		{"SELECT ISNULL(c9, 'abcdef') FROM tx WHERE id = 2", 9, "abcdef"},
		{"SELECT ISNULL(n5, N'abcdefghij') FROM tx WHERE id = 2", 5, "abcde"},
		{"SELECT ISNULL(CAST(NULL AS varchar(max)), 'abcdef')", -1, "abcdef"},
		{"SELECT ISNULL(CAST(NULL AS nvarchar(3)), N'\u00e9\u00e9\u00e9\u00e9\u00e9')", 3, "\u00e9\u00e9\u00e9"},
		{"SELECT ISNULL(UPPER(CAST(NULL AS varchar(3))), 'abcdef')", 255, "abcdef"},
		{"SELECT ISNULL(UPPER(CAST(NULL AS varchar(3))), '" + long + "')", 255, long},
		{"SELECT ISNULL(a, 'x') FROM (SELECT '" + long + "' AS a) AS d", 255, long},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if cols[0].MaxLen != c.maxLen {
			t.Errorf("%s: length %d, want %d", c.sql, cols[0].MaxLen, c.maxLen)
		}
		if got := fmt.Sprint(rows[0][0]); got != c.want {
			t.Errorf("%s: got %q, want %q", c.sql, got, c.want)
		}
	}
}

func TestTheTextOfAUnionTakesTheLongestArm(t *testing.T) {
	b := textResultBackend(t)
	cases := []struct {
		sql    string
		maxLen int
		want   []string
	}{
		{"SELECT CAST('a' AS varchar(3)) UNION ALL SELECT CAST('abcdef' AS varchar(6))", 6, []string{"a", "abcdef"}},
		{"SELECT CAST('abcdef' AS varchar(6)) UNION ALL SELECT CAST('a' AS varchar(3))", 6, []string{"abcdef", "a"}},
		{"SELECT CAST('a' AS varchar(3)) UNION ALL SELECT CAST('ab' AS varchar(4)) UNION ALL SELECT CAST('abcdefgh' AS varchar(9))", 9, []string{"a", "ab", "abcdefgh"}},
		{"SELECT c3 FROM tx WHERE id = 1 UNION ALL SELECT c9 FROM tx WHERE id = 1", 9, []string{"abc", "abcdefghi"}},
		{"SELECT c9 FROM tx WHERE id = 1 UNION ALL SELECT CAST('a' AS varchar(3))", 9, []string{"abcdefghi", "a"}},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if cols[0].MaxLen != c.maxLen {
			t.Errorf("%s: length %d, want %d", c.sql, cols[0].MaxLen, c.maxLen)
		}
		for i, w := range c.want {
			if got := fmt.Sprint(rows[i][0]); got != w {
				t.Errorf("%s row %d: got %q, want %q", c.sql, i, got, w)
			}
		}
	}
}
