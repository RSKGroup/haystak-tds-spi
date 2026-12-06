// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// ForeignKeyName is the key's own name, FK_<table>_<parent> for a key its backend gives none.
func ForeignKeyName(table string, fk catalog.ForeignKey) string {
	if fk.Name != "" {
		return fk.Name
	}
	return "FK_" + table + "_" + fk.RefTable
}

// ActionCode is the code sys.foreign_keys gives a rule: NO ACTION 0, CASCADE 1, SET NULL 2, SET DEFAULT 3.
func ActionCode(a catalog.ReferentialAction) int64 {
	switch a {
	case catalog.Cascade:
		return 1
	case catalog.SetNull:
		return 2
	case catalog.SetDefault:
		return 3
	}
	return 0
}

// ActionDesc is the text sys.foreign_keys gives a rule: NO_ACTION, CASCADE, SET_NULL or SET_DEFAULT.
func ActionDesc(a catalog.ReferentialAction) string {
	return strings.ReplaceAll(catalog.ReferentialAction(ActionCode(a)).String(), " ", "_")
}
