// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "strings"

// niladicNames are the reserved words SQL Server reads as a function with no parentheses, wherever an expression stands.
var niladicNames = map[string]bool{"SYSTEM_USER": true, "CURRENT_USER": true, "SESSION_USER": true, "USER": true}

// niladicCall reports whether the identifier at the next token is one of those words written bare: not bracketed or quoted, and not the start of a call or of a dotted name.
func (p *parser) niladicCall() bool {
	t := p.peek()
	return !t.quoted && niladicNames[strings.ToUpper(t.text)] && p.peekN(1).kind != tLParen && p.peekN(1).kind != tDot
}
