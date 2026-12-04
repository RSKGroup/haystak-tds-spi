// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A table of the backend, read by a comma join, behind dbo, or not there, answers as SQL Server does for a stored table.
func TestStoredTableNames(t *testing.T) {
	for _, c := range []struct {
		sql  string
		rows string
		errs []string
	}{
		{"SELECT a.id, b.id FROM users a, users b WHERE a.id = b.id", "1|1 ; 2|2", nil},
		{"SELECT users.id, k FROM users, (SELECT 9 AS k) q", "1|9 ; 2|9", nil},
		{"WITH w (k) AS (SELECT 9) SELECT users.id, w.k FROM users, w", "1|9 ; 2|9", nil},
		{"SELECT id FROM dbo.users", "1 ; 2", nil},
		{"SELECT x.id FROM dbo.users x, dbo.users y WHERE x.id = y.id AND x.id < 2", "1", nil},
		{"SELECT * FROM users, users", "", []string{`1013 The objects "users" and "users" in the FROM clause have the same exposed names. Use correlation names to distinguish them.`}},
		{"SELECT * FROM dbo.users, dbo.users", "", []string{`1013 The objects "dbo.users" and "dbo.users" in the FROM clause have the same exposed names. Use correlation names to distinguish them.`}},
		{"SELECT * FROM nope", "", []string{"208 Invalid object name 'nope'."}},
		{"SELECT * FROM dbo.nope", "", []string{"208 Invalid object name 'dbo.nope'."}},
		{"SELECT * FROM dbo.users x JOIN dbo.nope y ON 1 = 1", "", []string{"208 Invalid object name 'dbo.nope'."}},
		{"SELECT * FROM users, nope", "", []string{"208 Invalid object name 'nope'."}},
		{"WITH c (a) AS (SELECT 1) SELECT 1 FROM dbo.c", "", []string{"208 Invalid object name 'dbo.c'."}},
		{"SELECT * FROM users JOIN (SELECT 1 AS a, 2 AS a) t ON 1 = 1 JOIN (SELECT 3 AS b) users ON 1 = 1", "", []string{"8156 The column 'a' was specified multiple times for 't'.", "1012 The correlation name 'users' has the same exposed name as table 'users'."}},
	} {
		rs, err := engine.Query(context.Background(), inmem.New(), c.sql)
		var rows []string
		if err == nil {
			for _, r := range collect(t, rs) {
				var cells []string
				for _, v := range r {
					cells = append(cells, fmt.Sprint(v))
				}
				rows = append(rows, strings.Join(cells, "|"))
			}
		}
		var errs []string
		if err != nil {
			for _, e := range append([]error{err}, followingErrors(err)...) {
				var num interface{ SQLNumber() int }
				n := 0
				if errors.As(e, &num) {
					n = num.SQLNumber()
				}
				errs = append(errs, fmt.Sprintf("%d %s", n, e.Error()))
			}
		}
		if strings.Join(rows, " ; ") != c.rows || !reflect.DeepEqual(errs, c.errs) {
			t.Errorf("%s\n got rows %q errors %q\nwant rows %q errors %q", c.sql, strings.Join(rows, " ; "), errs, c.rows, c.errs)
		}
	}
}
