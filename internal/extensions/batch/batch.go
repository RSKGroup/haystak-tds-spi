// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package batch resolves T-SQL batch variables — DECLARE/SET @var — before the core engine parses a
// statement. It binds each initialized variable and substitutes @name with its literal in the remaining
// statements, then drops the DECLARE/SET lines. Substitution is string-literal aware (@x inside '…' or
// [bracketed] names is never touched), so the core lexer/parser never sees a `@` and stays frozen.
package batch

import (
	"fmt"
	"strings"
)

// Resolve returns the runnable SQL with DECLARE/SET variables bound, substituted, and removed. A batch
// with no `@` is returned unchanged.
func Resolve(sql string) (string, error) { return resolve(sql, false) }

// RowCountMark is the statement ResolveMarked leaves where a DECLARE with a value or a SET of a variable stood: SQL Server sets @@ROWCOUNT to 1 and @@ERROR to 0 there.
const RowCountMark = "SET @@ROWCOUNT_ONE"

// ResolveMarked is Resolve with a RowCountMark in the place of each DECLARE with a value and each SET of a variable.
func ResolveMarked(sql string) (string, error) { return resolve(sql, true) }

func resolve(sql string, mark bool) (string, error) {
	if !strings.ContainsRune(sql, '@') {
		return sql, nil
	}
	vars, types := map[string]string{}, map[string]string{}
	var out []string
	for _, st := range Split(sql) {
		t := strings.TrimSpace(st)
		if t == "" {
			continue
		}
		if RoutineHead(t) { // a procedure's text is its own: no variable of the batch reaches it
			out = append(out, t)
			continue
		}
		switch strings.ToUpper(firstWord(t)) {
		case "DECLARE":
			tables, valued, err := bindDeclare(stripComments(t), vars, types)
			if err != nil {
				return "", err
			}
			out = append(out, tables...)
			if mark && valued {
				out = append(out, RowCountMark)
			}
		case "SET":
			done, err := bindSet(stripComments(t), vars, types)
			if err != nil {
				return "", err
			}
			if !done { // SET NOCOUNT ON etc. — not a variable assignment, keep it
				out = append(out, Substitute(t, vars))
			} else if mark {
				out = append(out, RowCountMark)
			}
		default:
			out = append(out, Substitute(t, vars))
		}
	}
	// The newline before ';' keeps a statement's trailing -- comment from swallowing the separator.
	return strings.Join(out, "\n;\n"), nil
}

// Split cuts sql into statements: at each ';' outside strings, [names] and comments, and where T-SQL ends one without it. A CREATE or ALTER PROCEDURE runs to the end of the batch, as it does in SQL Server.
func Split(sql string) []string {
	var stmts []string
	start := 0
	add := func(s string) { stmts = append(stmts, cutStatements(s)...) }
	for i := 0; i < len(sql); {
		if i == start && RoutineHead(sql[start:]) {
			add(sql[start:])
			return stmts
		}
		if j := SkipComment(sql, i); j > i {
			i = j
			continue
		}
		switch sql[i] {
		case '\'':
			i = skipString(sql, i)
		case '[':
			i = skipBracket(sql, i)
		case ';':
			add(sql[start:i])
			i++
			start = i
		default:
			i++
		}
	}
	add(sql[start:])
	return stmts
}

// SkipComment returns the index past a -- or (nesting, as in T-SQL) /* */ comment starting at i, else i.
func SkipComment(s string, i int) int {
	if i+1 >= len(s) {
		return i
	}
	switch {
	case s[i] == '-' && s[i+1] == '-':
		for i < len(s) && s[i] != '\n' {
			i++
		}
		return i
	case s[i] == '/' && s[i+1] == '*':
		depth := 0
		for i < len(s) {
			switch {
			case i+1 < len(s) && s[i] == '/' && s[i+1] == '*':
				depth++
				i += 2
			case i+1 < len(s) && s[i] == '*' && s[i+1] == '/':
				depth--
				i += 2
				if depth == 0 {
					return i
				}
			default:
				i++
			}
		}
		return i
	}
	return i
}

// TrimLeadingComments drops the whitespace and comments in front of a statement's first token.
func TrimLeadingComments(s string) string {
	i := 0
	for i < len(s) {
		if isSpace(s[i]) {
			i++
			continue
		}
		j := SkipComment(s, i)
		if j == i {
			break
		}
		i = j
	}
	return strings.TrimSpace(s[i:])
}

// StripComments blanks every comment outside a string or [name].
func StripComments(s string) string { return stripComments(s) }

// stripComments blanks every comment outside a string or [name], for reading DECLARE and SET.
func stripComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if j := SkipComment(s, i); j > i {
			b.WriteByte(' ')
			i = j
			continue
		}
		j := i + 1
		switch s[i] {
		case '\'':
			j = skipString(s, i)
		case '[':
			j = skipBracket(s, i)
		}
		b.WriteString(s[i:j])
		i = j
	}
	return strings.TrimSpace(b.String())
}

// VarOpen and VarClose are the comments Substitute writes round a value in an ORDER BY list; the lexer marks the tokens between them as a variable's.
const (
	VarOpen  = "/*{*/"
	VarClose = "/*}*/"
)

// Substitute replaces every @name with its bound value, skipping string and [bracket] literals; a value in an ORDER BY list is written between VarOpen and VarClose.
func Substitute(s string, vars map[string]string) string {
	if len(vars) == 0 {
		return s
	}
	var b strings.Builder
	prev := ""
	depth := 0
	var lists []int // paren depths of the open ORDER BY lists, outermost first
	for i := 0; i < len(s); {
		if j := SkipComment(s, i); j > i {
			b.WriteString(s[i:j])
			i = j
			continue
		}
		switch {
		case s[i] == '\'':
			j := skipString(s, i)
			b.WriteString(s[i:j])
			i, prev = j, ""
		case s[i] == '[':
			j := skipBracket(s, i)
			b.WriteString(s[i:j])
			i, prev = j, ""
		case s[i] == '@':
			j := i + 1
			for j < len(s) && isNamePart(s[j]) {
				j++
			}
			switch v, ok := vars[strings.ToLower(s[i+1:j])]; {
			case !ok:
				b.WriteString(s[i:j]) // unknown @var — leave untouched
			case namesArgument(s, i, j):
				b.WriteString(s[i:j])
			case len(lists) > 0:
				b.WriteString(VarOpen + v + VarClose)
			default:
				b.WriteString(v)
			}
			i, prev = j, ""
		case s[i] == '_' || isLetter(s[i]):
			j := i + 1
			for j < len(s) && isNamePart(s[j]) {
				j++
			}
			word := strings.ToLower(s[i:j])
			switch {
			case word == "by" && prev == "order":
				if len(lists) == 0 || lists[len(lists)-1] != depth {
					lists = append(lists, depth)
				}
			case len(lists) > 0 && depth == lists[len(lists)-1] && (word == "offset" || word == "fetch" || word == "for" || word == "option"):
				lists = lists[:len(lists)-1]
			}
			b.WriteString(s[i:j])
			i, prev = j, word
		default:
			switch s[i] {
			case '(':
				depth++
			case ')':
				depth--
				for len(lists) > 0 && lists[len(lists)-1] > depth {
					lists = lists[:len(lists)-1]
				}
			case ';':
				lists = lists[:0]
			}
			b.WriteByte(s[i])
			if !isSpace(s[i]) {
				prev = ""
			}
			i++
		}
	}
	return b.String()
}

// namesArgument says whether the @name at s[i:j] is the name of an argument of an EXEC (@name = value, after a comma or after the procedure's name), which names a parameter of the procedure and is no variable to read.
func namesArgument(s string, i, j int) bool {
	k := j
	for k < len(s) && isSpace(s[k]) {
		k++
	}
	if k >= len(s) || s[k] != '=' {
		return false
	}
	m := i - 1
	for m >= 0 && isSpace(s[m]) {
		m--
	}
	if m >= 0 && s[m] == ',' {
		return true
	}
	end := m + 1
	for m >= 0 && (isNamePart(s[m]) || s[m] == '.' || s[m] == '[' || s[m] == ']') {
		m--
	}
	if m+1 == end {
		return false
	}
	for m >= 0 && isSpace(s[m]) {
		m--
	}
	word := wordEndingAt(s, m)
	return strings.EqualFold(word, "exec") || strings.EqualFold(word, "execute")
}

// wordEndingAt is the run of letters of s that ends at s[m].
func wordEndingAt(s string, m int) string {
	e := m + 1
	for m >= 0 && isLetter(s[m]) {
		m--
	}
	return s[m+1 : e]
}

// bindDeclare parses `DECLARE @a <type> [= <lit>] [, @b …]` and records each initialized variable.
func bindDeclare(stmt string, vars, types map[string]string) (tables []string, valued bool, err error) {
	for _, part := range splitTopCommas(strings.TrimSpace(stmt[len("DECLARE"):])) {
		p := strings.TrimSpace(part)
		name, rest, ok := varName(p)
		if !ok {
			return nil, false, fmt.Errorf("batch: DECLARE expects @name, got %q", p)
		}
		if cols, isTable := TableColumns(rest); isTable { // a table variable is a temporary table the batch names by its variable
			vars[name] = TableName(name)
			tables = append(tables, "CREATE TABLE "+vars[name]+" "+cols)
			continue
		}
		typ := rest
		if eq := topIndex(rest, '='); eq >= 0 { // `<type> = <value>` — bind to the value; no '=' ⇒ NULL, unbound
			valued = true
			typ = rest[:eq]
			vars[name] = fitDeclared(strings.TrimSpace(Substitute(rest[eq+1:], vars)), typ)
		} else if v := fitDeclared("NULL", typ); v != "NULL" {
			vars[name] = v // a variable with no value is the NULL of its type
		}
		types[name] = strings.TrimSpace(typ)
	}
	return tables, valued, nil
}

// bindSet handles `SET @v = <value>`; ok is false for a non-variable SET (e.g. SET NOCOUNT ON).
func bindSet(stmt string, vars, types map[string]string) (bool, error) {
	name, rest, ok := varName(strings.TrimSpace(stmt[len("SET"):]))
	if !ok {
		return false, nil
	}
	eq := topIndex(rest, '=')
	if eq < 0 {
		return false, fmt.Errorf("batch: SET @%s expects '='", name)
	}
	if _, declared := types[name]; !declared {
		return false, undeclared(name)
	}
	value := strings.TrimSpace(Substitute(rest[eq+1:], vars))
	if op := compoundOp(rest, eq); op != "" { // SET @v += e is SET @v = @v + (e); the NULL of a variable that has no value stays NULL
		cur, bound := vars[name]
		if !bound {
			cur = "NULL"
		}
		value = "(" + cur + ") " + op + " (" + value + ")"
	}
	vars[name] = fitDeclared(value, types[name])
	return true, nil
}

// compoundOp is the operator of a compound assignment (+= -= *= /= %= &= |= ^=) whose '=' stands at rest[eq]; "" for a plain '='.
func compoundOp(rest string, eq int) string {
	if eq > 0 && strings.IndexByte("+-*/%&|^", rest[eq-1]) >= 0 {
		return rest[eq-1 : eq]
	}
	return ""
}

// varName reads a leading @name, returning the lower-cased name and the remainder after it.
func varName(s string) (name, rest string, ok bool) {
	if len(s) == 0 || s[0] != '@' {
		return "", s, false
	}
	k := 1
	for k < len(s) && isNamePart(s[k]) {
		k++
	}
	return strings.ToLower(s[1:k]), s[k:], true
}

// splitTopCommas splits on commas at paren-depth 0, outside strings/brackets (so decimal(10,2) is intact).
func splitTopCommas(s string) []string {
	var parts []string
	start, depth := 0, 0
	for i := 0; i < len(s); {
		switch s[i] {
		case '\'':
			i = skipString(s, i)
		case '[':
			i = skipBracket(s, i)
		case '(':
			depth++
			i++
		case ')':
			if depth > 0 {
				depth--
			}
			i++
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
			i++
		default:
			i++
		}
	}
	return append(parts, s[start:])
}

// topIndex finds the first ch at paren-depth 0, outside strings/brackets; -1 if none.
func topIndex(s string, ch byte) int {
	depth := 0
	for i := 0; i < len(s); {
		switch s[i] {
		case '\'':
			i = skipString(s, i)
		case '[':
			i = skipBracket(s, i)
		case '(':
			depth++
			i++
		case ')':
			if depth > 0 {
				depth--
			}
			i++
		case ch:
			if depth == 0 {
				return i
			}
			i++
		default:
			i++
		}
	}
	return -1
}

func skipString(s string, i int) int {
	for i++; i < len(s); i++ {
		if s[i] == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			return i + 1
		}
	}
	return i
}

func skipBracket(s string, i int) int {
	for i++; i < len(s); i++ {
		if s[i] == ']' {
			return i + 1
		}
	}
	return i
}

func firstWord(s string) string {
	s = strings.TrimSpace(s)
	j := 0
	for j < len(s) && !isSpace(s[j]) {
		j++
	}
	return s[:j]
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isSpace(c byte) bool  { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
func isNamePart(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// undeclared is Msg 137 for a variable no DECLARE of the batch made.
func undeclared(name string) error {
	return &variableError{`Must declare the scalar variable "@` + name + `".`}
}

type variableError struct{ msg string }

func (e *variableError) Error() string  { return e.msg }
func (e *variableError) SQLNumber() int { return 137 }
