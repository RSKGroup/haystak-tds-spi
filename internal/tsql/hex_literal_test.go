// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"bytes"
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A hex literal is the bytes it spells: two digits a byte, an odd count read with a 0 in front, and 0x alone is empty.
func TestAHexLiteralIsItsBytes(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want []byte
	}{
		{"SELECT 0x10", []byte{0x10}},
		{"SELECT 0X1f", []byte{0x1F}},
		{"SELECT 0xabc", []byte{0x0A, 0xBC}},
		{"SELECT 0x0", []byte{0x00}},
		{"SELECT 0x", []byte{}},
		{"SELECT 0x0000000100000000", []byte{0, 0, 0, 1, 0, 0, 0, 0}},
		{"SELECT 0xFFFFFFFFFFFFFFFFFF", bytes.Repeat([]byte{0xFF}, 9)},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		got, ok := q.Select[0].Expr.Lit.([]byte)
		if !ok || got == nil || !bytes.Equal(got, c.want) {
			t.Errorf("%s: %T %v, want % x", c.sql, q.Select[0].Expr.Lit, q.Select[0].Expr.Lit, c.want)
		}
	}
}

func TestAHexLiteralInAnInListAndAnInsertIsItsBytes(t *testing.T) {
	q, err := Parse("SELECT x FROM t WHERE x IN (0x10, 0x0102, 0x)")
	if err != nil {
		t.Fatal(err)
	}
	vals, ok := q.Where.Pred.Value.([]any)
	if !ok || len(vals) != 3 {
		t.Fatalf("IN list = %v", q.Where.Pred.Value)
	}
	for i, want := range [][]byte{{0x10}, {1, 2}, {}} {
		if got, ok := vals[i].([]byte); !ok || !bytes.Equal(got, want) {
			t.Errorf("IN list item %d = %T %v, want % x", i, vals[i], vals[i], want)
		}
	}
	ins, ok, err := ParseWrite("INSERT INTO t (a, b) VALUES (0x01, 5), (0xFF00, 6)")
	if err != nil || !ok {
		t.Fatalf("INSERT: ok=%v err=%v", ok, err)
	}
	if got, ok := ins.Insert.Rows[1][0].([]byte); !ok || !bytes.Equal(got, []byte{0xFF, 0x00}) {
		t.Errorf("INSERT value = %T %v", ins.Insert.Rows[1][0], ins.Insert.Rows[1][0])
	}
}

// A minus before a hex literal is error 403, as SQL Server raises it at compile; a written 0 - 0x10 is a subtraction.
func TestAMinusBeforeAHexLiteralIsError403(t *testing.T) {
	for _, sql := range []string{
		"SELECT -0x10",
		"SELECT - 0x10",
		"SELECT -(0x10)",
		"SELECT x FROM t WHERE x = -0x10",
		"SELECT x FROM t WHERE x IN (1, -0x10)",
	} {
		_, err := Parse(sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 403 {
			t.Errorf("%s: error %v, want Msg 403", sql, err)
		}
	}
	q, err := Parse("SELECT 0 - 0x10, +0x10")
	if err != nil {
		t.Fatal(err)
	}
	if e := q.Select[0].Expr; e.Kind != tds.ValBinary || e.Op != "-" {
		t.Errorf("0 - 0x10 = kind %v op %q, want a subtraction", e.Kind, e.Op)
	}
	if got, ok := q.Select[1].Expr.Lit.([]byte); !ok || !bytes.Equal(got, []byte{0x10}) {
		t.Errorf("+0x10 = %T %v, want the bytes of 0x10", q.Select[1].Expr.Lit, q.Select[1].Expr.Lit)
	}
}
