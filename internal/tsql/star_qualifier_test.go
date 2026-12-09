// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "testing"

func TestAStarKeepsTheSchemaAndDatabaseItIsWrittenWith(t *testing.T) {
	for _, c := range []struct{ sql, want string }{
		{"SELECT t.* FROM t", "t.*"},
		{"SELECT dbo.t.* FROM dbo.t", "dbo.t.*"},
		{"SELECT db.dbo.t.* FROM db.dbo.t", "db.dbo.t.*"},
		{"SELECT [dbo].[t].* FROM [dbo].[t]", "dbo.t.*"},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if len(q.Select) != 1 || q.Select[0].Column != c.want {
			t.Errorf("%s: select %+v, want the column %s", c.sql, q.Select, c.want)
		}
	}
	for _, sql := range []string{"SELECT a.b.c.d.* FROM t", "SELECT dbo.* FROM t"} {
		if q, err := Parse(sql); err == nil && len(q.Select) == 1 && q.Select[0].Column == "d.*" {
			t.Errorf("%s: read as the star of d", sql)
		}
	}
}
