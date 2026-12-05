// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// ~ x is a unary ValBinary with Op "~", a 0 on its left as the unary minus has and x on its right, which a backend that reads no ValBinary of this shape leaves alone.
func TestTheBitwiseNotIsAUnaryNodeWithAZeroOnItsLeft(t *testing.T) {
	q, err := Parse("SELECT ~ id FROM t")
	if err != nil {
		t.Fatal(err)
	}
	ve := q.Select[0].Expr
	if ve == nil || ve.Kind != tds.ValBinary || ve.Op != "~" || !ve.Unary {
		t.Fatalf("~ id is %+v, want a unary ValBinary with Op ~", ve)
	}
	if ve.Left == nil || ve.Left.Kind != tds.ValLit || ve.Left.Lit != int64(0) || ve.Right == nil || ve.Right.Kind != tds.ValCol || ve.Right.Col != "id" {
		t.Errorf("~ id has left %+v and right %+v", ve.Left, ve.Right)
	}
}
