// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

var derivedRows = []nationalRow{
	{id: 1, g: "aesop", u: "aesop"},
	{id: 2, g: "AESOP", u: "AESOP"},
	{id: 3, g: "Aesop", u: "Aesop"},
	{id: 4, g: "a", u: "a"},
	{id: 5, g: "A", u: "A"},
	{id: 6, g: "b", u: "b"},
	{id: 7, g: "B", u: "B"},
	{id: 8, g: "x", u: "x"},
	{id: 9, g: "c", u: "c"},
	{id: 10, g: "coop", u: "coop"},
	{id: 11, g: "Coop", u: "Coop"},
	{id: 12, g: "a_b", u: "a_b"},
	{id: 13, null: true},
	{id: 14, g: "", u: ""},
	{id: 15, g: "ab", u: "ab"},
	{id: 16, g: "Ab", u: "Ab"},
	{id: 17, g: "aesop", u: "AESOP"},
}

// A column of a derived table or a WITH name carries the COLLATE of the select item it came from, through an alias, a nested derived table, a * and a function that keeps the collation, and orders, groups, compares, ranks, joins and merges as if the COLLATE were written wherever the column is read; a COLLATE written on the reading wins over it on its own operand and conflicts with it on the other one (Msg 468) (1559). Each answer is SQL Server 2022's for the statement as written (spec_derived.py).
func TestADerivedColumnCarriesTheCollateOfItsSelectItem(t *testing.T) {
	b := textBackend(t, "CN", derivedRows)
	for _, cases := range []*[]struct{ sql, want string }{&derivedCases, &derivedMoreCases} {
		for _, c := range *cases {
			if got := answerText(t, b, c.sql); got != c.want {
				t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
			}
		}
	}
}
