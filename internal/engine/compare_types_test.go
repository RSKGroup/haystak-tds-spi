// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A predicate across types used to fall through to a text comparison and return a CONFIDENT wrong
// answer: `WHERE name > 1` matched 2 of the 2 named rows, because "alan" sorts after "1" as text. SQL
// Server converts the text to the number, so a name that is no number stops the statement (Msg 245).
func TestTextColumnComparedToANumberIsAConversionError(t *testing.T) {
	rs, err := engine.Query(context.Background(), inmem.New(), "SELECT name FROM users WHERE name > 1")
	if err == nil {
		defer rs.Close()
		for rs.Next() {
		}
		err = rs.Err()
	}
	if err == nil || err.Error() != "Conversion failed when converting the varchar value 'ada' to data type int." {
		t.Errorf("error %v, want Msg 245 for the name 'ada'", err)
	}
}

// The conversion must still HAPPEN where it is meaningful, or the fix is just a way to return
// nothing: a numeric-looking string compares as a number, not as text.
func TestNumericTextComparesNumerically(t *testing.T) {
	rs, err := engine.Query(context.Background(), inmem.New(), "SELECT name FROM users WHERE id > '1'")
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if got := collect(t, rs); len(got) == 0 {
		t.Error("id > '1' matched nothing; the numeric string was not converted")
	}
}
