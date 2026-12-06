// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

func TestForeignKeyNameAndActions(t *testing.T) {
	if got := ForeignKeyName("t", catalog.ForeignKey{RefTable: "p"}); got != "FK_t_p" {
		t.Errorf("an unnamed key = %q; want FK_t_p", got)
	}
	if got := ForeignKeyName("t", catalog.ForeignKey{Name: "mine", RefTable: "p"}); got != "mine" {
		t.Errorf("a named key = %q; want mine", got)
	}
	for _, c := range []struct {
		a    catalog.ReferentialAction
		code int64
		desc string
	}{
		{catalog.NoAction, 0, "NO_ACTION"}, {catalog.Cascade, 1, "CASCADE"}, {catalog.SetNull, 2, "SET_NULL"}, {catalog.SetDefault, 3, "SET_DEFAULT"}, {catalog.ReferentialAction(9), 0, "NO_ACTION"}, {catalog.ReferentialAction(-1), 0, "NO_ACTION"},
	} {
		if got := ActionCode(c.a); got != c.code {
			t.Errorf("ActionCode(%d) = %d; want %d", int(c.a), got, c.code)
		}
		if got := ActionDesc(c.a); got != c.desc {
			t.Errorf("ActionDesc(%d) = %q; want %q", int(c.a), got, c.desc)
		}
	}
}
