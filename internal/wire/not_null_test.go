// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// The flags of a column in COLMETADATA: bit 0 says the column may hold a NULL.
func TestAColumnThatIsNeverNullIsDescribedNotNullable(t *testing.T) {
	cols := []catalog.Column{
		{Name: "a", Type: types.Type{Kind: types.Int32, NonNull: true}},
		{Name: "b", Type: types.Type{Kind: types.Int32}},
	}
	out := colMetadata(cols)
	flags := func(at int) byte { return out[at+4] }
	if got := flags(3); got&0x01 != 0 {
		t.Errorf("a NonNull column has flags %#x, want the nullable bit clear", got)
	}
	next := 3 + 4 + 2 + len(typeInfo(cols[0].Type)) + 1 + len("a")*2
	if got := flags(next); got&0x01 == 0 {
		t.Errorf("a column from a table has flags %#x, want the nullable bit set", got)
	}
}
