// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// A minus before a number is part of the literal in an IN list, an INSERT row and an UPDATE assignment, as it is in SQL Server.
func TestANegativeNumberIsALiteralInAnInListAnInsertAndAnUpdate(t *testing.T) {
	q, err := Parse("SELECT x FROM t WHERE x IN (-5, 3, -1.5, - 7, -5000000000)")
	if err != nil {
		t.Fatal(err)
	}
	vals, ok := q.Where.Pred.Value.([]any)
	if !ok || len(vals) != 5 || fmt.Sprint(vals[:4]) != "[-5 3 -1.5 -7]" {
		t.Fatalf("IN list = %v, want [-5 3 -1.5 -7 -5000000000]", q.Where.Pred.Value)
	}
	if n, ok := vals[4].(int64); !ok || n != -5000000000 {
		t.Errorf("a number past an int in the list = %T %v, want int64 -5000000000", vals[4], vals[4])
	}
	ins, ok, err := ParseWrite("INSERT INTO t (a, b, c) VALUES (-5, -1.5, 'x'), (6, -2, NULL)")
	if err != nil || !ok {
		t.Fatalf("INSERT: ok=%v err=%v", ok, err)
	}
	if got := fmt.Sprint(ins.Insert.Rows); got != "[[-5 -1.5 x] [6 -2 <nil>]]" {
		t.Errorf("INSERT rows = %s", got)
	}
	up, ok, err := ParseWrite("UPDATE t SET a = -5, b = -1.5 WHERE id = 1")
	if err != nil || !ok {
		t.Fatalf("UPDATE: ok=%v err=%v", ok, err)
	}
	if got := fmt.Sprint(up.Update.Assignments[0].Value, up.Update.Assignments[1].Value); got != "-5 -1.5" {
		t.Errorf("UPDATE values = %s", got)
	}
}

func TestANegativeNumberPastAnInt64IsADecimalInAnInList(t *testing.T) {
	q, err := Parse("SELECT x FROM t WHERE x IN (-9223372036854775808, -12345678901234567890)")
	if err != nil {
		t.Fatal(err)
	}
	vals := q.Where.Pred.Value.([]any)
	for i, want := range []string{"-9223372036854775808", "-12345678901234567890"} {
		d, ok := vals[i].(sqlvalue.Decimal)
		if !ok || d.String() != want {
			t.Errorf("value %d = %T %v, want decimal %s", i, vals[i], vals[i], want)
		}
	}
}

func TestAMinusBeforeNothingInAListStaysAnError(t *testing.T) {
	for _, sql := range []string{"SELECT x FROM t WHERE x IN (-)", "SELECT x FROM t WHERE x IN (-'a')", "SELECT x FROM t WHERE x IN (-, 3)"} {
		if _, err := Parse(sql); err == nil {
			t.Errorf("%s: parsed, want an error", sql)
		}
	}
}
