// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestTheTypeAMessageNamesForAValueIsTheOneItDeclares(t *testing.T) {
	for _, c := range []struct {
		src  types.Type
		want string
	}{
		{types.Type{Kind: types.String, Name: "char", MaxLen: 2}, "char"},
		{types.Type{Kind: types.String, Name: "varchar", MaxLen: 2}, "varchar"},
		{types.Type{Kind: types.String, Name: "varchar"}, "varchar(max)"},
		{types.Type{Kind: types.String, Name: "nchar", MaxLen: 2}, "nchar"},
		{types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 2}, "nvarchar"},
		{types.Type{Kind: types.String, Name: "nvarchar"}, "nvarchar(max)"},
		{types.Type{Kind: types.String, Name: "ntext"}, "ntext"},
		{types.Type{Kind: types.String, Name: "NChar", MaxLen: 2}, "nchar"},
		{types.Type{Kind: types.String, MaxLen: 20}, "varchar"},
		{types.Type{Kind: types.String}, "varchar(max)"},
		{types.Type{Kind: types.String, Name: "xml"}, "varchar(max)"},
		{types.Type{Kind: types.Time, Name: "date"}, "date"},
		{types.Type{Kind: types.Time, Name: "datetimeoffset"}, "datetimeoffset"},
	} {
		if got := sourceName(c.src); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.src, got, c.want)
		}
	}
}
