// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "strings"

// leadWords open a statement; at paren depth 0 none of them can continue an expression.
var leadWords = map[string]bool{
	"SELECT": true, "INSERT": true, "UPDATE": true, "DELETE": true, "MERGE": true, "DECLARE": true,
	"SET": true, "WITH": true, "EXEC": true, "EXECUTE": true, "IF": true, "WHILE": true, "BEGIN": true,
	"PRINT": true, "RETURN": true, "USE": true, "CREATE": true, "ALTER": true, "DROP": true,
	"TRUNCATE": true, "RAISERROR": true, "THROW": true, "GOTO": true, "WAITFOR": true,
	"BREAK": true, "CONTINUE": true, "COMMIT": true, "ROLLBACK": true, "SAVE": true,
}

type word struct {
	text       string
	at, end    int
	depth      int
	parenAfter bool
	comma      bool
}

// words lists s's identifiers and keywords with their paren depth, skipping strings and comments.
func words(s string) []word {
	var out []word
	depth := 0
	comma := false
	for i := 0; i < len(s); {
		if j := SkipComment(s, i); j > i {
			i = j
			continue
		}
		c := s[i]
		j := i + 1
		switch {
		case c == '\'':
			j = skipString(s, i)
		case c == '[':
			j = skipBracket(s, i)
			out = append(out, word{text: s[i:j], at: i, end: j, depth: depth, comma: comma})
			comma = false
		case c == ',':
			comma = true
		case c == '(':
			depth++
			if n := len(out); n > 0 && strings.TrimSpace(s[out[n-1].end:i]) == "" {
				out[n-1].parenAfter = true
			}
		case c == ')':
			if depth > 0 {
				depth--
			}
		case isWordByte(c):
			for j < len(s) && isWordByte(s[j]) {
				j++
			}
			out = append(out, word{text: s[i:j], at: i, end: j, depth: depth, comma: comma})
			comma = false
		}
		i = j
	}
	return out
}

func isWordByte(c byte) bool { return isNamePart(c) || c == '@' || c == '#' || c == '$' || c == '.' }

// cutStatements splits text that T-SQL reads as several statements with no ';' between them.
func cutStatements(s string) []string {
	var out []string
	for s = TrimLeadingComments(s); s != ""; s = TrimLeadingComments(s) {
		end := statementEnd(s)
		out = append(out, strings.TrimSpace(s[:end]))
		s = s[end:]
	}
	return out
}

// statementEnd is where the statement that opens s stops, judged by the first word of the next one.
func statementEnd(s string) int {
	ws := words(s)
	if len(ws) == 0 {
		return len(s)
	}
	lead := strings.ToUpper(ws[0].text)
	if lead == "CREATE" {
		if end := createEnd(s, ws); end >= 0 {
			return end
		}
	}
	if lead == "ALTER" {
		if end := alterTableEnd(s, ws); end >= 0 {
			return end
		}
	}
	if lead == "SELECT" || lead == "WITH" {
		if at := queryBoundary(s, lead == "WITH"); at >= 0 {
			return min(at, queryStatementEnd(s, ws, lead))
		}
	}
	return queryStatementEnd(s, ws, lead)
}

// alterTableEnd is where the ALTER TABLE that opens s stops, judged by the first word of the next statement; -1 when it runs to the end of s, as an ALTER of a routine does. Within it the IF EXISTS of a drop list, ON DELETE and ON UPDATE, and WITH (CHECK, NOCHECK, VALUES, a list of options) open no statement.
func alterTableEnd(s string, ws []word) int {
	if len(ws) < 3 || !strings.EqualFold(ws[1].text, "TABLE") {
		return -1
	}
	k := 3
	for k < len(ws) && ws[k].at == ws[k-1].end { // the rest of a name written in parts
		k++
	}
	for k++; k < len(ws); k++ {
		w := ws[k]
		u := strings.ToUpper(w.text)
		if w.depth != 0 || !leadWords[u] {
			continue
		}
		switch {
		case u == "WITH":
		case u == "IF" && k+1 < len(ws) && strings.EqualFold(ws[k+1].text, "EXISTS") && ifExistsOfDrop(s, ws, k):
		case (u == "DELETE" || u == "UPDATE") && strings.EqualFold(ws[k-1].text, "ON"):
		default:
			return w.at
		}
	}
	return -1
}

// ifExistsOfDrop is whether the IF at ws[k] belongs to a DROP list of an ALTER TABLE (after COLUMN, CONSTRAINT or a comma) and not to an IF statement.
func ifExistsOfDrop(s string, ws []word, k int) bool {
	prev := strings.ToUpper(ws[k-1].text)
	return prev == "COLUMN" || prev == "CONSTRAINT" || strings.HasSuffix(strings.TrimRight(s[:ws[k].at], " \t\r\n"), ",")
}

// dropIfExistsAt is whether ws[k] is the IF of DROP <object> IF EXISTS, which opens no statement.
func dropIfExistsAt(ws []word, k int) bool {
	return k == 2 && k+1 < len(ws) && strings.EqualFold(ws[k].text, "IF") && strings.EqualFold(ws[k+1].text, "EXISTS")
}

func queryStatementEnd(s string, ws []word, lead string) int {
	if lead == "BEGIN" && len(ws) > 1 && tranWord(ws[1].text) || lead == "BEGIN" && len(ws) > 2 && strings.EqualFold(ws[1].text, "DISTRIBUTED") && tranWord(ws[2].text) {
		lead = "COMMIT" // BEGIN TRAN ends where COMMIT does: at the next statement
	}
	values, ownSet, execed := false, false, false
	for k := 1; k < len(ws); k++ {
		w := ws[k]
		if w.depth != 0 {
			continue
		}
		u := strings.ToUpper(w.text)
		hint := u == "WITH" && (w.parenAfter || groupModifier(ws, k)) // a table hint, WITH (NOLOCK), or the WITH ROLLUP of a GROUP BY, not a new statement
		switch lead {
		case "CREATE", "ALTER":
			return len(s) // a routine body runs to the end of its batch
		case "USE":
			return w.end
		case "DECLARE", "SET", "EXEC", "EXECUTE", "PRINT", "DROP", "TRUNCATE", "RAISERROR", "THROW", "WAITFOR":
			if u == "CURSOR" && lead == "DECLARE" {
				return len(s)
			}
			if leadWords[u] && !hint && (lead != "DROP" || !dropIfExistsAt(ws, k)) {
				return w.at
			}
		case "COMMIT", "ROLLBACK", "SAVE":
			if leadWords[u] && (u != "WITH" || (!w.parenAfter && (k+1 >= len(ws) || !strings.EqualFold(ws[k+1].text, "MARK")))) {
				return w.at // COMMIT WITH (DELAYED_DURABILITY = ON) and BEGIN TRAN n WITH MARK stay one statement
			}
		case "WITH":
			if u == "SELECT" || u == "INSERT" || u == "UPDATE" || u == "DELETE" || u == "MERGE" {
				lead = u // the CTE's statement: its words follow that statement's rules
			}
		case "SELECT":
			switch {
			case u == "SELECT":
				if !setOpWord(ws[k-1].text) && !operandWord(ws[k-1].text) {
					return w.at
				}
			case u == "MERGE" && joinWord(ws[k-1].text): // a join hint: INNER MERGE JOIN
			case u == "WITH":
				if !hint && !afterTop(ws[:k]) && !afterTable(ws[:k]) && (k+1 >= len(ws) || !strings.EqualFold(ws[k+1].text, "TIES")) {
					return w.at
				}
			case leadWords[u]:
				return w.at
			}
		case "UPDATE", "DELETE":
			switch {
			case u == "SET" && lead == "UPDATE" && !ownSet:
				ownSet = true // an UPDATE has one SET clause; a second SET starts a statement
			case hint:
			case leadWords[u]:
				return w.at
			}
		case "MERGE":
			switch {
			case u == "SET" && strings.EqualFold(ws[k-1].text, "UPDATE"):
			case u == "INSERT" || u == "UPDATE" || u == "DELETE" || hint: // its WHEN ... THEN actions
			case leadWords[u]:
				return w.at
			}
		case "INSERT":
			values = values || u == "VALUES"
			switch {
			case u == "SELECT" && !values && !execed:
				lead = "SELECT" // INSERT ... SELECT is one statement, INSERT ... VALUES (...) then SELECT two; the rest of it reads as a SELECT
			case u == "EXEC" || u == "EXECUTE":
				execed = true
			case hint:
			case leadWords[u]:
				return w.at
			}
		default:
			if u == "DECLARE" || u == "USE" || u == "SET" {
				return w.at
			}
		}
	}
	return len(s)
}

func tranWord(s string) bool {
	return strings.EqualFold(s, "TRAN") || strings.EqualFold(s, "TRANSACTION")
}

// groupModifier is whether ws[k] is the WITH of GROUP BY ... WITH ROLLUP or WITH CUBE; a CTE named rollup or cube is followed by AS.
func groupModifier(ws []word, k int) bool {
	if k+1 >= len(ws) {
		return false
	}
	next := strings.ToUpper(ws[k+1].text)
	if next != "ROLLUP" && next != "CUBE" {
		return false
	}
	return k+2 >= len(ws) || !strings.EqualFold(ws[k+2].text, "AS")
}

// operandWord is a word that SQL Server follows with an operand, so a SELECT after it is not a new statement.
func operandWord(s string) bool {
	switch strings.ToUpper(s) {
	case "EXISTS", "IN":
		return true
	}
	return false
}

func joinWord(s string) bool {
	switch strings.ToUpper(s) {
	case "INNER", "LEFT", "RIGHT", "FULL", "OUTER":
		return true
	}
	return false
}

func setOpWord(s string) bool {
	switch strings.ToUpper(s) {
	case "UNION", "ALL", "ANY", "SOME", "EXCEPT", "INTERSECT":
		return true
	}
	return false
}

// queryBoundary is where a parenthesized query starts a statement of its own: a ( that opens a SELECT and follows a string, a [name], a number or a ), where no expression can go on, or -1; after a WITH list the main query may be that parenthesized query, so a WITH statement has none before its own SELECT.
func queryBoundary(s string, with bool) int {
	depth, prev, ws, we := 0, byte(0), 0, 0
	before := "" // the word before the last one
	main := !with
	inBody, bodyClosed := false, false
	for i := 0; i < len(s); {
		if j := SkipComment(s, i); j > i {
			i = j
			continue
		}
		c := s[i]
		if depth == 0 && bodyClosed && !main && !isSpace(c) && c != '(' && c != ')' {
			if c == ',' {
				bodyClosed = false
			} else {
				main = true
			}
		}
		switch {
		case isSpace(c):
			i++
			continue
		case c == '\'':
			i, prev = skipString(s, i), '\''
			continue
		case c == '[':
			i, prev = skipBracket(s, i), ']'
			continue
		case c == '"':
			i, prev = quotedEnd(s, i), ']'
			continue
		case c == '(':
			asBody := depth == 0 && !main && !bodyClosed && strings.EqualFold(s[ws:we], "AS")
			first := depth == 0 && bodyClosed && !main
			if first {
				main = true
			}
			if depth == 0 && main && !first && operandEnd(s[ws:we], prev) && !topCount(before, s[ws:we]) && opensQuery(s[i+1:]) {
				return i
			}
			inBody = inBody || asBody
			depth++
		case c == ')':
			depth = max(depth-1, 0)
			if depth == 0 && inBody {
				inBody, bodyClosed = false, true
			}
		case isWordByte(c):
			if i == we {
				we++
			} else {
				before = s[ws:we]
				ws, we = i, i+1
			}
		}
		prev = c
		i++
	}
	return -1
}

// topCount is whether word is the number after TOP, which a select item in parentheses may follow.
func topCount(before, word string) bool {
	return strings.EqualFold(before, "TOP") && strings.Trim(word, "0123456789") == ""
}

// afterTop is whether the words end with the count of a TOP, which a WITH after it belongs to.
func afterTop(ws []word) bool {
	n := len(ws)
	switch {
	case n >= 1 && strings.EqualFold(ws[n-1].text, "PERCENT"):
		return true
	case n >= 2 && strings.EqualFold(ws[n-2].text, "TOP"):
		return strings.Trim(ws[n-1].text, "0123456789") == ""
	}
	return false
}

// afterTable is whether the words end with a table of the FROM list, a name and perhaps an alias with or without AS, which a WITH after it belongs to as the start of a table hint, however it goes on; a table hint in brackets before the WITH ends the table, so a WITH after it starts a statement.
func afterTable(ws []word) bool {
	var top []word
	for _, w := range ws {
		if w.depth == 0 {
			top = append(top, w)
		}
	}
	for _, size := range []int{1, 2, 3} { // name, name alias, name AS alias
		n := len(top) - size
		if n < 1 || top[n].parenAfter {
			continue
		}
		before := strings.ToUpper(top[n-1].text)
		if before == "FROM" || before == "JOIN" || top[n].comma && inFromList(top[:n]) {
			return true
		}
	}
	return false
}

// inFromList is whether the words, before a name that follows a comma, hold a FROM: a name after a comma in a select list is no table.
func inFromList(top []word) bool {
	for _, w := range top {
		if strings.EqualFold(w.text, "FROM") {
			return true
		}
	}
	return false
}

// operandEnd is whether the token before a ( ends an operand: a string, a [name], a ) or a number, but not a name, which would be a call; word is the last run of name characters and prev the last character.
func operandEnd(word string, prev byte) bool {
	switch {
	case prev == '\'' || prev == ']' || prev == ')':
		return true
	case isWordByte(prev):
		return strings.Trim(word, "0123456789.") == ""
	}
	return false
}

// opensQuery is whether s, the text after a (, goes on with a SELECT, perhaps in more parentheses.
func opensQuery(s string) bool {
	i := 0
	for i < len(s) {
		if j := SkipComment(s, i); j > i {
			i = j
		} else if isSpace(s[i]) || s[i] == '(' {
			i++
		} else {
			break
		}
	}
	return len(s) >= i+6 && strings.EqualFold(s[i:i+6], "SELECT") && (len(s) == i+6 || !isWordByte(s[i+6]))
}

// quotedEnd is the index past the "name" that opens at i.
func quotedEnd(s string, i int) int {
	if j := strings.IndexByte(s[i+1:], '"'); j >= 0 {
		return i + j + 2
	}
	return len(s)
}

// createEnd is where a CREATE TABLE or CREATE INDEX that opens s stops, or -1 for any other CREATE, which runs to the end of its batch as a view, procedure, function or trigger does.
func createEnd(s string, ws []word) int {
	if len(ws) < 2 {
		return -1
	}
	if strings.EqualFold(ws[1].text, "TABLE") {
		return createTableEnd(s)
	}
	for k := 1; k < len(ws) && k < 5; k++ {
		switch strings.ToUpper(ws[k].text) {
		case "UNIQUE", "CLUSTERED", "NONCLUSTERED", "COLUMNSTORE", "SPATIAL", "XML", "PRIMARY", "SELECTIVE":
			continue
		case "INDEX":
			for _, w := range ws[k+1:] {
				if w.depth == 0 && leadWords[strings.ToUpper(w.text)] && (!w.parenAfter || !strings.EqualFold(w.text, "WITH")) {
					return w.at
				}
			}
			return len(s)
		}
		break
	}
	return -1
}

// createTableEnd is the index past the ) that closes the column list of the CREATE TABLE that opens s (or past AS FILETABLE) and past the table options after it (ON, TEXTIMAGE_ON, FILESTREAM_ON, WITH (...), AS NODE or EDGE), or -1 where there is none to find.
func createTableEnd(s string) int {
	i := skipBlank(s, wordRunEnd(s, skipBlank(s, wordRunEnd(s, skipBlank(s, 0))))) // CREATE TABLE
	j := nameEnd(s, i)
	if j == i {
		return -1
	}
	i = skipBlank(s, j)
	end := -1
	switch q := wordRunEnd(s, i); {
	case i < len(s) && s[i] == '(':
		end = groupEnd(s, i)
	case strings.EqualFold(s[i:q], "AS"): // CREATE TABLE name AS FILETABLE
		if p := skipBlank(s, q); strings.EqualFold(s[p:wordRunEnd(s, p)], "FILETABLE") {
			end = wordRunEnd(s, p)
		}
	}
	if end < 0 {
		return -1
	}
	for {
		i := skipBlank(s, end)
		j := wordRunEnd(s, i)
		switch strings.ToUpper(s[i:j]) {
		case "ON", "TEXTIMAGE_ON", "FILESTREAM_ON":
			at := skipBlank(s, j)
			name := nameEnd(s, at)
			if name == at {
				return end
			}
			end = name
			if p := skipBlank(s, end); p < len(s) && s[p] == '(' { // ON scheme (column)
				if g := groupEnd(s, p); g >= 0 {
					end = g
				}
			}
		case "WITH":
			p := skipBlank(s, j)
			if p >= len(s) || s[p] != '(' {
				return end
			}
			if end = groupEnd(s, p); end < 0 {
				return len(s)
			}
		case "AS":
			p := skipBlank(s, j)
			q := wordRunEnd(s, p)
			if k := strings.ToUpper(s[p:q]); k != "NODE" && k != "EDGE" {
				return end
			}
			end = q
		default:
			return end
		}
	}
}

// skipBlank is the index of the first character at or after i that is neither white space nor part of a comment.
func skipBlank(s string, i int) int {
	for i < len(s) {
		if isSpace(s[i]) {
			i++
		} else if j := SkipComment(s, i); j > i {
			i = j
		} else {
			break
		}
	}
	return i
}

// wordRunEnd is the index past the run of name characters that starts at i.
func wordRunEnd(s string, i int) int {
	for i < len(s) && isWordByte(s[i]) {
		i++
	}
	return i
}

// nameEnd is the index past the object name that starts at i: parts that are words, [names] or "names", joined by dots.
func nameEnd(s string, i int) int {
	for i < len(s) {
		switch {
		case s[i] == '[':
			i = skipBracket(s, i)
		case s[i] == '"':
			i = quotedEnd(s, i)
		case isWordByte(s[i]):
			i = wordRunEnd(s, i)
		default:
			return i
		}
	}
	return i
}

// groupEnd is the index past the ) that closes the ( at s[i], skipping strings, [names], "names" and comments, or -1 where it is never closed.
func groupEnd(s string, i int) int {
	depth := 0
	for i < len(s) {
		if j := SkipComment(s, i); j > i {
			i = j
			continue
		}
		switch s[i] {
		case '\'':
			i = skipString(s, i)
			continue
		case '[':
			i = skipBracket(s, i)
			continue
		case '"':
			i = quotedEnd(s, i)
			continue
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return -1
}
