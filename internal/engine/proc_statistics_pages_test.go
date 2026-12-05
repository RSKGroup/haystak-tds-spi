// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A row declared wider than a page is one row to a page, not a division by zero.
func TestTablePagesOfRowsDeclaredWiderThanAPage(t *testing.T) {
	wide := catalog.Table{Name: "w", Columns: []catalog.Column{
		{Name: "a", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 8000}},
		{Name: "b", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 8000}},
	}}
	if got := tablePages(wide, 5); got != 5 {
		t.Errorf("5 rows declared 16000 bytes wide: %d pages, want 5", got)
	}
	if got := tablePages(wide, 0); got != 0 {
		t.Errorf("no rows: %d pages, want 0", got)
	}
}
