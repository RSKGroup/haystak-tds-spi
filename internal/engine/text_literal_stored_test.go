// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A text constant that is no number, beside a number in the WHERE or the ON of a stored table, is an error before a row is read (1332); a CASE, an ORDER BY, TOP 0 and a condition two literals settle read nothing.
func TestATextConstantBesideANumberOfAStoredTableIsReadAtCompile(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{
		"CREATE TABLE tt (id INT, g VARCHAR(5), x INT)",
		"INSERT INTO tt (id, g, x) VALUES (1, 'a', 10), (2, 'a', 20), (3, 'a', 20), (4, 'a', 40), (5, 'b', 5), (6, 'b', NULL), (7, 'b', 15)",
	} {
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, c := range []struct{ sql, rows, err string }{
		{`SELECT id FROM tt WHERE x = 'a' AND id = 99`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND x = 'a'`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE 99 = id AND 'a' = x`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND x IN ('a', 5)`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND x = '5'`, "", ""},
		{`SELECT id FROM tt WHERE id = 99 AND x = N'a'`, "", "245 Conversion failed when converting the nvarchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND x > '1.5'`, "", "245 Conversion failed when converting the varchar value '1.5' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND x = '99999999999'`, "", "248 The conversion of the varchar value '99999999999' overflowed an int column."},
		{`SELECT id FROM tt WHERE id = 99 AND x LIKE 'a%'`, "", ""},
		{`SELECT id FROM tt WHERE id = 99 OR x = 'a'`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE NOT x = 'a' AND id = 99`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT TOP 0 id FROM tt WHERE x = 'a'`, "", ""},
		{`SELECT id FROM tt WHERE 1 = 0 AND x = 'a'`, "", ""},
		{`SELECT id FROM tt WHERE x = 'a' AND 1 = 0`, "", ""},
		{`SELECT id FROM tt WHERE 1 = 1 OR x = 'a'`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
		{`SELECT id FROM tt WHERE x = 'a' OR 1 = 1`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
		{`SELECT id FROM tt WHERE 1 = 1 AND x = 'a' AND id = 99`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 ORDER BY CASE WHEN x = 'a' THEN 1 ELSE 0 END`, "", ""},
		{`SELECT CASE WHEN x = 'a' THEN 1 ELSE 0 END FROM tt WHERE id = 99`, "", ""},
		{`SELECT t1.id FROM tt t1 JOIN tt t2 ON t1.id = t2.id AND t1.x = 'a' WHERE t1.id = 99`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND CAST(x AS float) = 'a'`, "", "8114 Error converting data type varchar to float."},
		{`SELECT id FROM tt WHERE id = 99 AND CAST(x AS decimal(9,2)) = 'a'`, "", "8114 Error converting data type varchar to numeric."},
		{`SELECT id FROM tt WHERE id = 99 AND CAST(x AS bigint) = 'a'`, "", "8114 Error converting data type varchar to bigint."},
		{`SELECT id FROM tt WHERE id = 99 AND CAST(x AS bit) = 'a'`, "", "245 Conversion failed when converting the varchar value 'a' to data type bit."},
		{`SELECT id FROM tt WHERE id = 99 AND x + 1 = 'a'`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND 5 = 'a'`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND x NOT IN ('a')`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND NOT (x = 'a' OR id = 5)`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE NOT (1 = 1) AND x = 'a'`, "", ""},
		{`SELECT id FROM tt WHERE NOT (1 = 0) OR x = 'a'`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
		{`SELECT id FROM tt WHERE NOT (1 = 1 AND x = 'a')`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE NOT (1 = 0 AND x = 'a')`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
		{`SELECT id FROM tt WHERE x = 'a' OR (1 = 1 AND 2 = 2)`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
		{`SELECT id FROM tt WHERE x = 'a' AND (1 = 0 OR 2 = 1)`, "", ""},
		{`SELECT id FROM tt WHERE x = 'a' AND (1 = 1 OR 2 = 1)`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE x = 'a' AND (1 = 1 AND 2 = 2) AND id = 99`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE 'a' LIKE 'b' AND x = 'a' AND id = 99`, "", ""},
		{`SELECT id FROM tt WHERE 'a' LIKE 'a' AND x = 'a' AND id = 99`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE 'a' IN ('b') AND x = 'a' AND id = 99`, "", ""},
		{`SELECT id FROM tt WHERE 1 IN (2) AND x = 'a' AND id = 99`, "", ""},
		{`SELECT id FROM tt WHERE 1 BETWEEN 2 AND 3 AND x = 'a' AND id = 99`, "", ""},
		{`SELECT id FROM tt WHERE 'a' = 'b' AND x = 'a' AND id = 99`, "", ""},
		{`SELECT id FROM tt WHERE 'a' = 'a' AND x = 'a' AND id = 99`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE 1 = 1.5 AND x = 'a' AND id = 99`, "", ""},
		{`SELECT id FROM tt WHERE 1.5 > 1 OR x = 'a'`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
		{`SELECT id FROM tt WHERE 1 < 2 OR x = 'a'`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
		{`SELECT id FROM tt WHERE 2 >= 3 AND x = 'a'`, "", ""},
		{`SELECT id FROM tt WHERE 1 <> 1 AND x = 'a'`, "", ""},
		{`SELECT id FROM tt WHERE 1 = 1 AND x = 'a' AND id = 99`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE 1 = 1 AND id = 99 AND x = 'a'`, "", "245 Conversion failed when converting the varchar value 'a' to data type int."},
		{`SELECT id FROM tt WHERE id = 99 AND 1 IN (2, 'b')`, "", "245 Conversion failed when converting the varchar value 'b' to data type int."},
	} {
		rs, err := engine.Query(context.Background(), b, c.sql)
		var rows [][]any
		if err == nil {
			for rs.Next() {
				v, verr := rs.Values()
				if verr != nil {
					err = verr
					break
				}
				rows = append(rows, v)
			}
			if err == nil {
				err = rs.Err()
			}
			rs.Close()
		}
		got := ""
		if err != nil {
			got = sqlErrorText(err)
		}
		if rowText(rows) != c.rows || got != c.err {
			t.Errorf("%s\n got rows %q error %q\nwant rows %q error %q", c.sql, rowText(rows), got, c.rows, c.err)
		}
	}
}

func sqlErrorText(err error) string {
	var num interface{ SQLNumber() int }
	n := 0
	if errors.As(err, &num) {
		n = num.SQLNumber()
	}
	return fmt.Sprintf("%d %s", n, err.Error())
}
