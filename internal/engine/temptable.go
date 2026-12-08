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
	name  string // as the CREATE wrote it, without brackets
	id    int64  // the number of the table in its store; the 12 digits Msg 2628 ends the table's name with
	cols  []catalog.Column
	decls []string // the declared type of each column as written, "" where the statement's own reading of it is all there is
	next  []int64  // the value the next row takes in each identity column
	step  []int64  // the increment of each identity column
	seed  []int64  // the value the first row of each identity column takes, which TRUNCATE TABLE goes back to
	// computed is the expression of each computed column, "" for the others; nil for a table with none.
	computed []string
	rows     [][]any
	// keys, checks and exact are the table's unique keys, its CHECK constraints and the columns that compare text by case; order is the order the keys are tried in, seen the key of every row for each of them (nil until a rule needs it).
	keys       []tempKey
	checks     []tempCheck
	exact      []bool
	order      []int
	keyNames   []string
	checkNames []string
	seen       []map[string]struct{}
	// indexes are the plain indexes CREATE INDEX made, defNames the name of each column's DEFAULT constraint ("" for none), seq the count of names drawn for constraints made without one.
	indexes  []tempIndex
	defNames []string
	seq      int
}

// tempDef is the columns of a CREATE TABLE as written.
type tempDef struct {
	cols     []catalog.Column
	decls    []string
	seed     []int64
	origin   []int64 // the seed of each column when it is not the next value, for a table SELECT INTO numbered
	step     []int64
	computed []string
	keys     []tempKey
	checks   []tempCheck
	exact    []bool
	nullSaid []bool
	defNames []string
	written  []string // each column's type as the statement wrote it, "" for a computed column
	named    []nameAt // the names of its constraints and indexes, in the order written
	bad      []error  // Msg 8166 and 8168 for the names, which SQL Server lists before any other error
	lead     []error  // Msg 8147 for each IDENTITY column that says NULL, listed before the names
	shape    []columnAt
	err      error
}

// tempStore holds the #temp tables of one scope: the root is the session's, and the text of an EXEC or a procedure call gets a child that sees its parents and is let go when the call returns; it rides in ctx so every statement shares it.
type tempStore struct {
	mu     sync.Mutex
	tables map[string]*tempTable
	parent *tempStore
	made   int64        // the table numbers, counted in the root
	glob   *TempGlobals // the ## tables the session sees, set in its root
}

func newTempStore(parent *tempStore) *tempStore {
	return &tempStore{tables: map[string]*tempTable{}, parent: parent}
}

func withTempStore(ctx context.Context) context.Context {
	if tempStoreFrom(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, tempStoreKey{}, newTempStore(nil))
}

// withScope is ctx for the text of an EXEC, sp_executesql or a procedure: its own #temp tables, the caller's in sight.
func withScope(ctx context.Context) context.Context {
	p := tempStoreFrom(ctx)
	if p == nil {
		return ctx
	}
	return context.WithValue(ctx, tempStoreKey{}, newTempStore(p))
}

func tempStoreFrom(ctx context.Context) *tempStore {
	s, _ := ctx.Value(tempStoreKey{}).(*tempStore)
	return s
}

func isTempName(name string) bool { return strings.HasPrefix(strings.Trim(name, "[]\""), "#") }

func normTemp(name string) string { return strings.ToLower(strings.Trim(name, "[]\"")) }

func (s *tempStore) root() *tempStore {
	for s.parent != nil {
		s = s.parent
	}
	return s
}

// home is the scope a table of this name is made in: the root for a global (##) table, which outlives the call that made it, the store itself otherwise.
func (s *tempStore) home(name string) *tempStore {
	if key := normTemp(name); isGlobalTemp(key) {
		return s.globals().enter(s.root(), key)
	}
	return s
}

// owner is the nearest scope that holds the table, nil where none does; the text of an EXEC names no table variable of its caller, as nothing there declares it.
func (s *tempStore) owner(name string) *tempStore {
	key := normTemp(name)
	if isGlobalTemp(key) {
		h := s.home(name)
		h.mu.Lock()
		_, ok := h.tables[key]
		h.mu.Unlock()
		if ok {
			return h
		}
		return nil
	}
	for o := s; o != nil; o = o.parent {
		o.mu.Lock()
		_, ok := o.tables[key]
		o.mu.Unlock()
		if ok {
			return o
		}
	}
	return nil
}

// exists is whether a CREATE of this name would find one already: in its own scope, as a table of a caller's of the same name is shadowed.
func (s *tempStore) exists(name string) bool {
	h := s.home(name)
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.tables[normTemp(name)]
	return ok
}

func (s *tempStore) number() int64 {
	r := s.root()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.made++
	return r.made
}

func (s *tempStore) create(t *catalog.Table, def *tempDef) {
	id := s.number()
	nt := &tempTable{name: strings.Trim(t.Name, "[]\""), id: id, cols: append([]catalog.Column(nil), t.Columns...)}
	if def != nil {
		nt.decls, nt.next, nt.step = def.decls, append([]int64(nil), def.seed...), def.step
		nt.seed = append([]int64(nil), def.seed...)
		if def.origin != nil {
			nt.seed = append([]int64(nil), def.origin...)
		}
		nt.computed = def.computed
		nt.keys, nt.checks, nt.exact = def.keys, def.checks, def.exact
		for ki := range nt.keys {
			nt.keys[ki].ord = -ki
		}
		nt.order = keyOrder(nt.keys)
		nt.defNames = def.defNames
		nt.nameConstraints()
	}
	h := s.home(t.Name)
	if key := normTemp(t.Name); isGlobalTemp(key) {
		s.globals().made(s.root(), key)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tables[normTemp(t.Name)] = nt
}

func dup[T any](s []T) []T {
	if s == nil {
		return nil
	}
	return append([]T(nil), s...)
}

// clone is a copy of the table that a statement can change and the store take only if the statement succeeds; the rows are shared until a statement changes one.
func (t *tempTable) clone() *tempTable {
	nt := *t
	nt.cols, nt.decls, nt.next, nt.step = dup(t.cols), dup(t.decls), dup(t.next), dup(t.step)
	nt.seed = dup(t.seed)
	nt.computed, nt.rows, nt.keys, nt.checks = dup(t.computed), dup(t.rows), dup(t.keys), dup(t.checks)
	nt.exact, nt.order, nt.keyNames, nt.checkNames = dup(t.exact), dup(t.order), dup(t.keyNames), dup(t.checkNames)
	nt.indexes, nt.defNames = dup(t.indexes), dup(t.defNames)
	nt.seen = nil
	return &nt
}

// objectNamed is whether a constraint of the name stands on a temporary table the statement can see, the ## tables of the server included: the constraints of all of them share the names of the database's objects.
func (s *tempStore) objectNamed(name string) bool {
	for o := s; o != nil; o = o.parent {
		if o.holdsConstraint(name) {
			return true
		}
	}
	if g := s.root().glob; g != nil && g.store.holdsConstraint(name) {
		return true
	}
	return false
}

// holdsConstraint is whether a table of this scope alone has a constraint of the name.
func (s *tempStore) holdsConstraint(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tables {
		for ki, k := range t.keys {
			if k.kind != 'I' && strings.EqualFold(t.keyNames[ki], name) {
				return true
			}
		}
		for _, n := range append(append([]string(nil), t.checkNames...), t.defNames...) {
			if n != "" && strings.EqualFold(n, name) {
				return true
			}
		}
	}
	return false
}

// replace puts the changed copy of a table in the place of the table.
func (s *tempStore) replace(t, nt *tempTable) {
	r := s.root()
	r.mu.Lock()
	defer r.mu.Unlock()
	*t = *nt
}

// drop removes the nearest table of the name and reports whether there was one.
func (s *tempStore) drop(name string) bool {
	o := s.owner(name)
	if o == nil {
		return false
	}
	key := normTemp(name)
	o.mu.Lock()
	delete(o.tables, key)
	o.mu.Unlock()
	if isGlobalTemp(key) {
		s.globals().forget(key)
	}
	return true
}

func (s *tempStore) get(name string) (*tempTable, bool) {
	o := s.owner(name)
	if o == nil {
		return nil, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	t, ok := o.tables[normTemp(name)]
	return t, ok
}

// forgetVariables drops the table variables a finished batch left.
func (s *tempStore) forgetVariables() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.tables {
		if strings.HasPrefix(k, "#@") {
			delete(s.tables, k)
		}
	}
}

func (s *tempStore) insertRows(ctx context.Context, b tds.Backend, name string, cols []string, rows [][]any) (int64, error) {
	return s.insertRowsOut(ctx, b, name, cols, rows, nil)
}

// insertRowsOut is insertRows for a statement with an OUTPUT clause: once the rows are checked and before one is stored, the rows as they are stored are given to the clause, and a failure of the clause stores none.
func (s *tempStore) insertRowsOut(ctx context.Context, b tds.Backend, name string, cols []string, rows [][]any, out *outputSpec) (int64, error) {
	t, ok := s.get(name)
	if !ok {
		return 0, exec.InvalidObjectError(name)
	}
	if err := t.computedRefused(cols); err != nil {
		return 0, err
	}
	if out != nil {
		if err := out.bind(s, t); err != nil {
			return 0, err
		}
	}
	built := make([][]any, len(rows))
	for i, row := range rows {
		built[i] = t.mapRow(cols, row)
		if !ansiWarnOffOf(ctx) {
			if err := t.checkRow(built[i]); err != nil {
				return 0, err
			}
		}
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
	if _, ok := s.get(name); !ok {
		return 0, exec.InvalidObjectError(name)
	}
	r := s.root()
	r.mu.Lock()
	for i, row := range rows {
		for k, omitted := range t.omitted(cols, len(row)) {
			if omitted && t.cols[k].Identity && len(t.next) == len(t.cols) {
				built[i][k] = t.next[k]
				t.next[k] += t.step[k]
			}
		}
	}
	r.mu.Unlock()
	adds, err := t.enforceInsert(ctx, b, built)
	if err != nil {
		return 0, err
	}
	if out != nil {
		if out.rows, err = out.emit(ctx, b, s, t, nil, built, nil, nil); err != nil {
			return 0, err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t.rows = append(t.rows, built...)
	t.takeKeys(adds)
	return int64(len(rows)), nil
}

// omitted marks the columns an insert gives no value: those it does not name, or the ones past the values of a row given in table order.
func (t *tempTable) omitted(cols []string, given int) []bool {
	out := make([]bool, len(t.cols))
	if len(cols) == 0 {
		for i, k := range t.insertable() {
			out[k] = i >= given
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
		for i, k := range t.insertable() {
			if i < len(row) {
				out[k] = row[i]
			}
		}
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
func execTempInsertSource(ctx context.Context, b tds.Backend, sql string) (bool, int64, tds.Rows, error) {
	handled, n, out, err := execTempInsert(ctx, b, sql)
	return handled, n, out.result(), err
}

func execTempInsert(ctx context.Context, b tds.Backend, sql string) (bool, int64, *outputSpec, error) {
	s := tempStoreFrom(ctx)
	if s == nil {
		return false, 0, nil, nil
	}
	rest := strings.TrimSpace(batch.StripComments(sql))
	if !hasWordPrefix(rest, "INSERT") {
		return false, 0, nil, nil
	}
	rest = strings.TrimSpace(rest[len("INSERT"):])
	if hasWordPrefix(rest, "INTO") {
		rest = strings.TrimSpace(rest[len("INTO"):])
	}
	name, after := firstToken(rest)
	if !isTempName(name) {
		return false, 0, nil, nil
	}
	after = strings.TrimSpace(after)
	var hints []targetHint
	if hasWordPrefix(after, "WITH") {
		var err error
		if hints, after, err = refuseWith(after, strings.HasPrefix(normTemp(name), "#@"), 'I'); err != nil {
			return true, 0, nil, err
		}
	}
	var cols []string
	if strings.HasPrefix(after, "(") {
		if end := matchParen(after); end > 0 {
			cols = splitTopList(after[1:end])
			after = strings.TrimSpace(after[end+1:])
			for i, c := range cols {
				cols[i] = listedName(c)
			}
		}
	}
	if hasWordPrefix(after, "WITH") {
		return true, 0, nil, variableWith(false) // a second list, or one after the column list
	}
	if t, known := s.get(name); len(hints) > 0 {
		if !known {
			return true, 0, nil, withState(208, "Invalid object name '"+strings.Trim(name, "[]\"")+"'.", 0)
		}
		if err := t.hintsRefusal(hints, name, cols); err != nil {
			return true, 0, nil, err
		}
	}
	var out *outputSpec
	if hasWordPrefix(after, "OUTPUT") {
		var ok bool
		if out, after, ok = splitInsertOutput(after); !ok {
			return false, 0, nil, nil
		}
	}
	handled, n, err := execTempInsertTail(ctx, b, s, name, cols, after, out)
	return handled, n, out, err
}

// splitInsertOutput cuts the OUTPUT clause of an INSERT from the source that follows it; false where the clause has no source after it.
func splitInsertOutput(after string) (*outputSpec, string, bool) {
	toks := lexDDL(after)
	o := &outputSpec{new: true}
	depth, into := 0, -1
	for i := 1; i < len(toks); i++ {
		tk := toks[i]
		switch {
		case tk.kind == 'p' && tk.text == "(":
			depth++
		case tk.kind == 'p' && tk.text == ")":
			depth--
		case tk.kind == 'w' && depth == 0:
			switch strings.ToUpper(tk.text) {
			case "INTO":
				if into < 0 {
					into = i
				}
			case "VALUES", "SELECT", "EXEC", "EXECUTE", "DEFAULT":
				items := after[toks[0].end:tk.at]
				if into >= 0 {
					items, o.into = after[toks[0].end:toks[into].at], strings.TrimSpace(after[toks[into].end:tk.at])
					if o.into == "" {
						return nil, "", false
					}
				}
				if o.items = strings.TrimSpace(items); o.items == "" {
					return nil, "", false
				}
				return o, after[tk.at:], true
			}
		}
	}
	return nil, "", false
}

func (o *outputSpec) result() tds.Rows {
	if o == nil {
		return nil
	}
	return o.rows
}

// execTempInsertTail is the insert of the source that follows the target and the column list of an INSERT, with the OUTPUT clause read from before it.
func execTempInsertTail(ctx context.Context, b tds.Backend, s *tempStore, name string, cols []string, after string, out *outputSpec) (bool, int64, error) {
	t, known := s.get(name)
	if known && (hasWordPrefix(after, "EXEC") || hasWordPrefix(after, "EXECUTE")) {
		if err := t.listErrors(cols); err != nil {
			return true, 0, err
		}
		if out != nil {
			return true, 0, &numberedError{483, "The OUTPUT clause cannot be used in an INSERT...EXEC statement."}
		}
	}
	if hasWordPrefix(after, "VALUES") {
		return execTempInsertValues(ctx, b, s, name, cols, strings.TrimSpace(after[len("VALUES"):]), out)
	}
	if hasWordPrefix(after, "DEFAULT") && hasWordPrefix(strings.TrimSpace(after[len("DEFAULT"):]), "VALUES") {
		if known {
			if errs := t.unknownNames(cols); len(errs) > 0 {
				return true, 0, exec.ErrorList(errs)
			}
		}
		n, err := s.insertRowsOut(ctx, b, name, nil, [][]any{{}}, out)
		return true, n, err
	}
	if !hasWordPrefix(after, "EXEC") && !hasWordPrefix(after, "EXECUTE") && !hasWordPrefix(after, "SELECT") {
		return false, 0, nil
	}
	kind := fromExec
	if hasWordPrefix(after, "SELECT") {
		kind = fromSelect
	}
	source, use := after, cols
	var raw []int
	var rs tds.Rows
	var err error
	for {
		if kind == fromSelect {
			source, raw = castSource(ctx, s, name, use, after)
		}
		rs, _, err = queryOne(ctx, b, source)
		if known && len(use) == 0 && t.identityColumn() >= 0 && exec.NameErrorNumber(err) == 8159 {
			use = t.withoutIdentity() // one value too few for the table in order, so the identity column is left out
			continue
		}
		break
	}
	if err != nil {
		if known {
			err = t.sourceTypesFirst(ctx, b, err, use, after)
			err = sourceWidthError(err, len(cols) > 0)
		}
		return true, 0, err
	}
	if err := t.refuseColumns(raw, rs.Columns()[len(rs.Columns())-len(raw):]); err != nil { // raw is empty unless the table is known
		return true, 0, err
	}
	got, data, err := materialize(rs)
	if err != nil {
		return true, 0, err
	}
	if known {
		if use, err = t.shape(cols, len(got)-len(raw), kind); err != nil {
			return true, 0, err
		}
		if kind == fromSelect {
			if err := t.listErrors(cols); err != nil {
				return true, 0, err
			}
		}
		if source == after {
			if err := t.refuseColumns(t.targets(use), got); err != nil {
				return true, 0, err
			}
		}
	}
	if data, err = checkSourceRows(s, name, raw, data, ansiWarnOffOf(ctx)); err != nil {
		return true, 0, err
	}
	n, err := s.insertRowsOut(ctx, b, name, use, data, out)
	if ne, ok := err.(*numberedError); ok && ne.number == 2628 && !hasWordPrefix(after, "SELECT") { // the rows of a procedure come with no table or column to name
		err = &numberedError{8152, "String or binary data would be truncated."}
	}
	return true, n, err
}

// castSource is the SELECT whose columns are read as the columns they go to declare, followed by the columns of a text or binary type as they come (the table's column of each, for the check of their length and, for a binary column, of the type that goes in); the SELECT itself where the table's types are not all known or the SELECT has an ORDER BY a derived table cannot hold.
func castSource(ctx context.Context, s *tempStore, name string, cols []string, sel string) (string, []int) {
	t, ok := s.get(name)
	if !ok {
		return sel, nil
	}
	target := t.targets(cols)
	if target == nil {
		return sel, nil
	}
	q, err := tsql.Parse(sel)
	if err != nil || (len(q.OrderBy) > 0 && !q.LimitTop && q.Offset == 0) {
		return sel, nil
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
	var raw []int
	for j, at := range target {
		if _, _, ok := lengthBound(t.decls[at]); ok || t.binaryTarget(at) != "" {
			cells = append(cells, "src."+names[j])
			raw = append(raw, at)
		}
	}
	return "SELECT " + strings.Join(cells, ", ") + " FROM (" + sel + ") AS src (" + strings.Join(names, ", ") + ")", raw
}

// checkSourceRows is Msg 2628 for the first row of a cast SELECT whose own text or bytes are longer than the column they go to (not under ANSI_WARNINGS OFF), then the rows without those columns; the rows as they are where castSource added none.
func checkSourceRows(s *tempStore, name string, raw []int, data [][]any, off bool) ([][]any, error) {
	t, ok := s.get(name)
	if !ok || len(raw) == 0 {
		return data, nil
	}
	for i, row := range data {
		keep := len(row) - len(raw)
		for e, k := range raw {
			if off {
				continue
			}
			if err := t.truncation(k, row[keep+e]); err != nil {
				return nil, err
			}
		}
		data[i] = row[:keep]
	}
	return data, nil
}

// checkValueLengths is Msg 2628 for the first cell of a VALUES list, in the order of the rows and the columns, whose text or bytes are longer than the column it goes to. Each row is read alone, as the cells are written, so that a row of numbers beside a row of texts is not unified.
func checkValueLengths(ctx context.Context, b tds.Backend, t *tempTable, target []int, rows [][]string) error {
	for _, row := range rows {
		var cells []string
		var at []int
		for j, v := range row {
			if _, _, ok := lengthBound(t.decls[target[j]]); !ok || plainValue(v) {
				continue
			}
			cells = append(cells, "("+v+")")
			at = append(at, target[j])
		}
		if len(cells) == 0 {
			continue
		}
		rs, _, err := queryOne(ctx, b, "SELECT "+strings.Join(cells, ", "))
		if err != nil {
			continue // the cast of the statement raises it
		}
		_, data, err := materialize(rs)
		if err != nil || len(data) != 1 || len(data[0]) != len(at) {
			continue
		}
		for e, k := range at {
			if err := t.truncation(k, data[0][e]); err != nil {
				return err
			}
		}
	}
	return nil
}

// plainValue is a cell that is no text or bytes: NULL, DEFAULT or a number.
func plainValue(v string) bool {
	if strings.EqualFold(v, "NULL") || strings.EqualFold(v, "DEFAULT") {
		return true
	}
	_, err := strconv.ParseFloat(v, 64)
	return err == nil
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
	for i := range cols {
		cols[i].Type.NonNull = !cols[i].Type.Nullable // a column that refuses NULL is described NOT NULL
	}
	data := make([][]any, len(t.rows))
	for i, r := range t.rows {
		data[i] = append([]any(nil), r...)
	}
	if err := t.fillComputed(ctx, b, q, cols, data); err != nil {
		return nil, err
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
func execTempInsertValues(ctx context.Context, b tds.Backend, s *tempStore, name string, cols []string, list string, out *outputSpec) (bool, int64, error) {
	t, ok := s.get(name)
	if !ok {
		return false, 0, nil
	}
	rows, ok := batch.SplitValues(list)
	if !ok {
		return false, 0, nil
	}
	errs := t.unknownNames(cols)
	var counted error
	for _, row := range rows {
		if len(row) == 1 && row[0] == "" {
			return true, 0, &numberedError{102, "Incorrect syntax near ')'."}
		}
		if len(row) != len(rows[0]) {
			counted = &numberedError{10709, "The number of columns for each row in a table value constructor must be the same."}
		}
	}
	var under []string
	if counted == nil {
		under, counted = t.shape(cols, len(rows[0]), fromValues)
	}
	if counted != nil {
		errs = append(errs, counted)
	}
	if len(errs) == 0 {
		if counted = t.repeated(cols); counted != nil {
			errs = append(errs, counted)
		}
	}
	if len(errs) > 0 {
		return true, 0, exec.ErrorList(errs)
	}
	if out != nil {
		if err := out.bind(s, t); err != nil {
			return true, 0, err
		}
	}
	cols = under
	target := t.targets(cols)
	if target == nil {
		return false, 0, nil
	}
	if err := checkValueTypes(ctx, b, t, target, rows); err != nil {
		return true, 0, err
	}
	if !ansiWarnOffOf(ctx) {
		if err := checkValueLengths(ctx, b, t, target, rows); err != nil {
			return true, 0, err
		}
	}
	selects := make([]string, len(rows))
	for i, row := range rows {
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
	n, err := s.insertRowsOut(ctx, b, name, cols, data, out)
	return true, n, err
}

// targets is the position in the table of each value of an insert: the columns named, else every column in order; nil for a name the table lacks or a table whose declared types are not all known.
func (t *tempTable) targets(cols []string) []int {
	if len(t.decls) != len(t.cols) {
		return nil
	}
	if len(cols) == 0 {
		return t.insertable()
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
	label, _ := firstToken(strings.TrimSpace(sql[at+len("TABLE"):]))
	label = strings.Trim(label, "[]\"")
	variable := strings.HasPrefix(label, "#@")
	unread := false
	for _, part := range batch.SplitTopCommas(after[1:end]) {
		if !def.addPart(part, variable) {
			unread = true // SQL Server reads the syntax of the rest before it reads the type
		}
	}
	if def.err != nil {
		return def, true
	}
	table := label
	if variable {
		table = "@" + label[2:]
	}
	if def.err = def.sizeError(0); def.err != nil {
		return def, true
	}
	def.lead, def.bad = def.nullIdentities(table), def.nameErrors()
	if def.err = def.shapeError(table, nil, 0); def.err != nil {
		return def, true
	}
	if unread {
		return nil, false
	}
	def.settle(table)
	return def, len(def.cols) > 0
}

// addPart reads one part of a column list: a column with its type and constraints, a computed column, or a constraint of the table; false for one it cannot read whole (a type it does not know).
func (d *tempDef) addPart(part string, variable bool) bool {
	part = strings.TrimSpace(part)
	if part == "" {
		return false
	}
	var name, rest string
	if part[0] == '[' {
		e := strings.IndexByte(part, ']')
		if e < 0 {
			return false
		}
		name, rest = part[1:e], part[e+1:]
	} else {
		name, rest = firstToken(part)
		switch strings.ToUpper(name) {
		case "PRIMARY", "UNIQUE", "CONSTRAINT", "CHECK", "FOREIGN", "INDEX":
			d.tableRule(part, variable)
			return true
		}
	}
	word, tail := firstToken(strings.TrimSpace(rest))
	if r := strings.TrimSpace(rest); strings.HasPrefix(r, "[") && strings.Contains(r, "]") {
		e := strings.IndexByte(r, ']')
		word, tail = r[:e+1], r[e+1:] // a name with a blank in it
	}
	if strings.EqualFold(word, "AS") {
		expr := computedExpr(strings.TrimSpace(tail))
		d.cols = append(d.cols, catalog.Column{Name: name, Type: types.Type{Kind: types.String, Nullable: true}})
		d.decls = append(d.decls, "")
		d.seed = append(d.seed, 1)
		d.step = append(d.step, 1)
		d.computed = append(d.computed, expr)
		d.exact = append(d.exact, false)
		d.nullSaid = append(d.nullSaid, false)
		d.defNames = append(d.defNames, "")
		d.written = append(d.written, "")
		d.shape = append(d.shape, columnAt{name: name})
		return true
	}
	decl := strings.Trim(word, "[]")
	tail = strings.TrimSpace(tail)
	if strings.HasPrefix(tail, "(") {
		e := batch.CloseParen(tail, 0)
		if e < 0 {
			return false
		}
		decl += tail[:e+1]
		tail = tail[e+1:]
	}
	if w, _ := firstToken(strings.TrimSpace(tail)); strings.EqualFold(w, "AS") && d.err == nil {
		d.err = &numberedError{156, "Incorrect syntax near the keyword 'AS'."} // a computed column has no type
	}
	typ := systypes.FromDeclared(decl)
	o := columnOptions(tail)
	if typ.Kind == types.Unknown {
		d.shape = append(d.shape, columnAt{name: name, decl: decl, known: isSQLType(decl), identity: o.identity, nullSaid: o.nullSaid})
		return false
	}
	if strings.Contains(decl, "(") && typ.Kind == types.Time {
		typ.ScaleDeclared = true
	}
	typ.Nullable = o.nullable
	d.cols = append(d.cols, catalog.Column{Name: name, Type: typ, Default: o.def, Identity: o.identity})
	d.decls = append(d.decls, castable(decl))
	d.seed = append(d.seed, o.seed)
	d.step = append(d.step, o.step)
	d.computed = append(d.computed, "")
	d.exact = append(d.exact, false)
	d.nullSaid = append(d.nullSaid, o.nullSaid)
	d.defNames = append(d.defNames, "")
	d.written = append(d.written, decl)
	d.shape = append(d.shape, columnAt{name: name, decl: decl, known: true, identity: o.identity, nullSaid: o.nullSaid})
	d.columnRules(len(d.cols)-1, tail, variable)
	return true
}

// columnOptions is what the text after a column's type says: NOT NULL, PRIMARY KEY, IDENTITY(seed, step) and DEFAULT.
type columnOption struct {
	nullable, identity bool
	nullSaid           bool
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
		case w == "NULL":
			o.nullSaid = true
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
