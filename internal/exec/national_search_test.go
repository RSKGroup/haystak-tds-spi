// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"bufio"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
)

func unhex(t *testing.T, h string) string {
	t.Helper()
	b, err := hex.DecodeString(h)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The answers of testdata/national_search.tsv are SQL Server 2022's (SQL_Latin1_General_CP1_CI_AS) for random nvarchar texts s, finds f and patterns p over letters, ligatures, accents, a hyphen, an apostrophe, blanks and characters that weigh nothing or count only by their place: CHARINDEX(f, s), CHARINDEX(f, s, 2), REPLACE(s, f, N'#'), whether NULLIF(s, f) is NULL, s LIKE p, PATINDEX(p, s) and s NOT LIKE p.
func TestNationalSearchesAnswerAsSQLServerDoes(t *testing.T) {
	file, err := os.Open("testdata/national_search.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	in := func(c, lo, hi rune) bool { return inRange(c, lo, hi, false, collNone, true) }
	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	n, bad := 0, 0
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) != 10 {
			t.Fatalf("line %d has %d fields", n+1, len(f))
		}
		n++
		s, find, p := unhex(t, f[0]), unhex(t, f[1]), unhex(t, f[2])
		num := func(i int) int64 { v, _ := strconv.ParseInt(f[i], 10, 64); return v }
		check := func(what string, got, want any) {
			if got != want {
				bad++
				if bad <= 40 {
					t.Errorf("%s of s=%q f=%q p=%q: got %v, SQL Server answers %v", what, s, find, p, got, want)
				}
			}
		}
		check("CHARINDEX", nationalCharIndex(find, s, 1), num(3))
		check("CHARINDEX from 2", nationalCharIndex(find, s, 2), num(4))
		check("REPLACE", nationalReplace(s, find, "#"), unhex(t, f[5]))
		check("NULLIF", fold.EqualKind(s, find, fold.National), num(6) == 1)
		check("LIKE", likeNational(s, p, 0, in), num(7) == 1)
		check("NOT LIKE", !likeNational(s, p, 0, in), num(9) == 1)
		check("PATINDEX", nationalPatIndex(p, s), num(8))
	}
	if n == 0 {
		t.Fatal("no cases")
	}
}

// A NUL in a pattern is no escape where none is written, and a byte that is no UTF-8 weighs as itself.
func TestANationalPatternWithoutAnEscapeReadsEveryCharacterAsItIs(t *testing.T) {
	in := func(c, lo, hi rune) bool { return inRange(c, lo, hi, false, collNone, true) }
	if !likeNational("ab", "a\x00%", 0, in) {
		t.Error("a NUL in a pattern was read as the escape")
	}
	if !likeNational("a\xffb", "a_b", 0, in) || likeNational("a\xffb", "ab", 0, in) {
		t.Error("a byte that is no UTF-8 was not read as a character of its own")
	}
	if us := fold.Units("a\xffb"); len(us) != 3 || us[1].N != 1 {
		t.Errorf("Units of a text with a bad byte = %v", us)
	}
}
