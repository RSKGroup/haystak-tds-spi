// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

// A select item that is not a column and has no alias has no name in the result set, as SQL Server sends it (an empty name on the wire); a plain column carries its own name and an alias is kept. The names are SQL Server 2022's, "|" between columns.

var columnNameCases = []struct{ sql, names string }{
	{"SELECT COUNT(*) FROM W", ""},
	{"SELECT COUNT(x) FROM W", ""},
	{"SELECT COUNT_BIG(*) FROM W", ""},
	{"SELECT COUNT(DISTINCT g) FROM W", ""},
	{"SELECT SUM(x) FROM W", ""},
	{"SELECT AVG(x) FROM W", ""},
	{"SELECT MIN(x) FROM W", ""},
	{"SELECT MAX(x) FROM W", ""},
	{"SELECT MAX(d) FROM W", ""},
	{"SELECT STDEV(x) FROM W", ""},
	{"SELECT VAR(x) FROM W", ""},
	{"SELECT STRING_AGG(g, ',') FROM W", ""},
	{"SELECT CHECKSUM_AGG(x) FROM W", ""},
	{"SELECT APPROX_COUNT_DISTINCT(g) FROM W", ""},
	{"SELECT g, COUNT(*) FROM W GROUP BY g", "g|"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g", "g|c"},
	{"SELECT g AS grp, SUM(x) FROM W GROUP BY g", "grp|"},
	{"SELECT g, MAX(x) FROM W GROUP BY g", "g|"},
	{"SELECT g, MAX(x) AS m FROM W GROUP BY g", "g|m"},
	{"SELECT id, MAX(x) FROM W GROUP BY id", "id|"},
	{"SELECT COUNT(*) AS c, MAX(x) FROM W", "c|"},
	{"SELECT MAX(x) AS x FROM W", "x"},
	{"SELECT GROUPING(g), g FROM W GROUP BY g", "|g"},
	{"SELECT SUM(x) FROM W GROUP BY g", ""},
	{"SELECT SUM(x) / COUNT(*) FROM W", ""},
	{"SELECT MAX(x) + 1 FROM W", ""},
	{"SELECT COUNT(*) + 1 FROM W", ""},
	{"SELECT x + 1 FROM W", ""},
	{"SELECT UPPER(g) FROM W", ""},
	{"SELECT 1", ""},
	{"SELECT CAST(x AS bigint) FROM W", ""},
	{"SELECT CASE WHEN x > 5 THEN 1 ELSE 0 END FROM W", ""},
	{"SELECT ROW_NUMBER() OVER (ORDER BY id) FROM W", ""},
	{"SELECT SUM(x) OVER () FROM W", ""},
	{"SELECT MAX(x) OVER () FROM W", ""},
	{"SELECT id, SUM(x) OVER (PARTITION BY g) FROM W", "id|"},
	{"SELECT id, SUM(x) OVER (PARTITION BY g) AS s FROM W", "id|s"},
	{"SELECT g, COUNT(*) FROM W GROUP BY g HAVING COUNT(*) > 1", "g|"},
	{"SELECT YEAR(dt), COUNT(*) FROM W GROUP BY YEAR(dt)", "|"},
	{"SELECT YEAR(dt) AS y, COUNT(*) FROM W GROUP BY YEAR(dt)", "y|"},
	{"SELECT DISTINCT g FROM W", "g"},
	{"SELECT DISTINCT g, x FROM W", "g|x"},
	{"SELECT W.id FROM W", "id"},
	{"SELECT * FROM W", "id|g|x|d|dt"},
	{"SELECT id, g FROM W ORDER BY id", "id|g"},
	{"SELECT (SELECT 1)", ""},
	{"SELECT (SELECT MAX(x) FROM W) AS m", "m"},
	{"SELECT x FROM W UNION ALL SELECT x FROM W", "x"},
	{"SELECT MIN(x) FROM W UNION ALL SELECT MAX(x) FROM W", ""},
	{"SELECT COUNT(*) FROM W UNION ALL SELECT COUNT(*) FROM W", ""},
	{"SELECT TOP 2 COUNT(*) FROM W", ""},
	{"SELECT d.m FROM (SELECT MAX(x) AS m FROM W) d", "m"},
	{"SELECT m FROM (SELECT MAX(x) AS m, g FROM W GROUP BY g) d", "m"},
	{"SELECT SUM(d) FROM W", ""},
	{"SELECT id + 1 AS n FROM W", "n"},
	{"SELECT COUNT(*) FROM W ORDER BY 1", ""},
	{"SELECT g, COUNT(*) FROM W GROUP BY g ORDER BY 2 DESC", "g|"},
	{"SELECT g, COUNT(*) FROM W GROUP BY g ORDER BY COUNT(*) DESC", "g|"},
}

func TestAnUnnamedSelectItemCarriesNoName(t *testing.T) {
	for _, c := range columnNameCases {
		rs, err := queryText(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		var names []string
		for _, col := range rs.Columns() {
			names = append(names, col.Name)
		}
		rs.Close()
		if got := strings.Join(names, "|"); got != c.names {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.names)
		}
	}
}
