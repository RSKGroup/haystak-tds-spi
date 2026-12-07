// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "strings"

// SelectInto reads the INTO of a SELECT that makes a table: the target as written, and the statement without the clause; false for any other statement, and for a WITH that leads to an INSERT, UPDATE, DELETE or MERGE.
func SelectInto(sql string) (target, rest string, ok bool) {
	ws := words(sql)
	if len(ws) == 0 {
		return "", "", false
	}
	if lead := strings.ToUpper(ws[0].text); lead != "SELECT" && lead != "WITH" {
		return "", "", false
	}
	for i, w := range ws {
		switch strings.ToUpper(w.text) {
		case "INSERT", "UPDATE", "DELETE", "MERGE":
			return "", "", false
		case "INTO":
			if i+1 >= len(ws) || strings.TrimSpace(StripComments(sql[w.end:ws[i+1].at])) != "" {
				return "", "", false
			}
			next := ws[i+1]
			return next.text, sql[:w.at] + sql[next.end:], true
		}
	}
	return "", "", false
}
