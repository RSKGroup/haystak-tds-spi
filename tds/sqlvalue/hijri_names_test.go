// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"testing"
	"unicode/utf8"
)

// the Hijri month names an nvarchar holds are Arabic letters and the ones a varchar holds are one question mark per letter, a space kept, as the container prints them.
func TestHijriMonthNamesAreArabicToAnNvarcharAndQuestionMarksToAVarchar(t *testing.T) {
	narrow := []string{"????", "???", "???? ?????", "???? ??????", "????? ??????", "????? ???????", "???", "?????", "?????", "????", "?? ??????", "?? ?????"}
	if len(hijriNames) != 12 {
		t.Fatalf("%d names", len(hijriNames))
	}
	seen := map[string]bool{}
	for m := 1; m <= 12; m++ {
		wide, plain := hijriMonthName(m, true), hijriMonthName(m, false)
		if plain != narrow[m-1] {
			t.Errorf("month %d for a varchar: %q, want %q", m, plain, narrow[m-1])
		}
		if utf8.RuneCountInString(wide) != utf8.RuneCountInString(plain) || wide == plain || seen[wide] {
			t.Errorf("month %d for an nvarchar: %q (a varchar's %q, seen %v)", m, wide, plain, seen[wide])
		}
		seen[wide] = true
	}
	if got := hijriMonthName(1, true); got != "\u0645\u062d\u0631\u0645" {
		t.Errorf("Muharram is %q", got)
	}
}
