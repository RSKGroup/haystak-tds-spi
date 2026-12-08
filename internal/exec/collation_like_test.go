// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// The answers are SQL Server 2022's for [a-c] under each collation (the oracle cases of internal/engine/collation_like_cases_test.go): a small letter before its capital under a _CS_ name, a capital first under a SQL_ varchar, code points under a _BIN name and in the default order none of the case counts.
func TestARangeOfALikeIsMatchedInTheOrderOfItsCollation(t *testing.T) {
	for _, c := range []struct {
		name  string
		exact bool
		kind  collKind
		in    string
		out   string
	}{
		{"dictionary", true, collDict, "aAbBcæÆ", "Cd"},
		{"sql varchar", true, collDictUpper, "aBbCc", "Ad"},
		{"code point", true, collCode, "abc", "ABCd"},
		{"no order", true, collNone, "abc", "ABCd"},
		{"default", false, collNone, "aAbBcC", "d"},
	} {
		for _, r := range c.in {
			if !likeMatch(string(r), "[a-c]", c.exact, c.kind, false, 0) {
				t.Errorf("%s: %q is out of [a-c]", c.name, r)
			}
		}
		for _, r := range c.out {
			if likeMatch(string(r), "[a-c]", c.exact, c.kind, false, 0) {
				t.Errorf("%s: %q is in [a-c]", c.name, r)
			}
		}
	}
	if likeMatch("B", "[^a-c]", true, collDict, false, 0) || !likeMatch("C", "[^a-c]", true, collDict, false, 0) {
		t.Errorf("[^a-c] under a dictionary order takes B and not C")
	}
}

// A predicate of no Env, or of an Env that noted no COLLATE, is ordered by the COLLATE written on its operands alone.
func TestAPredicateWithNoEnvIsOrderedByItsOwnCollate(t *testing.T) {
	const cs, sql = "Latin1_General_CS_AS", "SQL_Latin1_General_CP1_CS_AS"
	var none *Env
	if none.collatedOrder("g") != collNone {
		t.Errorf("a nil Env orders a column")
	}
	left := &tds.Predicate{CaseSensitive: true, LeftExpr: &tds.ValueExpr{Kind: tds.ValCol, Col: "g", Collate: cs}}
	if got := none.predicateKind(left); got != collDict {
		t.Errorf("a nil Env reads the COLLATE of the left side as %v", got)
	}
	if got := none.predicateKind(&tds.Predicate{CaseSensitive: true, Column: "g"}); got != collNone {
		t.Errorf("a nil Env orders a predicate of no COLLATE as %v", got)
	}
	max := &tds.ValueExpr{Kind: tds.ValFunc, Func: "MAX", Args: []*tds.ValueExpr{{Kind: tds.ValCol, Col: "u"}}, Collate: sql}
	if got := none.predicateKind(&tds.Predicate{CaseSensitive: true, LeftExpr: max}); got != collDictUpper {
		t.Errorf("a nil Env reads an aggregate of no type as %v", got)
	}
	right := &tds.Predicate{CaseSensitive: true, Column: "g", Value: &tds.ValueExpr{Kind: tds.ValLit, Lit: "x", Collate: cs}}
	if got := none.predicateKind(right); got != collDict {
		t.Errorf("a nil Env reads the COLLATE of the right side as %v", got)
	}
	lit := func(label string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: "x", Collate: label} }
	for _, c := range []struct {
		name     string
		p        *tds.Predicate
		national bool
		want     collKind
	}{
		{"left", &tds.Predicate{LeftExpr: lit(cs), Value: lit("")}, false, collDict},
		{"right", &tds.Predicate{LeftExpr: lit(""), Value: lit(cs)}, false, collDict},
		{"left first", &tds.Predicate{LeftExpr: lit(cs), Value: lit("Latin1_General_BIN")}, false, collDict},
		{"sql varchar", &tds.Predicate{LeftExpr: lit(sql), Value: lit("")}, false, collDictUpper},
		{"sql national", &tds.Predicate{LeftExpr: lit(sql), Value: lit("")}, true, collDict},
		{"binary", &tds.Predicate{LeftExpr: lit("Latin1_General_BIN"), Value: lit("")}, false, collCode},
		{"case insensitive", &tds.Predicate{LeftExpr: lit("Latin1_General_CI_AS"), Value: lit("")}, false, collNone},
		{"plain pattern", &tds.Predicate{LeftExpr: lit(cs), Value: "x"}, false, collDict},
	} {
		if got := foldKind(c.p, c.national); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
