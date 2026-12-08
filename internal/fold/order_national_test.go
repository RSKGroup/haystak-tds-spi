// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package fold

import (
	"bufio"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The answers are SQL Server 2022's for two nvarchar texts under SQL_Latin1_General_CP1_CI_AS (probe t3 of the lane C notes).
func TestANationalAnswersAsSQLServerDoes(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"co-op", "coop", 1}, {"aesop", "Æsop", 0}, {"strasse", "straße", 0}, {"a-b", "ac", -1},
		{"Þ", "th", 0}, {"ab", "a-b", -1}, {"résumé", "resume", 1}, {"o'brien", "obrien", 1},
		{"a_b", "ab", -1}, {"a b", "ab", -1}, {"a", "a   ", 0}, {"é", "f", -1},
		{"Ω", "ω", 0}, {"Ж", "ж", 0}, {"Жук", "Ωmega", 1},
		{"a-", "a", 1}, {"a-", "a ", 1}, {"a -", "a-", 1}, {"co'op", "co-op", -1}, {"€", "e", -1},
		{"a’b", "a'b", -1}, {"ﬁsh", "fish", 0}, {"Ǆ", "dz", 1}, {"1", "a", -1}, {"~", "a", -1},
		{"_", "-", 1}, {"+", "=", -1},
	}
	for _, c := range cases {
		if got := CompareKind(c.a, c.b, National); got != c.want {
			t.Errorf("CompareKind(%q, %q) = %d, SQL Server answers %d", c.a, c.b, got, c.want)
		}
		if got := CompareKind(c.b, c.a, National); got != -c.want {
			t.Errorf("CompareKind(%q, %q) = %d, SQL Server answers %d", c.b, c.a, got, -c.want)
		}
		if (c.want == 0) != (KeyKind(Pad(c.a), National) == KeyKind(Pad(c.b), National)) {
			t.Errorf("the keys of %q and %q do not follow their order", c.a, c.b)
		}
	}
}

// A text of ASCII characters that all weigh something is ordered by its weights alone: the fast path and the general one agree, and no two ASCII characters of one primary weight differ in their secondary.
func TestANationalFastPathAgreesWithTheGeneralOne(t *testing.T) {
	for a := 0; a < 0x80; a++ {
		for b := a + 1; b < 0x80; b++ {
			ca, cb := natChars[a], natChars[b]
			if ca.p != 0 && ca.p == cb.p && ca.s != cb.s {
				t.Errorf("%q and %q share a primary weight and not a secondary one", rune(a), rune(b))
			}
		}
	}
	rnd := rand.New(rand.NewSource(5))
	var plain []byte
	for c := 1; c < 0x80; c++ {
		if natChars[c].p != 0 {
			plain = append(plain, byte(c))
		}
	}
	text := func() string {
		b := make([]byte, rnd.Intn(6))
		for i := range b {
			b[i] = plain[rnd.Intn(len(plain))]
		}
		return string(b)
	}
	for i := 0; i < 20000; i++ {
		a, b := text(), text()
		fast, ok := compareNatASCII(a, b)
		if !ok {
			t.Fatalf("the fast path refused %q and %q", a, b)
		}
		var ba, bb [32]elem
		ea, _ := natElems(a, ba[:0], nil)
		eb, _ := natElems(b, bb[:0], nil)
		if general := compareElems(ea, eb, natSpace); general != fast {
			t.Fatalf("%q and %q: the fast path says %d, the general one %d", a, b, fast, general)
		}
	}
}

// The answers are SQL Server 2022's under Latin1_General_CS_AS for two nvarchar texts (probe t_cs of the lane C notes): the letters, then the accents, then the case of each letter, then the places of the special characters.
func TestANationalCaseSensitiveAnswersAsSQLServerDoes(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"co-op", "co'op", 1}, {"a-b", "ab-", -1}, {"-ab", "a-b", -1}, {"a-b", "a-b", 0}, {"A-b", "a-b", 1},
		{"a-B", "A-b", -1}, {"o-brien", "Obrien", -1}, {"a--b", "a-b", 1}, {"aé-", "ae-", 1}, {"Æ-", "ae-", 1}, {"ae", "Æ", -1},
	}
	for _, c := range cases {
		if got := CompareCS(c.a, c.b, National, false); got != c.want {
			t.Errorf("CompareCS(%q, %q) = %d, SQL Server answers %d", c.a, c.b, got, c.want)
		}
		if got := CompareCS(c.b, c.a, National, false); got != -c.want {
			t.Errorf("CompareCS(%q, %q) = %d, SQL Server answers %d", c.b, c.a, got, -c.want)
		}
	}
}

// A varchar-family text the gateway holds may carry a letter outside code page 1252; a case-sensitive order still tells its capital from its small letter.
func TestACaseSensitiveVarcharKeepsTheCaseOfAForeignLetter(t *testing.T) {
	if CompareCS("Ω", "ω", Varchar, false) <= 0 || CompareCS("Ω", "ω", Varchar, true) >= 0 {
		t.Errorf("Ω and ω compare equal under a case-sensitive varchar order")
	}
	if CompareKind("Ω", "ω", Varchar) != 0 {
		t.Errorf("Ω and ω differ under a case-insensitive varchar order")
	}
}

func TestANationalKeepsWhatItCannotRead(t *testing.T) {
	if CompareKind("a\xff", "a\xfe", National) == 0 || CompareKind("\xff", "", National) == 0 {
		t.Errorf("bytes that are no UTF-8 must not weigh nothing")
	}
	if CompareKind("\xfe", "\xff", National) >= 0 || CompareKind("\xfe", "\U0001F600", National) <= 0 {
		t.Errorf("bytes that are no UTF-8 must order by byte after every character")
	}
	if KeyKind("中", National) == KeyKind("丮", National) {
		t.Errorf("two characters the table does not cover share a key")
	}
	if CompareKind("\U0001F600", "\U0001F601", National) != 0 || CompareKind("\U0001F600", "", National) != 0 {
		t.Errorf("characters that weigh nothing do not equal the empty text and each other")
	}
}

// A key tells apart a text that differs by one weight or one place, however long, and takes no trailing space for a weight.
func TestANationalKeysDoNotCollide(t *testing.T) {
	if KeyKind(" ", National) != KeyKind("", National) || KeyKind("  ", National) != KeyKind(" ", National) {
		t.Errorf("a text of spaces is the empty text")
	}
	if KeyKind("ab\x02", National) == KeyKind("ab ", National) {
		t.Errorf("a special character and a weight of the same numbers share a key")
	}
	long := strings.Repeat("a", 70000)
	if KeyKind(long+"\x01", National) == KeyKind(strings.Repeat("a", 4464)+"\x01"+strings.Repeat("a", 65536), National) {
		t.Errorf("two places 65536 apart share a key")
	}
}

// The answers are SQL Server 2022's for a character beside the bound of a LIKE range under Latin1_General_CS_AS (gen_likechar.py): a ligature lies between its first letter and the capital of it.
func TestACharacterOfARangeIsOrderedAsSQLServerDoes(t *testing.T) {
	f, err := os.Open("testdata/like_range.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		a, rest, _ := strings.Cut(sc.Text(), "\t")
		b, w, _ := strings.Cut(rest, "\t")
		want, err := strconv.Atoi(w)
		if err != nil {
			t.Fatal(err)
		}
		ra, rb := []rune(a)[0], []rune(b)[0]
		if got := CompareChar(ra, rb); got != want {
			t.Errorf("CompareChar(%q, %q) = %d, SQL Server answers %d", a, b, got, want)
		}
		n++
	}
	if n != 4096 {
		t.Errorf("read %d pairs", n)
	}
}
