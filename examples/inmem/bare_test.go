// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package inmem

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/tdstest"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestSurfaceBare(t *testing.T) {
	b := New()
	b.tables = map[string]*table{}
	b.order = nil
	b.routines = map[string]*tds.Routine{}
	b.routineOrder = nil
	b.add(catalog.Table{Name: "haystak_conformance_test", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int64}},
		{Name: "name", Type: types.Type{Kind: types.String, MaxLen: 128}},
	}}, [][]any{{int64(1), "a"}, {int64(2), "b"}})
	tdstest.RunSurfaceBare(t, b)
}
