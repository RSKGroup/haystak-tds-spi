// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

const (
	labCS   = "Latin1_General_CS_AS"
	labBIN  = "Latin1_General_BIN"
	labBIN2 = "Latin1_General_BIN2"
	labCI   = "Latin1_General_CI_AS"
)

func conflictText(a, b, op string) string {
	return `Cannot resolve the collation conflict between "` + a + `" and "` + b + `" in the ` + op + ` operation.`
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Two labels conflict when they name two collations SQL Server lists, the later one is named first and the names print as SQL Server spells them (1562); DATABASE_DEFAULT and CATALOG_DEFAULT are the default collation.
func TestCollationConflictNamesTheLaterLabelFirst(t *testing.T) {
	for _, c := range []struct{ first, later, want string }{
		{labCS, labBIN, conflictText(labBIN, labCS, "equal to")},
		{"latin1_general_cs_as", "LATIN1_GENERAL_BIN", conflictText(labBIN, labCS, "equal to")},
		{labBIN, labBIN2, conflictText(labBIN2, labBIN, "equal to")},
		{"DATABASE_DEFAULT", labCS, conflictText(labCS, "SQL_Latin1_General_CP1_CI_AS", "equal to")},
		{labCS, "catalog_default", conflictText("SQL_Latin1_General_CP1_CI_AS", labCS, "equal to")},
		{labCS, "latin1_general_cs_as", ""},
		{"database_default", "SQL_Latin1_General_CP1_CI_AS", ""},
		{"database_default", "CATALOG_DEFAULT", ""},
		{labCS, "nosuchcoll", ""},
		{"nosuchcoll", labBIN, ""},
		{"", labBIN, ""},
		{labCS, "", ""},
	} {
		if got := errText(CollationConflict(c.first, c.later, "equal to")); got != c.want {
			t.Errorf("CollationConflict(%q, %q): got %q, want %q", c.first, c.later, got, c.want)
		}
	}
}

// The first label of an operation is set against each later one, a missing label is skipped, and the last conflict is the one reported (1562).
func TestConflictSetsTheFirstLabelAgainstEachLater(t *testing.T) {
	for _, c := range []struct {
		labels []string
		want   string
	}{
		{[]string{"", labCS, "", labBIN, labBIN2}, conflictText(labBIN2, labCS, "like")},
		{[]string{labCS, labBIN, labCS}, conflictText(labBIN, labCS, "like")},
		{[]string{labCS, labCS, labCS}, ""},
		{[]string{"", "", labBIN}, ""},
		{[]string{labBIN, labBIN2, labCI}, conflictText(labCI, labBIN, "like")},
	} {
		if got := errText(Conflict("like", c.labels...)); got != c.want {
			t.Errorf("Conflict(%q): got %q, want %q", c.labels, got, c.want)
		}
	}
}

// INTERSECT binds first, a run of one operation is one operation over all its operands, and the first operation that conflicts is the one reported; each case is SQL Server 2022's answer for the same SELECTs (1562).
func TestSetOpConflictFollowsThePrecedenceOfTheOperations(t *testing.T) {
	u, ua, in, ex := tds.SetUnion, tds.SetUnionAll, tds.SetIntersect, tds.SetExcept
	for _, c := range []struct {
		labels []string
		ops    []tds.SetOp
		want   string
	}{
		{[]string{labBIN, labCS, labCI}, []tds.SetOp{ua, ex}, conflictText(labCS, labBIN, "UNION ALL")},
		{[]string{labBIN, labCS, labCI}, []tds.SetOp{u, u}, conflictText(labCI, labBIN, "UNION")},
		{[]string{labBIN, labCS, labCI}, []tds.SetOp{in, u}, conflictText(labCS, labBIN, "INTERSECT")},
		{[]string{labBIN, labBIN2, labCI}, []tds.SetOp{u, in}, conflictText(labCI, labBIN2, "INTERSECT")},
		{[]string{labCS, labBIN, labCS}, []tds.SetOp{u, in}, conflictText(labCS, labBIN, "INTERSECT")},
		{[]string{labCS, "", labBIN}, []tds.SetOp{u, in}, conflictText(labBIN, labCS, "UNION")},
		{[]string{labBIN, labCS, labCI}, []tds.SetOp{ex, ua}, conflictText(labCS, labBIN, "EXCEPT")},
		{[]string{labCS, labCS, labBIN}, []tds.SetOp{ua, ex}, conflictText(labBIN, labCS, "EXCEPT")},
		{[]string{"", labBIN, ""}, []tds.SetOp{u, u}, ""},
		{[]string{labBIN}, nil, ""},
	} {
		if got := errText(SetOpConflict(c.labels, c.ops)); got != c.want {
			t.Errorf("SetOpConflict(%q, %v): got %q, want %q", c.labels, c.ops, got, c.want)
		}
	}
}
