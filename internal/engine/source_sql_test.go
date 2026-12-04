// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"regexp"
	"strings"
)

var sourceRef = regexp.MustCompile(`(?i)(\bFROM\s+|\bJOIN\s+|,\s*)(W|T)\b(\s+AS\s+|\s+)?([a-z_]\w*)?`)

var notAnAlias = map[string]bool{"WHERE": true, "ON": true, "JOIN": true, "INNER": true, "LEFT": true, "RIGHT": true, "FULL": true, "CROSS": true, "OUTER": true, "GROUP": true, "ORDER": true, "HAVING": true, "UNION": true, "INTERSECT": true, "EXCEPT": true, "OPTION": true}

// sourceSQL puts the rows of W and T in place of each source that names one of them, after FROM, after JOIN and after a comma, with or without an alias.
func sourceSQL(sql string) string {
	var b strings.Builder
	last := 0
	for _, m := range sourceRef.FindAllStringSubmatchIndex(sql, -1) {
		name := sql[m[4]:m[5]]
		end := m[1]
		if end < len(sql) && (sql[end] == '.' || sql[end] == '(') {
			continue
		}
		if m[1] > m[5] && m[8] < 0 && end < len(sql) && sql[m[5]] == '.' {
			continue
		}
		alias := name
		after := m[5]
		if m[8] >= 0 && !notAnAlias[strings.ToUpper(sql[m[8]:m[9]])] {
			alias = sql[m[8]:m[9]]
			after = m[9]
		}
		if strings.HasPrefix(sql[m[5]:], ".") {
			continue
		}
		vals, cols := windowFrameRows, "id,g,x,d,dt"
		if strings.EqualFold(name, "T") {
			vals, cols = subSelectT, "id,g,x"
		}
		vals = vals[:strings.LastIndex(vals, " AS ")]
		b.WriteString(sql[last:m[2]])
		b.WriteString(sql[m[2]:m[3]])
		b.WriteString(vals + " AS " + alias + "(" + cols + ")")
		last = after
	}
	b.WriteString(sql[last:])
	return b.String()
}
