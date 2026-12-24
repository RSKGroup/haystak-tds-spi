// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// The ## tables a statement names are copied into the shadow with their columns and no row, and the session takes the turn on them as it does when the batch reaches them; a name in a string or a comment, or a # table, is none (1557).
func TestTheGlobalTablesAStatementNamesAreCopiedIntoTheShadow(t *testing.T) {
	g, a, _ := globalStores()
	a.create(&catalog.Table{Name: "##x", Columns: []catalog.Column{{Name: "c"}}}, nil)
	a.create(&catalog.Table{Name: "##y"}, nil)
	a.create(&catalog.Table{Name: "#l"}, nil)
	g.release(a)
	tab, _ := a.get("##x")
	tab.rows = [][]any{{int64(1)}}
	g.release(a)
	for _, c := range []struct {
		stmt string
		want []string
		turn bool
	}{
		{"SELECT c FROM ##x", []string{"##x"}, true},
		{"SELECT c FROM [##X] JOIN tempdb..##y ON 1 = 1", []string{"##x", "##y"}, true},
		{"SELECT '##x' /* ##y */ -- ##x", nil, false},
		{"SELECT c FROM #l", nil, false},
		{"SELECT c FROM ##nosuch", nil, true},
	} {
		sh := newTempStore(nil)
		a.shadowGlobals(sh, c.stmt)
		got := sh.globals().store
		got.mu.Lock()
		n := len(got.tables)
		for _, k := range c.want {
			if tt, ok := got.tables[k]; !ok || len(tt.rows) != 0 {
				t.Errorf("%s: %s is not in the shadow without its rows", c.stmt, k)
			}
		}
		got.mu.Unlock()
		if n != len(c.want) {
			t.Errorf("%s: the shadow has %d tables, want %d", c.stmt, n, len(c.want))
		}
		g.mu.Lock()
		turn := g.run == a.root()
		g.mu.Unlock()
		if turn != c.turn {
			t.Errorf("%s: turn taken is %v, want %v", c.stmt, turn, c.turn)
		}
		g.release(a)
	}
	if tab, _ := a.get("##x"); len(tab.rows) != 1 {
		t.Errorf("the server's table lost its rows")
	}
	g.release(a)
}

// A statement with no scope for # tables copies none (1557).
func TestAStatementWithNoScopeCopiesNoGlobalTable(t *testing.T) {
	var none *tempStore
	none.shadowGlobals(newTempStore(nil), "SELECT c FROM ##x")
	if err := bindStatements(context.Background(), nil, []string{"SELECT x FROM ##c", "SELECT y FROM ##c"}, 1, nil); err != nil {
		t.Errorf("bindStatements: %v", err)
	}
}
