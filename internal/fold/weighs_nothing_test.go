// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package fold

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// weighsNothingSet is the characters up to U+FFFF that SQL Server 2022 finds equal to nothing in an nvarchar (N'a' + NCHAR(i) + N'b' = N'ab'), one probe for each of the 65,536.
func weighsNothingSet(t *testing.T) map[rune]bool {
	t.Helper()
	f, err := os.Open("testdata/weighs_nothing_bmp.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	set := map[rune]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lo, hi, _ := strings.Cut(sc.Text(), "\t")
		a, err1 := strconv.Atoi(lo)
		b, err2 := strconv.Atoi(hi)
		if err1 != nil || err2 != nil {
			t.Fatalf("bad line %q", sc.Text())
		}
		for r := a; r <= b; r++ {
			set[rune(r)] = true
		}
	}
	return set
}

// A character weighs nothing in an nvarchar exactly where SQL Server says it does: each of the 65,536 up to U+FFFF as the oracle answered it, every character above U+FFFF, and a lone surrogate (1581).
func TestACharacterWeighsNothingInAnNvarcharWhereSQLServerSaysSo(t *testing.T) {
	set := weighsNothingSet(t)
	if len(set) < 19000 {
		t.Fatalf("%d characters in the oracle's answer", len(set))
	}
	wrong := 0
	for r := rune(0); r <= 0xFFFF; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		_, k, rank := natRune(r)
		if got := k == 0 && rank == 0; got != set[r] {
			wrong++
			if wrong <= 10 {
				t.Errorf("U+%04X: weighs nothing is %v, SQL Server says %v", r, got, set[r])
			}
		}
	}
	for _, r := range []rune{0x10000, 0x10001, 0x1F600, 0x1F601, 0x2F800, 0xE0001, 0x10FFFE, 0x10FFFF, 0xD800, 0xDBFF, 0xDC00, 0xDFFF} {
		if _, k, rank := natRune(r); k != 0 || rank != 0 {
			t.Errorf("U+%04X weighs something: %d weights, rank %d", r, k, rank)
		}
	}
	if wrong > 0 {
		t.Errorf("%d characters differ from SQL Server", wrong)
	}
}

// A text with characters that weigh nothing orders and equals as SQL Server 2022 ranks it: 6,000 random strings of one to five characters (letters, a digit, a blank, a hyphen, an apostrophe, an accent, a ligature, and eleven characters that weigh nothing, among them an emoji and a plane 2 ideograph), each with its rank in one ORDER BY (1581, gen_nothing_order.py).
func TestATextWithCharactersThatWeighNothingOrdersAsSQLServerDoes(t *testing.T) {
	checkOrder(t, "testdata/weighs_nothing_order.tsv", National, 6000)
	checkEquals(t, "testdata/weighs_nothing_order.tsv", National)
}

// A character that weighs nothing is not there for a search: it has no weights, so a pattern or a text that holds one finds what it finds without it, and its bytes are still the ones the unit spans.
func TestACharacterThatWeighsNothingHasNoWeightsAsAUnit(t *testing.T) {
	s := "a\U0001F600b"
	us := Units(s)
	if len(us) != 3 || us[0].N != 1 || us[1].N != 0 || us[2].N != 1 {
		t.Fatalf("units of %q: %+v", s, us)
	}
	if us[1].Off != 1 || us[1].End != 1+utf8.RuneLen(0x1F600) {
		t.Errorf("the emoji spans bytes %d to %d", us[1].Off, us[1].End)
	}
	if got, want := Weights(us), Weights(Units("ab")); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("weights %v, want those of ab %v", got, want)
	}
	if first, last, ok := Search(us, 0, Weights(Units("ab"))); !ok || first != 0 || last != 2 {
		t.Errorf("Search ab in a, emoji, b: %d %d %v", first, last, ok)
	}
}
