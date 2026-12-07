// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package culture

import (
	"reflect"
	"testing"
)

func TestWellFormedFollowsSQLServer(t *testing.T) {
	for tag, want := range map[string]bool{
		"en": true, "en-US": true, "xyz-DE": true, "ab-Latn-t-1": true, "ab-DE-t": true, "ab-t-1": true, "a-1": true,
		"x-private": true, "es-419": true, "sr-Latn-RS": true, "de-DE-1996": true, "ab-123": true,
		"a": false, "abcd": false, "xyzw-DE": false, "ab-t": false, "ab-Latn-t": false, "ab-1-1": false,
		"ab-12": false, "ab-1234": false, "ab-DE-x-abcdefghi": false, "en-": false, "-en": false, "en--US": false,
		"en_US": false, "12-US": false, "": false,
	} {
		if got := WellFormed(tag); got != want {
			t.Errorf("WellFormed(%q) = %v, want %v", tag, got, want)
		}
	}
}

func TestLookupChain(t *testing.T) {
	de, ok := Lookup("de-DE")
	if !ok || de.Num.Dec != "," || de.Num.Grp != "." {
		t.Fatalf("de-DE = %+v, %v", de.Num, ok)
	}
	if up, _ := Lookup("DE-de"); up == nil || up.Num.Dec != "," {
		t.Errorf("a tag is read in any case")
	}
	us, _ := Lookup("en-US")
	if us.Num.Dec != "." || us.Num.Grp != "," || us.Cur.Sym != "$" {
		t.Errorf("en-US = %+v", us)
	}
	if d := Default(); d.Num.Dec != "." || d.Cur.Sym != "$" {
		t.Errorf("Default = %+v", d.Num)
	}
}

func TestLookupSubstitutesTheRegionCurrency(t *testing.T) {
	for tag, want := range map[string]struct{ sym, pos string }{
		"de-US": {"$", "n $"},
		"en-JP": {"\u00a5", "\u00a5n"},
		"de-QQ": {"\u00a4", "n \u00a4"},
	} {
		c, ok := Lookup(tag)
		if !ok || c.Cur.Sym != want.sym || c.Cur.Pos != want.pos {
			t.Errorf("%s = %q %q %v, want %q %q", tag, c.Cur.Sym, c.Cur.Pos, ok, want.sym, want.pos)
		}
	}
	if c, _ := Lookup("de-US"); c.Num.Dec != "," {
		t.Errorf("de-US keeps the separators of de")
	}
}

func TestLookupUnknownIsInvariantAndMalformedFails(t *testing.T) {
	load()
	inv := Invariant()
	for _, tag := range []string{"xx", "ab-123", "x-private", "qq-ZZ"} {
		c, ok := Lookup(tag)
		if !ok || !reflect.DeepEqual(c.Num, inv.Num) || c.Pat != inv.Pat {
			t.Errorf("%s should answer the invariant data, got %v %v", tag, ok, c)
		}
	}
	if _, ok := Lookup("en_US"); ok {
		t.Error("a malformed name must fail")
	}
}

func TestScottishGaelicIsGregorianWithGenitiveMonthNames(t *testing.T) {
	for _, tag := range []string{"gd", "gd-GB", "gd-DJ", "gd-ER", "gd-QQ", "gd-Latn", "gd-Latn-GB", "gd-Latn-DJ", "gd-Latn-ER", "gd-Latn-QQ", "gd-XX"} {
		c, ok := Lookup(tag)
		if !ok {
			t.Fatalf("%s must be found", tag)
		}
		if c.Names.MonthsGen[2] != "dhen Mhàrt" || c.Names.Months[2] != "Am Màrt" {
			t.Errorf("%s names its March %q and %q", tag, c.Names.Months[2], c.Names.MonthsGen[2])
		}
	}
	if c, _ := Lookup("gd-GB"); c.Cur.Sym != "£" {
		t.Errorf("gd-GB writes %q", c.Cur.Sym)
	}
	if c, _ := Lookup("gd-DJ"); c.Cur.Sym != "Fdj" {
		t.Errorf("gd-DJ writes %q", c.Cur.Sym)
	}
}

func TestEveryCultureNameFindsItsCalendar(t *testing.T) {
	for tag, want := range map[string]Calendar{
		"ar": UmAlQura, "ar-SA": UmAlQura, "ar-QQ": UmAlQura, "ar-XX": UmAlQura, "ar-Arab-SA": UmAlQura, "AR-sa": UmAlQura,
		"ar-EG": Gregorian, "ar-AE": Gregorian, "ar-DJ": Gregorian, "ar-001": Gregorian,
		"fa": Persian, "fa-IR": Persian, "fa-AF": Persian, "prs-AF": Persian, "ps-AF": Persian, "uz-Arab-AF": Persian, "lrc-IR": Persian, "mzn-IR": Persian, "ckb-IR": Persian, "ku-Arab-IR": Persian, "fa-XX": Persian,
		"ckb-IQ": Gregorian, "uz-Latn-UZ": Gregorian, "ps-PK": Persian,
		"th": Buddhist, "th-TH": Buddhist, "th-US": Buddhist, "gd": Gregorian, "gd-GB": Gregorian, "en-US": Gregorian,
	} {
		c, ok := Lookup(tag)
		if !ok || c.Cal != want {
			t.Errorf("%s: calendar %v (found %v), want %v", tag, c, ok, want)
		}
	}
}
