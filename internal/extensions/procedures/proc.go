// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package procedures implements stored procedures: CREATE/DROP PROCEDURE persist the parameter list
// plus the raw body, and EXEC substitutes arguments for parameters and runs it. Procedural control
// flow (DECLARE/IF/WHILE/…) lives one file per construct under control/.
package procedures

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// HandleDDL persists CREATE/ALTER/DROP PROCEDURE; handled is false for any other SQL.
func HandleDDL(ctx context.Context, store tds.RoutineStore, db, sql string) (bool, error) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	up := strings.ToUpper(s)
	switch {
	case routines.HasHead(up, "CREATE", "PROCEDURE"), routines.HasHead(up, "CREATE", "PROC"),
		routines.HasHead(up, "CREATE OR ALTER", "PROCEDURE"), routines.HasHead(up, "CREATE OR ALTER", "PROC"),
		routines.HasHead(up, "ALTER", "PROCEDURE"), routines.HasHead(up, "ALTER", "PROC"):
		return true, createProc(ctx, store, db, s)
	case routines.HasHead(up, "DROP", "PROCEDURE"), routines.HasHead(up, "DROP", "PROC"):
		return true, routines.Drop(ctx, store, db, routines.AfterDrop(s, "PROCEDURE", "PROC"))
	}
	return false, nil
}

// BindText is the text SQL Server binds when it reads a CREATE or ALTER PROCEDURE: the parameters declared, then the body; false for any other statement.
func BindText(sql string) (string, bool) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	up := strings.ToUpper(s)
	if !routines.HasHead(up, "CREATE", "PROCEDURE") && !routines.HasHead(up, "CREATE", "PROC") &&
		!routines.HasHead(up, "CREATE OR ALTER", "PROCEDURE") && !routines.HasHead(up, "CREATE OR ALTER", "PROC") &&
		!routines.HasHead(up, "ALTER", "PROCEDURE") && !routines.HasHead(up, "ALTER", "PROC") {
		return "", false
	}
	head, body, _ := routines.SplitAS(s)
	_, params := parseProcHead(withoutOptions(batch.StripComments(head)))
	var decl []string
	for _, p := range params {
		decl = append(decl, p.Name+" "+p.Type)
	}
	if len(decl) > 0 {
		body = "DECLARE " + strings.Join(decl, ", ") + ";\n" + body
	}
	return body, true
}

func createProc(ctx context.Context, store tds.RoutineStore, db, s string) error {
	head, body, ok := routines.SplitAS(s)
	if !ok {
		return fmt.Errorf("CREATE PROCEDURE: missing AS")
	}
	name, params := parseProcHead(withoutOptions(batch.StripComments(head)))
	if name == "" {
		return fmt.Errorf("CREATE PROCEDURE: missing name")
	}
	return store.PutRoutine(ctx, &tds.Routine{Database: db, Schema: "dbo", Name: name, Kind: tds.RoutineProc, Body: body, Params: params, Definition: routines.DefinitionText(ctx, s)})
}

// withoutOptions drops the `WITH RECOMPILE`, `WITH EXECUTE AS ...` options that follow a procedure's parameters.
func withoutOptions(head string) string {
	depth, quoted := 0, false
	for i := 0; i < len(head); i++ {
		switch c := head[i]; {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth == 0 && (c == 'w' || c == 'W') && i > 0 && unicode.IsSpace(rune(head[i-1])) && len(head) >= i+5 && strings.EqualFold(head[i:i+4], "WITH") && unicode.IsSpace(rune(head[i+4])):
			return strings.TrimSpace(head[:i])
		}
	}
	return head
}

// ExecProc runs a stored procedure: it substitutes the arguments for the parameters in the body and
// executes it, returning every result set the body sends. found is false when name isn't a stored procedure.
func ExecProc(ctx context.Context, store tds.RoutineStore, run routines.Runner, name string, args []routines.Arg) ([]tds.Rows, bool, error) {
	r, found, err := store.GetRoutine(ctx, run.CurrentDB(ctx), name)
	if err != nil || !found || r.Kind != tds.RoutineProc {
		return nil, false, err
	}
	rows, e := run.ExecAll(ctx, substituteParams(r, args))
	return rows, true, e
}

// parseProcHead splits a proc header ("CREATE [OR ALTER] PROC[EDURE] name @p type, …") into the name
// and parameters; the parameter list may optionally be wrapped in parentheses.
func parseProcHead(head string) (string, []tds.RoutineParam) {
	rest := head
	if i := routines.IndexFold(rest, "PROCEDURE"); i >= 0 {
		rest = rest[i+len("PROCEDURE"):]
	} else if i := routines.IndexFold(rest, "PROC"); i >= 0 {
		rest = rest[i+len("PROC"):]
	} else {
		return "", nil
	}
	rest = strings.TrimSpace(rest)
	name, after := splitName(rest)
	after = strings.TrimSpace(after)
	if strings.HasPrefix(after, "(") {
		after = strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(after, "(")), ")")
	}
	var params []tds.RoutineParam
	for _, part := range splitTopComma(after) {
		if p, ok := parseParam(part); ok {
			params = append(params, p)
		}
	}
	return routines.Unqualify(name), params
}

// parseParam reads one parameter of a proc header: "@name type[(n[, m])] [= default] [OUT[PUT]]".
func parseParam(part string) (tds.RoutineParam, bool) {
	part = strings.TrimSpace(part)
	if !strings.HasPrefix(part, "@") {
		return tds.RoutineParam{}, false
	}
	name, rest := part, ""
	if i := strings.IndexFunc(part, unicode.IsSpace); i >= 0 {
		name, rest = part[:i], strings.TrimSpace(part[i:])
	}
	words := strings.Fields(part)
	last := strings.ToUpper(words[len(words)-1])
	output := last == "OUT" || last == "OUTPUT"
	return tds.RoutineParam{Name: name, Type: paramType(rest), Output: output, Default: paramDefault(rest, output)}, true
}

// paramDefault is the text after the `=` that follows a parameter's type, without a trailing OUTPUT, "" when there is none.
func paramDefault(rest string, output bool) string {
	depth, quoted := 0, false
	for i := 0; i < len(rest); i++ {
		switch c := rest[i]; {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == '=' && depth == 0:
			def := strings.TrimSpace(rest[i+1:])
			if f := strings.Fields(def); output && len(f) > 1 {
				def = strings.TrimSpace(def[:len(def)-len(f[len(f)-1])])
			}
			return def
		}
	}
	return ""
}

// paramType is the type word of the text after a parameter's name, with the parenthesised sizes that follow it.
func paramType(s string) string {
	end := strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '(' || r == '=' })
	if end < 0 {
		return s
	}
	typ, tail := s[:end], strings.TrimLeftFunc(s[end:], unicode.IsSpace)
	if j := strings.IndexByte(tail, ')'); strings.HasPrefix(tail, "(") && j >= 0 {
		return typ + tail[:j+1]
	}
	return typ
}

// substituteParams replaces each @parameter in the body with its supplied value as a literal
// (unsupplied parameters become NULL).
func substituteParams(r *tds.Routine, args []routines.Arg) string {
	vals := map[string]string{}
	pos := 0
	for _, a := range args {
		if a.Name != "" {
			vals[strings.ToLower(a.Name)] = routines.LitSQL(a.Val)
			continue
		}
		if pos < len(r.Params) {
			vals[strings.ToLower(r.Params[pos].Name)] = routines.LitSQL(a.Val)
		}
		pos++
	}
	body := r.Body
	for _, p := range r.Params {
		v, ok := vals[strings.ToLower(p.Name)]
		if !ok {
			v = "NULL"
			if p.Default != "" {
				v = p.Default
			}
		}
		body = replaceParam(body, p.Name, v)
	}
	return body
}

// replaceParam substitutes every case-insensitive, word-bounded occurrence of @name in body with val.
func replaceParam(body, name, val string) string {
	var sb strings.Builder
	n := len(name)
	for i := 0; i < len(body); {
		if i+n <= len(body) && strings.EqualFold(body[i:i+n], name) && (i+n == len(body) || !isIdentChar(body[i+n])) {
			sb.WriteString(val)
			i += n
			continue
		}
		sb.WriteByte(body[i])
		i++
	}
	return sb.String()
}

func isIdentChar(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// splitName returns the first whitespace/paren/@-delimited token and the remainder.
func splitName(s string) (string, string) {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c == ' ' || c == '\t' || c == '(' || c == '@' {
			return s[:i], s[i:]
		}
	}
	return s, ""
}

// splitTopComma splits on commas at parenthesis-depth 0 and outside single-quoted strings.
func splitTopComma(s string) []string {
	var out []string
	var sb strings.Builder
	depth, inStr := 0, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'':
			inStr = !inStr
			sb.WriteByte(c)
		case inStr:
			sb.WriteByte(c)
		case c == '(':
			depth++
			sb.WriteByte(c)
		case c == ')':
			depth--
			sb.WriteByte(c)
		case c == ',' && depth == 0:
			out = append(out, sb.String())
			sb.Reset()
		default:
			sb.WriteByte(c)
		}
	}
	if strings.TrimSpace(sb.String()) != "" {
		out = append(out, sb.String())
	}
	return out
}
