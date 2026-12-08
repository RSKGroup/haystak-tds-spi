// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The rows of testdata/like_range.tsv are SQL Server 2022's answers (SQL_Latin1_General_CP1_CI_AS) for each pair of characters x and y of letters, ligatures, accents and marks: whether x LIKE '[y-Z]' and whether x LIKE '[ -y]', for an nvarchar (nv), a varchar under a Windows case-insensitive name (vw, Latin1_General_CI_AS) and a varchar under the default collation (vd); a pair neither range holds is left out.
func TestALikeRangeOfACaseInsensitiveConditionReadsTheOrderOfItsText(t *testing.T) {
	file, err := os.Open("testdata/like_range.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	sc := bufio.NewScanner(file)
	n, bad := 0, 0
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) != 5 {
			t.Fatalf("line %d has %d fields", n+1, len(f))
		}
		x, _ := strconv.ParseInt(f[1], 16, 32)
		y, _ := strconv.ParseInt(f[2], 16, 32)
		ge, le := f[3] == "1", f[4] == "1"
		kind := f[0]
		like := func(pattern string) bool {
			return likeTruth(string(rune(x)), pattern, false, collNone, kind == "vw", 0, kind == "nv") == truthTrue
		}
		n++
		if got := like("[" + string(rune(y)) + "-Z]"); got != ge {
			bad++
			if bad <= 30 {
				t.Errorf("%s: %q LIKE '[%c-Z]' is %v, SQL Server answers %v", kind, rune(x), rune(y), got, ge)
			}
		}
		if got := like("[ -" + string(rune(y)) + "]"); got != le {
			bad++
			if bad <= 30 {
				t.Errorf("%s: %q LIKE '[ -%c]' is %v, SQL Server answers %v", kind, rune(x), rune(y), got, le)
			}
		}
	}
	if n < 17000 {
		t.Fatalf("%d rows", n)
	}
}

// A COLLATE name asks for the Windows order of a range where it is a Windows collation that ignores case; the default, a SQL_ one, a _CS_ one and a _BIN one do not.
func TestOnlyAWindowsCollationThatIgnoresCaseAsksTheWindowsRangeOrder(t *testing.T) {
	for name, want := range map[string]bool{
		"Latin1_General_CI_AS": true, "latin1_general_ci_ai": true, "Latin1_General_100_CI_AS_KS_WS": true, "Hebrew_CI_AS": true,
		"": false, "SQL_Latin1_General_CP1_CI_AS": false, "sql_latin1_general_cp1_ci_as": false, "Latin1_General_CS_AS": false,
		"Latin1_General_BIN": false, "Latin1_General_BIN2": false, "DATABASE_DEFAULT": false, "database_default": false, "CATALOG_DEFAULT": false, "catalog_default": false,
	} {
		if got := windowsCI(name); got != want {
			t.Errorf("windowsCI(%q) = %v, want %v", name, got, want)
		}
	}
}

// A case-sensitive condition reads the order of its collation for a range even if a Windows order is asked for: [a-c] holds B, not C, in the dictionary order of a _CS_ collation and reads the characters as they were written in the other.
func TestACaseSensitiveRangeKeepsItsOrderWhereTheWindowsOneIsAsked(t *testing.T) {
	for _, windows := range []bool{false, true} {
		if likeMatch("C", "[a-c]", true, collDict, windows, 0) || !likeMatch("B", "[a-c]", true, collDict, windows, 0) {
			t.Errorf("windows=%v: a _CS_ range read the case-insensitive order", windows)
		}
		if !likeMatch("C", "[a-c]", false, collNone, !windows, 0) {
			t.Errorf("windows=%v: a case-insensitive range did not take C", !windows)
		}
	}
}
