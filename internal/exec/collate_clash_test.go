// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func TestTheCollationNamesAreTheOnesSQLServer2022Lists(t *testing.T) {
	n := 0
	for _, class := range collationBases {
		n += len(strings.Fields(collationClasses[class]))
	}
	if n != 5508 {
		t.Errorf("%d collation names, want the 5508 of sys.fn_helpcollations()", n)
	}
	for _, name := range []string{
		"Latin1_General_CS_AS", "latin1_general_ci_as", "LATIN1_GENERAL_BIN2", "SQL_Latin1_General_CP1_CI_AS",
		"Latin1_General_100_CI_AS_SC_UTF8", "Latin1_General_100_BIN2_UTF8", "Japanese_Bushu_Kakusu_140_CI_AS_KS_WS",
		"Albanian_100_CS_AI_KS_WS_SC", "Turkish_100_CS_AI", "database_default", "DATABASE_DEFAULT", "catalog_default",
	} {
		if !knownCollation(name) {
			t.Errorf("%s is refused, SQL Server lists it", name)
		}
	}
	for _, name := range []string{
		"", "Nosuch", "Latin1_General", "Latin1_General_CS", "Latin1_General_CS_AS_Foo", "Latin1_General_CI_CS", "_CS_AS",
		"Latin1_General_BIN3", "SQL_Latin1_General_CP1_BIN3", "Latin1_General_100_CI_AS_UTF8_SC", "[Latin1_General_CS_AS]", "default",
	} {
		if knownCollation(name) {
			t.Errorf("%q is read, SQL Server refuses it", name)
		}
	}
}

func TestAnAggregateWithACollateToCheckIsNotLeftToABackend(t *testing.T) {
	q := &tds.Query{Table: "t", Select: []tds.SelectItem{{Agg: tds.AggCount, Arg: "*"}}}
	if ok, err := PushableOrderBy(q); !ok || err != nil {
		t.Fatalf("COUNT(*) is not pushed: %v, %v", ok, err)
	}
	q.Collated = []*tds.ValueExpr{{Kind: tds.ValCol, Col: "x", Collate: "Latin1_General_CS_AS"}}
	if ok, err := PushableOrderBy(q); ok || err != nil {
		t.Errorf("a query with a COLLATE to check is pushed: %v, %v", ok, err)
	}
}
