// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func TestAnAggregateWithARepeatedOrderTermIsNotPushed(t *testing.T) {
	count := []tds.SelectItem{{Column: "g"}, {Agg: tds.AggCount, Arg: "*", Alias: "c"}}
	countOnly := []tds.SelectItem{{Agg: tds.AggCount, Arg: "*", Alias: "c"}}
	cases := []struct {
		name  string
		sel   []tds.SelectItem
		order []tds.OrderItem
		want  bool
	}{
		{"a grouped name the list leaves out, in two cases", countOnly, []tds.OrderItem{{Column: "g"}, {Column: "G"}}, false},
		{"one term", count, []tds.OrderItem{{Column: "g"}}, true},
		{"a name and an alias of the other item", count, []tds.OrderItem{{Column: "g"}, {Column: "c"}}, true},
		{"the same name twice", count, []tds.OrderItem{{Column: "g"}, {Column: "g"}}, false},
		{"the same name in two cases", count, []tds.OrderItem{{Column: "g"}, {Column: "G"}}, false},
		{"the same position twice", count, []tds.OrderItem{{Ordinal: 1}, {Ordinal: 1}}, false},
		{"a position and the name it names", count, []tds.OrderItem{{Ordinal: 1}, {Column: "g"}}, false},
		{"an alias and its position", count, []tds.OrderItem{{Column: "c"}, {Ordinal: 2}}, false},
	}
	for _, c := range cases {
		q := &tds.Query{Table: "T", Select: c.sel, GroupBy: []string{"g"}, OrderBy: c.order}
		got, err := PushableOrderBy(q)
		if err != nil || got != c.want {
			t.Errorf("%s: PushableOrderBy = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}
