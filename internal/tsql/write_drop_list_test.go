// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"reflect"
	"testing"
)

func TestADropTableReadsEveryNameItLists(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want []string
	}{
		{"DROP TABLE #a", []string{"#a"}},
		{"DROP TABLE #a, #b", []string{"#a", "#b"}},
		{"drop table #a,#b ,#c", []string{"#a", "#b", "#c"}},
		{"DROP TABLE [#a], ##g, dbo.t, tempdb..#z", []string{"#a", "##g", "t", "#z"}},
		{"DROP TABLE IF EXISTS #a, #b", nil},
		{"DROP TABLE #a,", nil},
		{"DROP TABLE #a #b", nil},
		{"DROP TABLE", nil},
		{"DROP VIEW v1, v2", nil},
		{"SELECT 1", nil},
	} {
		got, ok := DropTableList(c.sql)
		if ok != (c.want != nil) || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v %v, want %v", c.sql, got, ok, c.want)
		}
	}
}
