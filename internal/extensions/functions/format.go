// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"strings"
	"time"
)

func init() {
	// FORMAT(value, format): .NET-style formatting of a number or datetime. Standard numeric specifiers
	// (N/F/D/C/P/X) plus simple custom patterns; datetime via .NET token mapping (yyyy/MM/dd/HH/mm/ss/…).
	register("FORMAT", func(a []any) any {
		if len(a) < 2 || a[0] == nil {
			return nil
		}
		f := argStr(a, 1)
		if t, ok := a[0].(time.Time); ok {
			return formatDate(t, f)
		}
		if n, ok := numberOf(a[0]); ok {
			return formatNumber(n, f)
		}
		return nil
	})
}

// dateTokens maps .NET datetime tokens to Go reference-layout fragments, longest-first per letter.
var dateTokens = []struct{ net, layout string }{
	{"yyyy", "2006"}, {"yy", "06"},
	{"MMMM", "January"}, {"MMM", "Jan"}, {"MM", "01"}, {"M", "1"},
	{"dddd", "Monday"}, {"ddd", "Mon"}, {"dd", "02"}, {"d", "2"},
	{"HH", "15"}, {"hh", "03"}, {"h", "3"},
	{"mm", "04"}, {"ss", "05"}, {"tt", "PM"},
}

func formatDate(t time.Time, f string) string {
	var b strings.Builder
	for i := 0; i < len(f); {
		matched := false
		for _, tok := range dateTokens {
			if strings.HasPrefix(f[i:], tok.net) {
				b.WriteString(t.Format(tok.layout))
				i += len(tok.net)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(f[i])
			i++
		}
	}
	return b.String()
}
