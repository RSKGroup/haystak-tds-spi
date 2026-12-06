// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// storedFixture is a memory backend holding the tables and views the setup statements make, read as a stored source (not a VALUES list).
func storedFixture(t *testing.T, setup ...string) tds.Backend {
	t.Helper()
	b := inmem.New()
	for _, sql := range setup {
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	return b
}

// answerText is the rows the statement sends, joined as the oracle prints them, then the error with its number and text after " !! ".
func answerText(t *testing.T, b tds.Backend, sql string) string {
	t.Helper()
	rows, errText, _ := answerOf(t, b, sql, true)
	switch {
	case errText == "":
		return rows
	case rows == "" || rows == "<alone>":
		return errText
	}
	return rows + " !! " + errText
}
