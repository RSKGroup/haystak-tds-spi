// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	_ "github.com/RSKGroup/haystak-tds-spi/internal/tsql" // sets exec.ParseSelect
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A computed column whose text is not an expression the engine reads is one that may be NULL, as is any computed column SQL Server cannot show to be never NULL.
func TestAComputedColumnOfUnreadableTextMayBeNull(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int32}}}
	for _, text := range []string{")(", "SUM([id])", "[id], [id]", "(select 1)"} {
		c := catalog.Column{Name: "c", Type: types.Type{Kind: types.Int32}, Computed: text}
		if !exec.ColumnNullable(c, cols) {
			t.Errorf("computed %q: ColumnNullable = false, want true", text)
		}
	}
	if exec.ColumnNullable(catalog.Column{Name: "c", Type: types.Type{Kind: types.Int32}, Computed: "[id]"}, cols) {
		t.Error("computed [id] over a column declared NOT NULL may be NULL: the parser is not set")
	}
	plain := catalog.Column{Name: "p", Type: types.Type{Kind: types.Int32}}
	if exec.ColumnNullable(plain, cols) {
		t.Error("a column that is not computed and not nullable is nullable")
	}
	plain.Type.Nullable = true
	if !exec.ColumnNullable(plain, cols) {
		t.Error("a nullable column that is not computed is not nullable")
	}
}
