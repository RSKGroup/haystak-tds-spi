// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

type tempStoreKey struct{}

type tempTable struct {
	cols  []catalog.Column
	decls []string // the declared type of each column as written, "" where the statement's own reading of it is all there is
	next  []int64  // the value the next row takes in each identity column
	step  []int64  // the increment of each identity column
	rows  [][]any
}

// tempDef is the columns of a CREATE TABLE as written.
type tempDef struct {
	cols  []catalog.Column
	decls []string
	seed  []int64
	step  []int64
}

// tempStore holds #temp tables for the life of a batch; it rides in ctx so every statement shares it.
type tempStore struct {
	mu     sync.Mutex
	tables map[string]*tempTable
}

func withTempStore(ctx context.Context) context.Context {
	if tempStoreFrom(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, tempStoreKey{}, &tempStore{tables: map[string]*tempTable{}})
}

func tempStoreFrom(ctx context.Context) *tempStore {
	s, _ := ctx.Value(tempStoreKey{}).(*tempStore)
	return s
}

func isTempName(name string) bool { return strings.HasPrefix(strings.Trim(name, "[]\""), "#") }

func normTemp(name string) string { return strings.ToLower(strings.Trim(name, "[]\"")) }

func (s *tempStore) create(t *catalog.Table, def *tempDef) {
	s.mu.Lock()
	defer s.mu.Unlock()
	nt := &tempTable{cols: append([]catalog.Column(nil), t.Columns...)}
	if def != nil {
		nt.decls, nt.next, nt.step = def.decls, append([]int64(nil), def.seed...), def.step
	}
	s.tables[normTemp(t.Name)] = nt
}

func (s *tempStore) drop(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tables, normTemp(name))
}

func (s *tempStore) get(name string) (*tempTable, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tables[normTemp(name)]
	return t, ok
}

func (s *tempStore) insertRows(ctx context.Context, b tds.Backend, name string, cols []string, rows [][]any) (int64, error) {
	t, ok := s.get(name)
	if !ok {
		return 0, exec.InvalidObjectError(name)
	}
	built := make([][]any, len(rows))
	for i, row := range rows {
		built[i] = t.mapRow(cols, row)
		for k, omitted := range t.omitted(cols, len(row)) {
			if !omitted || t.cols[k].Default == "" || len(t.decls) != len(t.cols) {
				continue
			}
			v, err := t.defaultValue(ctx, b, k)
			if err != nil {
				return 0, err
			}
			built[i][k] = v
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tables[normTemp(name)]; !ok {
		return 0, exec.InvalidObjectError(name)
	}
	for i, row := range rows {
		for k, omitted := range t.omitted(cols, len(row)) {
			if omitted && t.cols[k].Identity && len(t.next) == len(t.cols) {
				built[i][k] = t.next[k]
				t.next[k] += t.step[k]
			}
		}
		t.rows = append(t.rows, built[i])
	}
	return int64(len(rows)), nil
}

// omitted marks the columns an insert gives no value: those it does not name, or the ones past the values of a row given in table order.
func (t *tempTable) omitted(cols []string, given int) []bool {
	out := make([]bool, len(t.cols))
	if len(cols) == 0 {
		for i := given; i < len(out); i++ {
			out[i] = true
		}
		return out
	}
	for i := range out {
		out[i] = true
	}
	for _, c := range cols {
		for i, col := range t.cols {
			if strings.EqualFold(col.Name, strings.Trim(c, "[]\"")) {
				out[i] = false
			}
		}
	}
	return out
}

// defaultValue is the value of the DEFAULT of column k, read as the column declares it.
func (t *tempTable) defaultValue(ctx context.Context, b tds.Backend, k int) (any, error) {
	q := "SELECT (" + t.cols[k].Default + ")"
	if len(t.decls) == len(t.cols) && t.decls[k] != "" {
		q = "SELECT CAST((" + t.cols[k].Default + ") AS " + t.decls[k] + ")"
	}
	rs, _, err := queryOne(ctx, b, q)
	if err != nil {
		return nil, err
	}
	_, data, err := materialize(rs)
	if err != nil || len(data) != 1 || len(data[0]) != 1 {
		return nil, err
	}
	return data[0][0], nil
}

// mapRow places a source row into the temp table's column order; positional when no column list is given.
func (t *tempTable) mapRow(cols []string, row []any) []any {
	out := make([]any, len(t.cols))
	if len(cols) == 0 {
		copy(out, row)
		return out
	}
	pos := map[string]int{}
	for i, c := range t.cols {
		pos[strings.ToLower(c.Name)] = i
	}
	for i, name := range cols {
		if i >= len(row) {
			break
		}
		if j, ok := pos[strings.ToLower(strings.Trim(name, "[]\""))]; ok {
			out[j] = row[i]
		}
	}
	return out
}

// execTempInsertSource handles `INSERT [INTO] #temp [(cols)] (EXEC|SELECT|VALUES) …`: it runs the source and
// appends the rows to the temp table. Returns handled=false for a non-temp insert or a source it cannot read.
func execTempInsertSource(ctx context.Context, b tds.Backend, sql string) (bool, int64, error) {
	s := tempStoreFrom(ctx)
	if s == nil {
		return false, 0, nil
	}
	rest := strings.TrimSpace(sql)
	if !hasWordPrefix(rest, "INSERT") {
		return false, 0, nil
	}
	rest = strings.TrimSpace(rest[len("INSERT"):])
	if hasWordPrefix(rest, "INTO") {
		rest = strings.TrimSpace(rest[len("INTO"):])
	}
	name, after := firstToken(rest)
	if !isTempName(name) {
		return false, 0, nil
	}
	after = strings.TrimSpace(after)
	var cols []string
	if strings.HasPrefix(after, "(") {
		if end := matchParen(after); end > 0 {
			cols = splitTopList(after[1:end])
			after = strings.TrimSpace(after[end+1:])
		}
	}
	if hasWordPrefix(after, "VALUES") {
		return execTempInsertValues(ctx, b, s, name, cols, strings.TrimSpace(after[len("VALUES"):]))
	}
	if hasWordPrefix(after, "DEFAULT") && hasWordPrefix(strings.TrimSpace(after[len("DEFAULT"):]), "VALUES") && len(cols) == 0 {
		n, err := s.insertRows(ctx, b, name, nil, [][]any{{}})
		return true, n, err
	}
	if !hasWordPrefix(after, "EXEC") && !hasWordPrefix(after, "EXECUTE") && !hasWordPrefix(after, "SELECT") {
		return false, 0, nil
	}
	if hasWordPrefix(after, "SELECT") {
		after = castSource(s, name, cols, after)
	}
	rs, _, err := queryOne(ctx, b, after)
	if err != nil {
		return true, 0, err
	}
	_, data, err := materialize(rs)
	if err != nil {
		return true, 0, err
	}
	n, err := s.insertRows(ctx, b, name, cols, data)
	return true, n, err
}

// castSource is the SELECT whose columns are read as the columns they go to declare; the SELECT itself where the table's types are not all known or the SELECT has an ORDER BY a derived table cannot hold.
func castSource(s *tempStore, name string, cols []string, sel string) string {
	t, ok := s.get(name)
	if !ok {
		return sel
	}
	target := t.targets(cols)
	if target == nil {
		return sel
	}
	q, err := tsql.Parse(sel)
	if err != nil || (len(q.OrderBy) > 0 && !q.LimitTop && q.Offset == 0) {
		return sel
	}
	names := make([]string, len(target))
	cells := make([]string, len(target))
	for j, at := range target {
		names[j] = "c" + strconv.Itoa(j)
		cells[j] = "src." + names[j]
		if d := t.decls[at]; d != "" {
			cells[j] = "CAST(" + cells[j] + " AS " + d + ")"
		}
	}
	return "SELECT " + strings.Join(cells, ", ") + " FROM (" + sel + ") AS src (" + strings.Join(names, ", ") + ")"
}

func hasWordPrefix(s, word string) bool {
	if len(s) < len(word) || !strings.EqualFold(s[:len(word)], word) {
		return false
	}
	return len(s) == len(word) || s[len(word)] == ' ' || s[len(word)] == '\t' || s[len(word)] == '\n' || s[len(word)] == '\r' || s[len(word)] == '('
}

func firstToken(s string) (string, string) {
	i := strings.IndexAny(s, " \t\r\n(")
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

func matchParen(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func splitTopList(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

func runTempQuery(ctx context.Context, b tds.Backend, s *tempStore, q *tds.Query) (tds.Rows, error) {
	t, ok := s.get(q.Table)
	if !ok {
		return nil, exec.InvalidObjectError(q.Table)
	}
	cols := append([]catalog.Column(nil), t.cols...)
	data := make([][]any, len(t.rows))
	for i, r := range t.rows {
		data[i] = append([]any(nil), r...)
	}
	cols, data = withRowPosColumn(ctx, q.Table, cols, data)
	return exec.ApplyWith(cols, data, q, subEnv(ctx, b, q, false))
}

// sessionTemp answers whether the temporary table a name gives is one of the session's.
func sessionTemp(ctx context.Context) func(string) bool {
	return func(name string) bool {
		s := tempStoreFrom(ctx)
		if s == nil {
			return false
		}
		_, ok := s.get(name)
		return ok
	}
}

// execTempInsertValues reads each value of a VALUES list as the column it goes to declares, as SQL Server converts it, and appends the rows; a list it cannot cut, or a value it cannot cast, is left to the write parser.
func execTempInsertValues(ctx context.Context, b tds.Backend, s *tempStore, name string, cols []string, list string) (bool, int64, error) {
	t, ok := s.get(name)
	if !ok {
		return false, 0, nil
	}
	rows, ok := batch.SplitValues(list)
	if !ok {
		return false, 0, nil
	}
	target := t.targets(cols)
	if target == nil {
		return false, 0, nil
	}
	selects := make([]string, len(rows))
	for i, row := range rows {
		if len(row) != len(target) {
			return false, 0, nil
		}
		cells := make([]string, len(row))
		for j, v := range row {
			if strings.EqualFold(v, "DEFAULT") {
				k := target[j]
				if t.cols[k].Identity {
					return false, 0, nil
				}
				if v = "NULL"; t.cols[k].Default != "" {
					v = t.cols[k].Default
				}
			}
			cells[j] = "(" + v + ")"
			if d := t.decls[target[j]]; d != "" {
				cells[j] = "CAST((" + v + ") AS " + d + ")"
			}
		}
		selects[i] = "SELECT " + strings.Join(cells, ", ")
	}
	rs, _, err := queryOne(ctx, b, strings.Join(selects, " UNION ALL "))
	if err != nil {
		return true, 0, err
	}
	_, data, err := materialize(rs)
	if err != nil {
		return true, 0, err
	}
	n, err := s.insertRows(ctx, b, name, cols, data)
	return true, n, err
}

// targets is the position in the table of each value of an insert: the columns named, else every column in order; nil for a name the table lacks or a table whose declared types are not all known.
func (t *tempTable) targets(cols []string) []int {
	if len(t.decls) != len(t.cols) {
		return nil
	}
	if len(cols) == 0 {
		out := make([]int, len(t.cols))
		for i := range out {
			out[i] = i
		}
		return out
	}
	var out []int
	for _, c := range cols {
		at := -1
		for i, col := range t.cols {
			if strings.EqualFold(col.Name, strings.Trim(c, "[]\"")) {
				at = i
			}
		}
		if at < 0 {
			return nil
		}
		out = append(out, at)
	}
	return out
}

// tempColumns reads the columns of a CREATE TABLE as written: each one's name, its declared type, whether it takes NULL, its IDENTITY and its DEFAULT; false for a definition it cannot read whole (a computed column, a type it does not know).
func tempColumns(sql string) (*tempDef, bool) {
	at := strings.Index(strings.ToUpper(sql), "TABLE")
	if at < 0 {
		return nil, false
	}
	_, after := firstToken(strings.TrimSpace(sql[at+len("TABLE"):]))
	after = strings.TrimSpace(after)
	if !strings.HasPrefix(after, "(") {
		return nil, false
	}
	end := batch.CloseParen(after, 0)
	if end < 0 {
		return nil, false
	}
	def := &tempDef{}
	for _, part := range batch.SplitTopCommas(after[1:end]) {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, false
		}
		var name, rest string
		if part[0] == '[' {
			e := strings.IndexByte(part, ']')
			if e < 0 {
				return nil, false
			}
			name, rest = part[1:e], part[e+1:]
		} else {
			name, rest = firstToken(part)
		}
		switch strings.ToUpper(name) {
		case "PRIMARY", "UNIQUE", "CONSTRAINT", "CHECK", "FOREIGN", "INDEX":
			continue
		}
		word, tail := firstToken(strings.TrimSpace(rest))
		decl := strings.Trim(word, "[]")
		tail = strings.TrimSpace(tail)
		if strings.HasPrefix(tail, "(") {
			e := batch.CloseParen(tail, 0)
			if e < 0 {
				return nil, false
			}
			decl += tail[:e+1]
			tail = tail[e+1:]
		}
		typ := systypes.FromDeclared(decl)
		if typ.Kind == types.Unknown || strings.EqualFold(decl, "AS") {
			return nil, false
		}
		if strings.Contains(decl, "(") && typ.Kind == types.Time {
			typ.ScaleDeclared = true
		}
		o := columnOptions(tail)
		typ.Nullable = o.nullable
		def.cols = append(def.cols, catalog.Column{Name: name, Type: typ, Default: o.def, Identity: o.identity})
		def.decls = append(def.decls, castable(decl))
		def.seed = append(def.seed, o.seed)
		def.step = append(def.step, o.step)
	}
	return def, len(def.cols) > 0
}

// columnOptions is what the text after a column's type says: NOT NULL, PRIMARY KEY, IDENTITY(seed, step) and DEFAULT.
type columnOption struct {
	nullable, identity bool
	seed, step         int64
	def                string
}

func columnOptions(tail string) columnOption {
	o := columnOption{nullable: true, seed: 1, step: 1}
	words := topWords(tail)
	for i := 0; i < len(words); i++ {
		w := strings.ToUpper(words[i])
		switch {
		case w == "NOT" && i+1 < len(words) && strings.EqualFold(words[i+1], "NULL"):
			o.nullable = false
			i++
		case w == "PRIMARY":
			o.nullable = false
		case strings.HasPrefix(w, "IDENTITY"):
			o.identity, o.nullable = true, false
			args := words[i][len("IDENTITY"):]
			if args == "" && i+1 < len(words) && strings.HasPrefix(words[i+1], "(") {
				i++
				args = words[i]
			}
			if strings.HasPrefix(args, "(") && strings.HasSuffix(args, ")") {
				if parts := splitTopList(args[1 : len(args)-1]); len(parts) == 2 {
					o.seed, _ = strconv.ParseInt(parts[0], 10, 64)
					o.step, _ = strconv.ParseInt(parts[1], 10, 64)
				}
			}
		case w == "DEFAULT" && i+1 < len(words):
			i++
			o.def = words[i]
		}
	}
	return o
}

// topWords cuts s at the white space outside parentheses, strings and [names].
func topWords(s string) []string {
	var out []string
	depth, start := 0, -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if start < 0 && c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			start = i
		}
		switch {
		case c == '\'':
			for i++; i < len(s) && s[i] != '\''; i++ {
			}
		case c == '[':
			for i++; i < len(s) && s[i] != ']'; i++ {
			}
		case c == '(':
			depth++
		case c == ')':
			depth--
		case (c == ' ' || c == '\t' || c == '\r' || c == '\n') && depth == 0 && start >= 0:
			out = append(out, s[start:i])
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// castable is a declared type as a CAST target, "" for one a value is not cast to: a char or binary type with no length is the length 1 it has in a declaration, not the 30 of a CAST.
func castable(decl string) string {
	switch strings.ToLower(declWord(decl)) {
	case "tinyint", "smallint", "int", "bigint", "bit", "decimal", "numeric", "money", "smallmoney", "float", "real",
		"date", "datetime", "datetime2", "smalldatetime", "time", "datetimeoffset", "uniqueidentifier":
		return decl
	case "char", "varchar", "nchar", "nvarchar", "binary", "varbinary":
		if !strings.Contains(decl, "(") {
			return decl + "(1)"
		}
		return decl
	}
	return ""
}

func declWord(decl string) string {
	if i := strings.IndexByte(decl, '('); i >= 0 {
		return strings.TrimSpace(decl[:i])
	}
	return strings.TrimSpace(decl)
}
