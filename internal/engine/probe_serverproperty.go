// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import "strings"

// plainTextArg says whether the bare call e passes one argument that is a plain text literal ('Edition' and nothing else). The probe reads its argument as the text between the quotes, so an N'...' name, a name joined from two texts, a number, NULL or a call is the parser's to read.
func plainTextArg(e string) bool {
	i := strings.IndexByte(e, '(')
	if i < 0 {
		return false
	}
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(e[i+1:]), ")"))
	return len(inner) >= 2 && inner[0] == '\'' && inner[len(inner)-1] == '\'' && !strings.Contains(inner[1:len(inner)-1], "'")
}
