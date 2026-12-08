// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

func TestAResetReturnsTheSessionToWhatItsLoginMadeIt(t *testing.T) {
	runSessionCases(t, sessionResetCases)
}

func TestAResetClearsEverySettingTheSessionKeeps(t *testing.T) {
	sess := engine.NewSession(storedFixture(t), "t407db")
	sess.StreamRows()
	for _, sql := range []string{"USE other", "SET ROWCOUNT 5", "SET NOCOUNT ON", "SET ARITHABORT ON", "SET ANSI_WARNINGS OFF", "SET FMTONLY ON"} {
		if _, _, err := sess.ExecBatch(context.Background(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if sess.Database() != "other" {
		t.Fatalf("USE left the database at %s", sess.Database())
	}
	sess.Reset()
	if sess.Database() != "t407db" {
		t.Errorf("the database after a reset is %s, want the login's t407db", sess.Database())
	}
	res, _, err := sess.ExecBatch(context.Background(), "CREATE TABLE #t (a int); INSERT #t VALUES (1), (2), (3); SELECT a FROM #t")
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Affected != 3 || res[1].Rows == nil { // a CREATE TABLE sends no count
		t.Fatalf("after a reset an INSERT answers its count (NOCOUNT off) and a SELECT its rows; got %d results", len(res))
	}
	rows := 0
	for res[1].Rows.Next() {
		rows++
	}
	if rows != 3 {
		t.Errorf("a SELECT after a reset sends %d rows, want 3 (ROWCOUNT and FMTONLY cleared)", rows)
	}
}
