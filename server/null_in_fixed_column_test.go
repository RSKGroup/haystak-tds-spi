// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/hex"
	"reflect"
	"testing"
)

// answerColumns reads the columns of the first result set of an answer as flags and type byte, and each row as the hex of its cells, so a test can say what a client reads.
func answerColumns(t *testing.T, p []byte) (cols []string, rows [][]string) {
	t.Helper()
	fixed := map[byte]int{0x30: 1, 0x32: 1, 0x34: 2, 0x38: 4, 0x3A: 4, 0x3B: 4, 0x3C: 8, 0x3D: 8, 0x3E: 8, 0x7A: 4, 0x7F: 8}
	sized := map[byte]bool{0x26: true, 0x68: true, 0x6D: true, 0x6E: true, 0x6F: true}
	if len(p) < 3 || p[0] != 0x81 {
		t.Fatalf("the answer does not begin with a result set: %x", p)
	}
	n := int(p[1]) | int(p[2])<<8
	p = p[3:]
	var widths []int
	for i := 0; i < n; i++ {
		flags, typ := p[4], p[6]
		p = p[7:]
		desc := hex.EncodeToString([]byte{flags, typ})
		width := fixed[typ]
		if sized[typ] {
			desc += "/" + hex.EncodeToString(p[:1])
			p = p[1:]
		} else if typ == 0xE7 {
			p = p[7:]
			widths = append(widths, -1)
			cols = append(cols, desc)
			p = p[1+2*int(p[0]):]
			continue
		} else if width == 0 {
			t.Fatalf("a column of type %#x is not one this test reads", typ)
		}
		cols = append(cols, desc)
		widths = append(widths, width)
		p = p[1+2*int(p[0]):]
	}
	for len(p) > 0 && p[0] == 0xD1 {
		p = p[1:]
		var row []string
		for i := range cols {
			take := widths[i]
			switch {
			case take == 0:
				take = 1 + int(p[0])
			case take < 0:
				take = 2
				if n := int(p[0]) | int(p[1])<<8; n != 0xFFFF {
					take += n
				}
			}
			row = append(row, hex.EncodeToString(p[:take]))
			p = p[take:]
		}
		rows = append(rows, row)
	}
	return cols, rows
}

// The total row of a ROLLUP over a grouping expression that is never NULL, and a PIVOT cell no row fills, hold a NULL where the column is described as never NULL. SQL Server describes those columns as able to hold a NULL and a client reads NULL; a gateway that sent the zero of the fixed type (0, false, 1900-01-01) turned a total into a group named 0.
func TestARollupTotalAndAnEmptyPivotCellReadAsNull(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	for _, tc := range []struct {
		name string
		sql  string
		cols []string
		rows [][]string
	}{
		{
			name: "ROLLUP over ISNULL",
			sql:  "SELECT ISNULL(user_id, 0) AS u FROM orders GROUP BY ROLLUP(ISNULL(user_id, 0))",
			cols: []string{"0126/08"},
			rows: [][]string{{"080100000000000000"}, {"080200000000000000"}, {"00"}},
		},
		{
			name: "ROLLUP over a CASE",
			sql:  "SELECT CASE WHEN amount > 60 THEN 1 ELSE 0 END AS big FROM orders GROUP BY ROLLUP(CASE WHEN amount > 60 THEN 1 ELSE 0 END)",
			cols: []string{"0126/04"},
			rows: [][]string{{"0401000000"}, {"0400000000"}, {"00"}},
		},
		{
			name: "CUBE over the clock and a column",
			sql:  "SELECT GETDATE() AS g, user_id FROM orders GROUP BY CUBE(GETDATE(), user_id)",
			cols: []string{"016f/08", "0126/08"},
		},
		{
			name: "PIVOT with an empty cell",
			sql:  "SELECT * FROM (SELECT user_id, 1 AS one FROM orders) s PIVOT (MAX(one) FOR user_id IN ([1], [3])) p",
			cols: []string{"0126/04", "0126/04"},
			rows: [][]string{{"0401000000", "00"}},
		},
		{
			name: "PIVOT with every cell empty",
			sql:  "SELECT * FROM (SELECT user_id, 1 AS one FROM orders) s PIVOT (MAX(one) FOR user_id IN ([3])) p",
			cols: []string{"0126/04"},
			rows: [][]string{{"00"}},
		},
		{
			name: "a grouping that never holds a NULL",
			sql:  "SELECT ISNULL(user_id, 0) AS u FROM orders GROUP BY ISNULL(user_id, 0)",
			cols: []string{"007f"},
			rows: [][]string{{"0100000000000000"}, {"0200000000000000"}},
		},
	} {
		got := sendBatch(t, c, tc.sql, false)
		cols, rows := answerColumns(t, got)
		if tc.cols != nil && !reflect.DeepEqual(cols, tc.cols) {
			t.Errorf("%s: the columns are %v, want %v", tc.name, cols, tc.cols)
		}
		if tc.rows != nil && !reflect.DeepEqual(rows, tc.rows) {
			t.Errorf("%s: the rows are %v, want %v", tc.name, rows, tc.rows)
		}
		if tc.rows == nil {
			nulls := 0
			for _, r := range rows {
				if r[0] == "00" {
					nulls++
				}
			}
			if nulls == 0 {
				t.Errorf("%s: no row reads NULL in the first column: %v", tc.name, rows)
			}
		}
	}
}
