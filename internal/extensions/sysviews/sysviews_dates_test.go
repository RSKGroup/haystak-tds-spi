// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestADateColumnIsReportedAsItsOwnTypeBySysColumns(t *testing.T) {
	col := func(name, typ string) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: types.Time, Name: typ}}
	}
	schema := catalog.Schema{Tables: []catalog.Table{{Name: "ev", Columns: []catalog.Column{
		col("d", "date"), col("t", "time"), col("dt", "datetime"), col("d2", "datetime2"), col("sd", "smalldatetime"), col("dto", "datetimeoffset"), col("plain", ""),
	}}}}
	q, err := tsql.Parse("SELECT name, system_type_id, TYPE_NAME(system_type_id), max_length FROM sys.columns")
	if err != nil {
		t.Fatal(err)
	}
	rows, handled, err := sysviews.Resolve(schema, nil, []string{"shop"}, tds.Principal{}, nil, 0, q)
	if err != nil || !handled {
		t.Fatalf("handled %v, %v", handled, err)
	}
	want := map[string]string{"d": "40 date 3", "t": "41 time 5", "dt": "61 datetime 8", "d2": "42 datetime2 8", "sd": "58 smalldatetime 4", "dto": "43 datetimeoffset 10", "plain": "42 datetime2 8"}
	got := map[string]string{}
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			t.Fatal(err)
		}
		got[str(v[0])] = str(v[1]) + " " + str(v[2]) + " " + str(v[3])
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s: %q, want %q", name, got[name], w)
		}
	}
}
