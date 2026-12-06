// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "strings"

// RoutineHead reports whether s opens with CREATE, ALTER or CREATE OR ALTER of a PROC or PROCEDURE, past any leading comments.
func RoutineHead(s string) bool {
	s = TrimLeadingComments(s)
	var seq []string
	for len(seq) < 4 {
		j := 0
		for j < len(s) && isNamePart(s[j]) {
			j++
		}
		if j == 0 {
			break
		}
		seq = append(seq, strings.ToUpper(s[:j]))
		s = TrimLeadingComments(s[j:])
	}
	switch len(seq) {
	case 0, 1:
		return false
	}
	if seq[0] == "CREATE" && seq[1] == "OR" {
		if len(seq) < 4 || seq[2] != "ALTER" {
			return false
		}
		return isProcWord(seq[3])
	}
	return (seq[0] == "CREATE" || seq[0] == "ALTER") && isProcWord(seq[1])
}

func isProcWord(w string) bool { return w == "PROC" || w == "PROCEDURE" }
