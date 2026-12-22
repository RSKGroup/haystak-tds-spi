// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "strings"

// ReadsOnly is whether every statement of sql is a SELECT, or a WITH that leads to one, and no INSERT, UPDATE or DELETE (a MERGE holds one, and a WITH may lead to any) stands in it outside a string, a name or a comment: a text in which any value may be written as an expression.
func ReadsOnly(sql string) bool {
	n := 0
	for _, stmt := range Split(sql) {
		ws := words(stmt)
		if len(ws) == 0 {
			continue
		}
		n++
		if lead := strings.ToUpper(ws[0].text); lead != "SELECT" && lead != "WITH" {
			return false
		}
		for _, w := range ws {
			switch strings.ToUpper(w.text) {
			case "INSERT", "UPDATE", "DELETE":
				return false
			}
		}
	}
	return n > 0
}
