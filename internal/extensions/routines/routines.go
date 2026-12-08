// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package routines is the shared base for stored database objects — the views and procedures
// packages build on it. It holds the engine seam (Runner) and the DDL-text helpers those packages
// use to parse CREATE/ALTER/DROP. It imports neither the engine nor the feature packages, so there
// is no cycle.
package routines

import (
	"context"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// Runner is the engine seam: feature packages parse SQL themselves but execute it through these.
type Runner interface {
	Exec(ctx context.Context, sql string) (tds.Rows, error)       // run a SQL batch (procedure bodies); the last result set
	ExecAll(ctx context.Context, sql string) ([]tds.Rows, error)  // run a SQL batch; every result set, in order
	RunQuery(ctx context.Context, q *tds.Query) (tds.Rows, error) // run a parsed query (view expansion)
	CurrentDB(ctx context.Context) string
}

// Message is an informational message of a statement (a PRINT, a RAISERROR of severity 10 or less): the client reads it between the result sets.
type Message struct {
	Number   int
	State    uint8
	Class    uint8
	Text     string
	Command  uint16 // the command the DONE that follows the message names
	SetError bool   // @@ERROR is 50000 after it
}

// The commands a DONE names a message by.
const (
	CmdRaiserror uint16 = 246
	CmdPrint     uint16 = 247
)

// Arg is one EXEC argument: a value, optionally named (@p = v).
type Arg struct {
	Name string
	Val  any
}

// HasHead reports whether the upper-cased SQL starts with the words of `verb object`, with white space or comments between them, and has more after.
func HasHead(up, verb, object string) bool {
	rest := up
	for _, words := range [2]string{verb, object} {
		for words != "" {
			var w string
			w, words, _ = strings.Cut(words, " ")
			rest = batch.TrimLeadingComments(rest)
			if !strings.HasPrefix(rest, w) {
				return false
			}
			if rest = rest[len(w):]; rest != "" && wordEnd(rest, 0) > 0 {
				return false
			}
		}
	}
	return strings.TrimSpace(rest) != ""
}

// AfterDrop returns the object name in a DROP statement (past the object keyword + optional IF EXISTS).
func AfterDrop(s string, objects ...string) string {
	rest := s
	for _, o := range objects {
		if i := IndexFold(rest, o); i >= 0 {
			rest = rest[i+len(o):]
			break
		}
	}
	rest = strings.TrimSpace(rest)
	if IndexFold(rest, "IF EXISTS") == 0 {
		rest = strings.TrimSpace(rest[len("IF EXISTS"):])
	}
	return Unqualify(rest)
}

// Drop removes a stored routine by name (no-op for an empty name).
func Drop(ctx context.Context, store tds.RoutineStore, db, name string) error {
	if name == "" {
		return nil
	}
	return store.DropRoutine(ctx, db, name)
}

// QualifyDB qualifies every unqualified real-table reference in q — its joins, union arms, and nested
// derived tables — with db, so a routine body resolves in the routine's database, not the session's.
func QualifyDB(q *tds.Query, db string) {
	if q == nil || db == "" {
		return
	}
	for a := q; a != nil; a = a.Union {
		if a.Table != "" && a.Database == "" && !isSystemSchema(a.Schema) {
			a.Database = db
		}
		for i := range a.Joins {
			if a.Joins[i].Table != "" && a.Joins[i].Database == "" && !isSystemSchema(a.Joins[i].Schema) {
				a.Joins[i].Database = db
			}
		}
		QualifyDB(a.FromSub, db)
	}
}

func isSystemSchema(s string) bool {
	return strings.EqualFold(s, "INFORMATION_SCHEMA") || strings.EqualFold(s, "sys")
}

// SplitAS splits a definition at its top-level ` AS ` separator (the one after the header), past comments, strings and `WITH EXECUTE AS`.
func SplitAS(s string) (head, body string, ok bool) {
	prev := ""
	for i := 0; i < len(s); {
		if j := batch.SkipComment(s, i); j > i {
			i = j
			continue
		}
		switch {
		case s[i] == '\'':
			for i++; i < len(s) && s[i] != '\''; i++ {
			}
			i++
		case s[i] == '[':
			for i++; i < len(s) && s[i] != ']'; i++ {
			}
			i++
		case isWS(s[i]):
			i++
		default:
			j := i
			for j < len(s) && !isWS(s[j]) && s[j] != '\'' && s[j] != '[' && batch.SkipComment(s, j) == j {
				j++
			}
			if j == i {
				j++
			}
			word := strings.ToUpper(s[i:j])
			if word == "AS" && prev != "EXECUTE" && prev != "EXEC" {
				return strings.TrimSpace(s[:i]), strings.TrimSpace(s[j:]), true
			}
			prev = word
			i = j
		}
	}
	return "", "", false
}

func isWS(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// Unqualify strips brackets/quotes and any db./schema. prefix, returning the bare first token.
func Unqualify(name string) string {
	name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(name), ";"))
	if i := strings.IndexAny(name, " \t\r\n"); i >= 0 {
		name = name[:i]
	}
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return strings.Trim(name, "[]\"`")
}

// IndexFold is strings.Index, case-insensitive.
func IndexFold(s, sub string) int { return strings.Index(strings.ToUpper(s), strings.ToUpper(sub)) }

// ReferencedNames pulls the object names following FROM/JOIN in a query body (best-effort tokenizer,
// deduped, order-preserving) — the basis for view dependency surfaces.
func ReferencedNames(body string) []string {
	tokens := strings.Fields(strings.NewReplacer(",", " ", "(", " ", ")", " ").Replace(body))
	var out []string
	seen := map[string]bool{}
	for i := 0; i+1 < len(tokens); i++ {
		switch strings.ToUpper(tokens[i]) {
		case "FROM", "JOIN":
			name := Unqualify(tokens[i+1])
			if name == "" || strings.EqualFold(name, "SELECT") {
				continue
			}
			if key := strings.ToLower(name); !seen[key] {
				seen[key] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// LitSQL renders a Go value as a T-SQL literal (for parameter substitution).
func LitSQL(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		if x {
			return "1"
		}
		return "0"
	}
	return "NULL"
}

type batchKey struct{}

type assignKey struct{}

// Assign is what an UPDATE that sets variables (SET @v = column) is given and gives back: the declared type of each variable, by lower-case name, and, after the statement, the value of each from the last row it visited.
type Assign struct {
	Types  map[string]string
	Values map[string]any
}

// WithAssign makes a statement run as one that may set the variables of a.
func WithAssign(ctx context.Context, a *Assign) context.Context {
	return context.WithValue(ctx, assignKey{}, a)
}

// AssignFrom is the variables the statement may set, or nil.
func AssignFrom(ctx context.Context) *Assign {
	a, _ := ctx.Value(assignKey{}).(*Assign)
	return a
}

// Type is the declared type of a variable the statement may set, "" for any other.
func (a *Assign) Type(name string) string {
	if a == nil {
		return ""
	}
	return a.Types[name]
}

// WithBatch carries the text of the batch being run, for the routine it creates to keep as written.
func WithBatch(ctx context.Context, sql string) context.Context {
	return context.WithValue(ctx, batchKey{}, sql)
}

// DefinitionText is what SQL Server keeps for the routine stmt creates: its batch as written, ALTER as CREATE, OR ALTER removed.
func DefinitionText(ctx context.Context, stmt string) string {
	text := stmt
	if b, ok := ctx.Value(batchKey{}).(string); ok {
		if lead := batch.TrimLeadingComments(b); strings.HasPrefix(lead, stmt) && onlyTrivia(lead[len(stmt):]) {
			text = b
		}
	}
	return createForm(text)
}

func onlyTrivia(s string) bool {
	for i := 0; i < len(s); {
		if c := s[i]; c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ';' {
			i++
		} else if j := batch.SkipComment(s, i); j > i {
			i = j
		} else {
			return false
		}
	}
	return true
}

func createForm(s string) string {
	i := skipTrivia(s, 0)
	j := wordEnd(s, i)
	switch {
	case strings.EqualFold(s[i:j], "ALTER"):
		return s[:i] + "CREATE" + s[j:]
	case strings.EqualFold(s[i:j], "CREATE"):
		k := skipTrivia(s, j)
		l := wordEnd(s, k)
		m := skipTrivia(s, l)
		n := wordEnd(s, m)
		if strings.EqualFold(s[k:l], "OR") && strings.EqualFold(s[m:n], "ALTER") {
			return s[:k] + s[l:m] + s[n:]
		}
	}
	return s
}

func skipTrivia(s string, i int) int {
	for i < len(s) {
		if c := s[i]; c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
		} else if j := batch.SkipComment(s, i); j > i {
			i = j
		} else {
			break
		}
	}
	return i
}

func wordEnd(s string, i int) int {
	for i < len(s) && (s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z' || s[i] >= '0' && s[i] <= '9' || s[i] == '_') {
		i++
	}
	return i
}

// InfoSchemaText is the first 4000 characters of a definition, all the INFORMATION_SCHEMA columns hold.
func InfoSchemaText(s string) string {
	n := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if n+w > 4000 {
			return s[:i]
		}
		n += w
	}
	return s
}

// ScriptDefinition is the CREATE text of r as written, else a runnable statement rebuilt from its Body.
func ScriptDefinition(r *tds.Routine) string {
	if r.Definition != "" {
		return r.Definition
	}
	var b strings.Builder
	switch r.Kind {
	case tds.RoutineProc:
		b.WriteString("CREATE PROCEDURE [" + r.Name + "]")
		writeParams(&b, r.Params)
		b.WriteString("\nAS\n")
	case tds.RoutineFunc:
		b.WriteString("CREATE FUNCTION [" + r.Name + "] (")
		writeParams(&b, r.Params)
		b.WriteString(")\n")
	case tds.RoutineTrigger:
		b.WriteString("CREATE TRIGGER [" + r.Name + "]\n")
	default:
		b.WriteString("CREATE VIEW [" + r.Name + "]\nAS\n")
	}
	b.WriteString(r.Body)
	return b.String()
}

func writeParams(b *strings.Builder, params []tds.RoutineParam) {
	for i, p := range params {
		if i == 0 {
			b.WriteString(" ")
		} else {
			b.WriteString(", ")
		}
		b.WriteString(p.Name + " " + p.Type)
		if p.Output {
			b.WriteString(" OUTPUT")
		}
	}
}
