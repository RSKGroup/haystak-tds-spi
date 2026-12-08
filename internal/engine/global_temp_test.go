// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A ## table is seen by every connection of the server until the one that made it ends and no other uses it, as SQL Server 2022 answers each step (1554, 1583).
func TestAGlobalTempTableIsSharedByEveryConnectionOfTheServer(t *testing.T) {
	runTxCases(t, globalTempCases)
}

// The connections of two servers share nothing: a ## table made on one is not there on the other.
func TestTheGlobalTempTablesOfTwoServersAreSeparate(t *testing.T) {
	b := storedFixture(t)
	one, two := engine.NewTempGlobals(), engine.NewTempGlobals()
	a, c := engine.NewSession(b, "t408db"), engine.NewSession(b, "t408db")
	a.ShareTempGlobals(one)
	c.ShareTempGlobals(two)
	defer a.Close()
	defer c.Close()
	if got := txAnswer(a, "CREATE TABLE ##s1 (a int); INSERT ##s1 VALUES (1); SELECT a FROM ##s1"); got != "1" {
		t.Fatalf("on the server that made it: %s", got)
	}
	if got := txAnswer(c, "SELECT a FROM ##s1"); got != "208 Invalid object name '##s1'." {
		t.Errorf("on the other server: %s", got)
	}
}

// Connections that write and read one ## table at once lose no row and race on nothing.
func TestConnectionsThatUseOneGlobalTempTableAtOnceLoseNoRow(t *testing.T) {
	b := storedFixture(t)
	shared := engine.NewTempGlobals()
	first := engine.NewSession(b, "t408db")
	first.ShareTempGlobals(shared)
	defer first.Close()
	txAnswer(first, "CREATE TABLE ##race (a int)")
	const writers, each = 6, 25
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := engine.NewSession(b, "t408db")
			s.ShareTempGlobals(shared)
			defer s.Close()
			for i := 0; i < each; i++ {
				txAnswer(s, fmt.Sprintf("INSERT ##race VALUES (%d)", i))
				txAnswer(s, "SELECT COUNT(*) FROM ##race")
				txAnswer(s, "BEGIN TRAN; UPDATE ##race SET a = a WHERE a = -1; ROLLBACK")
			}
		}()
	}
	wg.Wait()
	if got := txAnswer(first, "SELECT COUNT(*) FROM ##race"); got != fmt.Sprint(writers*each) {
		t.Errorf("rows after %d writers of %d: %s", writers, each, got)
	}
}
