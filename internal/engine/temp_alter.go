// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// alterTempTable runs ALTER TABLE of a temporary table or a table variable of the session: ADD, DROP COLUMN, DROP CONSTRAINT, ALTER COLUMN, CHECK and NOCHECK CONSTRAINT, and the options that change nothing a temporary table keeps (REBUILD, SET, ENABLE and DISABLE TRIGGER). The change is made on a copy and the table takes it only when every rule holds.
func alterTempTable(ctx context.Context, b tds.Backend, s *tempStore, sql string) (bool, error) {
	p := newLx(sql)
	p.eat("ALTER")
	p.eat("TABLE")
	ref, ok := p.tableRef()
	if !ok {
		return true, p.syntax()
	}
	name := ref.name()
	if !strings.HasPrefix(name, "#") && !strings.HasPrefix(name, "@") {
		return false, nil
	}
	if isVariableName(name) {
		return true, variableAlter(p, name)
	}
	check := ""
	if p.is(0, "WITH") && (p.is(1, "CHECK") || p.is(1, "NOCHECK")) {
		check = strings.ToUpper(p.t[p.i+1].text)
		p.i += 2
	}
	var run func(nt *tempTable) error
	switch {
	case p.eat("ADD"):
		if p.eof() || (p.cur().kind == 'w' && tsql.Reserved(p.cur().text) && !constraintStart(p.cur().text) && !p.is(0, "INDEX")) {
			return true, p.syntax()
		}
		list := p.src[p.cur().at:]
		run = func(nt *tempTable) error {
			if err := nt.alterAdd(ctx, b, s, ref, list, check == "NOCHECK"); err != nil {
				return err
			}
			return refuseDefaults(ctx, b, nt.cols, nt.decls)
		}
	case p.eat("DROP"):
		drops, err := parseDrops(p)
		if err != nil {
			return true, err
		}
		run = func(nt *tempTable) error { return nt.alterDrop(ctx, b, s, ref, drops) }
	case p.is(0, "ALTER") && p.is(1, "COLUMN"):
		p.i += 2
		spec, err := parseAlterColumn(p)
		if err != nil {
			return true, err
		}
		run = func(nt *tempTable) error { return nt.alterColumn(ctx, b, ref, spec) }
	case p.is(0, "CHECK") || p.is(0, "NOCHECK"):
		off := p.is(0, "NOCHECK")
		p.i++
		if !p.eat("CONSTRAINT") {
			return true, p.syntax()
		}
		names, err := constraintNames(p)
		if err != nil {
			return true, err
		}
		run = func(nt *tempTable) error { return nt.toggleChecks(ctx, b, names, off, check == "CHECK") }
	case p.is(0, "REBUILD") || p.is(0, "SET") || p.is(0, "ENABLE") || p.is(0, "DISABLE"):
		run = func(nt *tempTable) error { return nil }
	default:
		return true, p.syntax()
	}
	t, found := s.get(name)
	if !found {
		return true, &numberedError{4902, "Cannot find the object \"" + ref.text + "\" because it does not exist or you do not have permissions."}
	}
	nt := t.clone()
	nt.align()
	if err := run(nt); err != nil {
		return true, err
	}
	nt.order = keyOrder(nt.keys)
	nt.seen = nil
	s.replace(t, nt)
	return true, nil
}

func constraintStart(w string) bool {
	switch strings.ToUpper(w) {
	case "CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "DEFAULT", "FOREIGN":
		return true
	}
	return false
}

// variableAlter is what SQL Server answers an ALTER TABLE of a table variable: Msg 102 at the name, and a second at the column the statement goes on to name.
func variableAlter(p *lx, name string) error {
	errs := []error{&numberedError{102, "Incorrect syntax near '" + ownName(name) + "'."}}
	near := -1
	switch {
	case p.is(0, "ADD"):
		near = p.i + 1
	case (p.is(0, "DROP") || p.is(0, "ALTER")) && p.is(1, "COLUMN"):
		near = p.i + 2
	}
	if near >= 0 && near < len(p.t) {
		if t := p.t[near]; (t.kind == 'q' || t.kind == 'w') && !(t.kind == 'w' && tsql.Reserved(t.text)) {
			errs = append(errs, &numberedError{102, "Incorrect syntax near '" + p.written(t) + "'."})
		}
	}
	return exec.ErrorList(errs)
}

// align gives every list that runs beside the columns an entry for each of them, as a table whose types were all read has them.
func (t *tempTable) align() {
	n := len(t.cols)
	if len(t.decls) != n {
		t.decls = make([]string, n)
		for i, c := range t.cols {
			t.decls[i] = castable(declOf(c.Type))
		}
	}
	if len(t.next) != n || len(t.step) != n {
		t.next, t.step = make([]int64, n), make([]int64, n)
		for i := range t.next {
			t.next[i], t.step[i] = 1, 1
		}
	}
	if len(t.computed) != n && len(t.computed) > 0 {
		t.computed = append(t.computed, make([]string, n-len(t.computed))...)
	}
	if len(t.exact) != n {
		t.exact = append(t.exact, make([]bool, n-len(t.exact))...)
	}
	if len(t.defNames) != n {
		t.defNames = append(t.defNames[:min(len(t.defNames), n)], make([]string, n-min(len(t.defNames), n))...)
	}
}

// storedName is how a table is named where SQL Server writes its number after it (Msg 4924).
func (t *tempTable) storedName() string { return strings.TrimPrefix(t.label(), "tempdb.dbo.") }

type alterDrop struct {
	column   bool
	name     string
	ifExists bool
}

// parseDrops reads what follows ALTER TABLE t DROP: CONSTRAINT or COLUMN, then names, the word standing for the names after it until the other one comes.
func parseDrops(p *lx) ([]alterDrop, error) {
	var out []alterDrop
	column, said := false, false
	for first := true; ; first = false {
		switch {
		case p.eat("CONSTRAINT"):
			column, said = false, true
		case p.eat("COLUMN"):
			column, said = true, true
		case first:
			column, said = false, true
		}
		if !said || p.eof() {
			return nil, p.syntax()
		}
		ifExists := false
		if p.is(0, "IF") && p.is(1, "EXISTS") {
			p.i += 2
			ifExists = true
		}
		name, ok := p.ident()
		if !ok {
			return nil, p.syntax()
		}
		out = append(out, alterDrop{column, name, ifExists})
		if p.is(0, "WITH") && p.isPunct(1, "(") {
			p.i = p.closing(p.i+1) + 1
		}
		if !p.eatPunct(",") {
			break
		}
	}
	if !p.eof() {
		return nil, p.syntax()
	}
	return out, nil
}

// constraintNames reads the names after CHECK CONSTRAINT: ALL, or a list.
func constraintNames(p *lx) ([]string, error) {
	if p.eat("ALL") {
		if !p.eof() {
			return nil, p.syntax()
		}
		return nil, nil
	}
	var out []string
	for {
		name, ok := p.ident()
		if !ok {
			return nil, p.syntax()
		}
		out = append(out, name)
		if !p.eatPunct(",") {
			break
		}
	}
	if !p.eof() {
		return nil, p.syntax()
	}
	return out, nil
}

// toggleChecks is CHECK CONSTRAINT and NOCHECK CONSTRAINT: the named checks (all of them for ALL) stop or start being tested; WITH CHECK tests the rows already there when they start.
func (t *tempTable) toggleChecks(ctx context.Context, b tds.Backend, names []string, off, validate bool) error {
	var at []int
	if names == nil {
		for ci := range t.checks {
			at = append(at, ci)
		}
	}
	for _, n := range names {
		found := -1
		for ci, cn := range t.checkNames {
			if strings.EqualFold(cn, n) {
				found = ci
			}
		}
		if found < 0 {
			return exec.ErrorList([]error{
				&numberedError{4917, "Constraint '" + n + "' does not exist."},
				&numberedError{4916, "Could not enable or disable the constraint. See previous errors."},
			})
		}
		at = append(at, found)
	}
	for _, ci := range at {
		t.checks[ci].off = off
	}
	if !off && validate {
		for _, ci := range at {
			if err := t.checkExisting(ctx, b, ci, ci+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkExisting is Msg 547 for the first row the table holds that fails one of the checks from..to-1.
func (t *tempTable) checkExisting(ctx context.Context, b tds.Backend, from, to int) error {
	if from >= to || len(t.rows) == 0 {
		return nil
	}
	rows, err := t.withComputed(ctx, b, t.rows)
	if err != nil {
		return err
	}
	probe := *t
	probe.checks = dup(t.checks[from:to])
	for i := range probe.checks {
		probe.checks[i].off = false
	}
	failed, err := probe.failedChecks(ctx, b, rows)
	if err != nil {
		return err
	}
	for _, ci := range failed {
		if ci >= 0 {
			return t.checkViolation(from+ci, "ALTER TABLE")
		}
	}
	return nil
}

// defaultFor is DEFAULT expr FOR column, a table-level default of an ADD.
type defaultFor struct {
	name, expr, col string
}

// declError is the error SQL Server gives a declared type it cannot make a column of, nil for a type it can.
func declError(col string, pos int, decl string) error {
	typ := systypes.FromDeclared(decl)
	word := declWord(decl)
	if typ.Kind == types.Unknown {
		return &numberedError{2715, "Column, parameter, or variable #" + strconv.Itoa(pos) + ": Cannot find data type " + word + "."}
	}
	open := strings.IndexByte(decl, '(')
	if open < 0 {
		return nil
	}
	args := splitTopList(decl[open+1 : strings.LastIndexByte(decl, ')')])
	n, err := strconv.Atoi(args[0])
	if err != nil {
		return nil
	}
	switch strings.ToLower(word) {
	case "char", "varchar", "binary", "varbinary", "nchar", "nvarchar":
		limit := 8000
		if strings.ToLower(word)[0] == 'n' {
			limit = 4000
		}
		switch {
		case n == 0:
			return &numberedError{1001, "Line 1: Length or precision specification 0 is invalid."}
		case n > limit:
			return &numberedError{131, "The size (" + strconv.Itoa(n) + ") given to the column '" + col + "' exceeds the maximum allowed for any data type (" + strconv.Itoa(limit) + ")."}
		}
	case "decimal", "numeric":
		if n > 38 {
			return &numberedError{2750, "Column or parameter #" + strconv.Itoa(pos) + ": Specified column precision " + strconv.Itoa(n) + " is greater than the maximum precision of 38."}
		}
		if len(args) > 1 {
			if sc, err := strconv.Atoi(args[1]); err == nil && sc > n {
				return &numberedError{183, "The scale (" + strconv.Itoa(sc) + ") for column '" + col + "' must be within the range 0 to " + strconv.Itoa(n) + "."}
			}
		}
	case "time", "datetime2", "datetimeoffset":
		if n > 7 {
			return &numberedError{1002, "Line 1: Specified scale " + strconv.Itoa(n) + " is invalid."}
		}
	}
	return nil
}

// alterAdd is ADD: new columns (with their constraints) and constraints of the table, as one change.
func (nt *tempTable) alterAdd(ctx context.Context, b tds.Backend, s *tempStore, ref objRef, list string, noCheck bool) error {
	tname := ref.name()
	nd := &tempDef{}
	var fors []defaultFor
	var withValues []bool
	colParts := 0
	for _, part := range batch.SplitTopCommas(strings.TrimRight(strings.TrimSpace(list), ";")) {
		words := constraintWords(part)
		if len(words) == 0 {
			return &numberedError{102, "Incorrect syntax near ','."}
		}
		i, cname := 0, ""
		if strings.EqualFold(words[0], "CONSTRAINT") && len(words) >= 3 {
			cname, i = unbracket(words[1]), 2
		}
		if strings.EqualFold(words[i], "DEFAULT") {
			f := defaultFor{name: cname}
			at := -1
			for j := len(words) - 2; j > i; j-- {
				if strings.EqualFold(words[j], "FOR") {
					at = j
					break
				}
			}
			if at < 0 {
				return &numberedError{102, "Incorrect syntax near '" + words[len(words)-1] + "'."}
			}
			f.expr, f.col = strings.Join(words[i+1:at], " "), unbracket(words[at+1])
			fors = append(fors, f)
			continue
		}
		if strings.EqualFold(words[0], "INDEX") {
			return exec.ErrorList([]error{&numberedError{10785, "The operation 'ALTER TABLE ADD INDEX' is supported only with memory optimized tables."}, couldNotCreate})
		}
		if !constraintStart(words[0]) {
			colParts++
		}
		before := len(nd.cols)
		if !nd.addPart(part, false) {
			colName, rest := firstToken(strings.TrimSpace(part))
			colName = strings.Trim(colName, "[]\"")
			if word, _ := firstToken(strings.TrimSpace(rest)); word == "" {
				return &numberedError{173, "The definition for column '" + colName + "' must include a data type."}
			} else {
				return &numberedError{2715, "Column, parameter, or variable #" + strconv.Itoa(len(nt.cols)+colParts) + ": Cannot find data type " + declWord(word) + "."}
			}
		}
		if len(nd.cols) > before {
			wv := false
			for j := 0; j+1 < len(words); j++ {
				wv = wv || (strings.EqualFold(words[j], "WITH") && strings.EqualFold(words[j+1], "VALUES"))
			}
			withValues = append(withValues, wv)
		}
	}
	base := len(nt.cols)
	for j, c := range nd.cols {
		if nd.written[j] != "" {
			if err := declError(c.Name, base+j+1, nd.written[j]); err != nil {
				return err
			}
		}
		for _, o := range append(append([]catalog.Column(nil), nt.cols...), nd.cols[:j]...) {
			if strings.EqualFold(o.Name, c.Name) {
				return withState(2705, "Column names in each table must be unique. Column name '"+c.Name+"' in table '"+tname+"' is specified more than once.", 4)
			}
		}
	}
	identities := 0
	for _, c := range append(append([]catalog.Column(nil), nt.cols...), nd.cols...) {
		if c.Identity {
			identities++
		}
	}
	if identities > 1 {
		return &numberedError{2744, "Multiple identity columns specified for table '" + tname + "'. Only one identity column per table is allowed."}
	}
	rows := len(nt.rows)
	for j, c := range nd.cols {
		if !c.Type.Nullable && c.Default == "" && !c.Identity && nd.computed[j] == "" && rows > 0 {
			return &numberedError{4901, "ALTER TABLE only allows columns to be added that can contain nulls, or have a DEFAULT definition specified, or the column being added is an identity or timestamp column, or alternatively if none of the previous conditions are satisfied the table must be empty to allow addition of this column. Column '" + c.Name + "' cannot be added to non-empty table '" + tname + "' because it does not satisfy these conditions."}
		}
	}
	nt.cols = append(nt.cols, nd.cols...)
	nt.decls = append(nt.decls, nd.decls...)
	nt.next = append(nt.next, nd.seed...)
	nt.step = append(nt.step, nd.step...)
	nt.exact = append(nt.exact, nd.exact...)
	nt.defNames = append(nt.defNames, nd.defNames...)
	if len(nt.computed) > 0 || hasText(nd.computed) {
		nt.computed = append(nt.computed[:min(len(nt.computed), base)], nd.computed...)
		for len(nt.computed) < len(nt.cols) {
			nt.computed = append(nt.computed, "")
		}
	}
	if hasText(nd.computed) {
		comb := &tempDef{cols: nt.cols, decls: nt.decls, computed: nt.computed}
		if err := comb.typeComputed(ctx, b); err != nil {
			return err
		}
	}
	// the defaults a table-level DEFAULT ... FOR gives
	for _, f := range fors {
		k := nt.column(f.col)
		if k < 0 || nt.isComputed(k) || nt.cols[k].Identity {
			return exec.ErrorList([]error{&numberedError{1752, "Column '" + f.col + "' in table '" + tname + "' is invalid for creating a default constraint."}, couldNotCreate})
		}
		if nt.cols[k].Default != "" {
			return exec.ErrorList([]error{&numberedError{1781, "Column already has a DEFAULT bound to it."}, couldNotCreate})
		}
		nt.cols[k].Default, nt.defNames[k] = f.expr, f.name
	}
	// the keys
	primaries := 0
	for _, k := range nd.keys {
		if k.kind == 'P' {
			primaries++
		}
	}
	if primaries > 1 {
		return &numberedError{8110, "Cannot add multiple PRIMARY KEY constraints to table '" + tname + "'."}
	}
	newKeys := len(nt.keys)
	nt.seq += len(nd.keys)
	for j, k := range nd.keys {
		k.ord = nt.seq - j
		for _, n := range k.want {
			at := nt.column(n)
			if at < 0 {
				return exec.ErrorList([]error{&numberedError{1911, "Column name '" + n + "' does not exist in the target table or view."}, couldNotCreate})
			}
			k.cols = append(k.cols, at)
		}
		if k.kind == 'P' {
			for _, kk := range nt.keys {
				if kk.kind == 'P' {
					return exec.ErrorList([]error{&numberedError{1779, "Table '" + tname + "' already has a primary key defined on it."}, couldNotCreate})
				}
			}
			for _, at := range k.cols {
				said := at >= base && nd.nullSaid[at-base]
				if (at < base || said) && nt.cols[at].Type.Nullable {
					return exec.ErrorList([]error{&numberedError{8111, "Cannot define PRIMARY KEY constraint on nullable column in table '" + tname + "'."}, couldNotCreate})
				}
				nt.cols[at].Type.Nullable = false
			}
		}
		nt.keys = append(nt.keys, k)
	}
	// the checks
	if len(nd.checks) > 0 {
		chk := &tempDef{cols: nt.cols, decls: nt.decls, checks: nd.checks}
		if err := chk.checkChecks(ctx, b); err != nil {
			return err
		}
	}
	newChecks := len(nt.checks)
	nt.checks = append(nt.checks, nd.checks...)
	// the names
	seen := map[string]bool{}
	var named []string
	for _, k := range nd.keys {
		named = append(named, k.name)
	}
	for _, c := range nd.checks {
		named = append(named, c.name)
	}
	for _, f := range fors {
		named = append(named, f.name)
	}
	named = append(named, nd.defNames...)
	for _, n := range named {
		if n == "" {
			continue
		}
		if seen[strings.ToLower(n)] {
			return &numberedError{8168, "Cannot create, drop, enable, or disable more than one constraint, column, index, or trigger named '" + n + "' in this context. Duplicate names are not allowed."}
		}
		seen[strings.ToLower(n)] = true
		if s.objectNamed(n) {
			return exec.ErrorList([]error{withState(2714, "There is already an object named '"+n+"' in the database.", 5), couldNotCreate})
		}
		if kind, _ := nt.indexNamed(n); kind != 0 && n != "" {
			return exec.ErrorList([]error{&numberedError{1913, "The operation failed because an index or statistics with name '" + n + "' already exists on table '" + tname + "'."}, couldNotCreate})
		}
	}
	nt.nameConstraints()
	nt.order = keyOrder(nt.keys)
	// the rows already there
	if rows > 0 {
		cells := make([][]any, len(nd.cols))
		for j := range nd.cols {
			k := base + j
			cells[j] = make([]any, rows)
			switch {
			case nt.isComputed(k):
			case nt.cols[k].Identity:
				v := nt.next[k]
				for r := range cells[j] {
					cells[j][r] = v
					v += nt.step[k]
				}
				nt.next[k] = v
			case nt.cols[k].Default != "" && (withValues[j] || !nt.cols[k].Type.Nullable):
				v, err := nt.defaultValue(ctx, b, k)
				if err != nil {
					return err
				}
				for r := range cells[j] {
					cells[j][r] = v
				}
			}
		}
		for r, row := range nt.rows {
			next := append(make([]any, 0, len(nt.cols)), row...)
			for j := range nd.cols {
				next = append(next, cells[j][r])
			}
			nt.rows[r] = next
		}
	}
	for ki := newKeys; ki < len(nt.keys); ki++ {
		if err := nt.uniqueHolds(ctx, b, ki, true); err != nil {
			return err
		}
	}
	if !noCheck {
		return nt.checkExisting(ctx, b, newChecks, len(nt.checks))
	}
	return nil
}

func hasText(s []string) bool {
	for _, x := range s {
		if x != "" {
			return true
		}
	}
	return false
}

// removeColumn takes the column k out of the table and out of the rows, the keys and the indexes that count their columns by position.
func (t *tempTable) removeColumn(k int) {
	n := len(t.cols)
	cut := func(s []string) []string {
		if len(s) != n {
			return s
		}
		return append(s[:k:k], s[k+1:]...)
	}
	t.cols = append(t.cols[:k:k], t.cols[k+1:]...)
	t.decls, t.computed, t.defNames = cut(t.decls), cut(t.computed), cut(t.defNames)
	if len(t.next) == n {
		t.next, t.step = append(t.next[:k:k], t.next[k+1:]...), append(t.step[:k:k], t.step[k+1:]...)
	}
	if len(t.exact) == n {
		t.exact = append(t.exact[:k:k], t.exact[k+1:]...)
	}
	for i, row := range t.rows {
		if len(row) == n {
			t.rows[i] = append(append(make([]any, 0, n-1), row[:k]...), row[k+1:]...)
		}
	}
	shift := func(cols []int) []int {
		out := make([]int, len(cols))
		for i, c := range cols {
			out[i] = c
			if c > k {
				out[i] = c - 1
			}
		}
		return out
	}
	for i := range t.keys {
		t.keys[i].cols, t.keys[i].include = shift(t.keys[i].cols), shift(t.keys[i].include)
	}
	for i := range t.indexes {
		t.indexes[i].cols, t.indexes[i].include = shift(t.indexes[i].cols), shift(t.indexes[i].include)
	}
	for i := range t.checks {
		if t.checks[i].col > k {
			t.checks[i].col--
		}
	}
	t.seen = nil
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// dependents is the Msg 5074 of each object that reads the column k, in the order SQL Server lists them: the default, the computed columns, the checks, the keys, then the indexes in the order they were made. A constraint named in gone is not counted; which kinds count is up to the caller (a computed column always, as SQL Server reads it).
func (t *tempTable) dependents(k int, gone map[string]bool, withDefault, withComputed, withChecks, withKeys bool) []error {
	name := t.cols[k].Name
	var out []error
	object := func(n string) {
		out = append(out, &numberedError{5074, "The object '" + n + "' is dependent on column '" + name + "'."})
	}
	if withDefault && t.cols[k].Default != "" && !gone[strings.ToLower(t.defNames[k])] {
		object(t.defNames[k])
	}
	if withComputed {
		for j, e := range t.computed {
			if e != "" && j != k && hasWord(stripStrings(e), name) {
				out = append(out, &numberedError{5074, "The column '" + t.cols[j].Name + "' is dependent on column '" + name + "'."})
			}
		}
	}
	if withChecks {
		for ci, c := range t.checks {
			if hasWord(stripStrings(c.expr), name) && !gone[strings.ToLower(t.checkNames[ci])] {
				object(t.checkNames[ci])
			}
		}
	}
	if withKeys {
		for ki, key := range t.keys {
			if key.kind != 'I' && (containsInt(key.cols, k) || containsInt(key.include, k)) && !gone[strings.ToLower(t.keyNames[ki])] {
				object(t.keyNames[ki])
			}
		}
		type ix struct {
			ord  int
			name string
		}
		var list []ix
		for ki, key := range t.keys {
			if key.kind == 'I' && (containsInt(key.cols, k) || containsInt(key.include, k)) {
				list = append(list, ix{key.ord, t.keyNames[ki]})
			}
		}
		for _, x := range t.indexes {
			if containsInt(x.cols, k) || containsInt(x.include, k) {
				list = append(list, ix{x.ord, x.name})
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].ord < list[j].ord })
		for _, x := range list {
			out = append(out, &numberedError{5074, "The index '" + x.name + "' is dependent on column '" + name + "'."})
		}
	}
	return out
}

// alterDrop is DROP CONSTRAINT and DROP COLUMN: the constraints go first, then the columns that no object reads.
func (nt *tempTable) alterDrop(ctx context.Context, b tds.Backend, s *tempStore, ref objRef, drops []alterDrop) error {
	tname := ref.name()
	gone := map[string]bool{}
	var missing []error
	type target struct {
		what byte // 'k' key, 'c' check, 'd' default
		at   int
	}
	var targets []target
	for _, d := range drops {
		if d.column {
			continue
		}
		found := false
		for ki, n := range nt.keyNames {
			if nt.keys[ki].kind != 'I' && strings.EqualFold(n, d.name) {
				targets, found = append(targets, target{'k', ki}), true
			}
		}
		for ci, n := range nt.checkNames {
			if strings.EqualFold(n, d.name) {
				targets, found = append(targets, target{'c', ci}), true
			}
		}
		for k, n := range nt.defNames {
			if n != "" && strings.EqualFold(n, d.name) && nt.cols[k].Default != "" {
				targets, found = append(targets, target{'d', k}), true
			}
		}
		if gone[strings.ToLower(d.name)] {
			return &numberedError{8168, "Cannot create, drop, enable, or disable more than one constraint, column, index, or trigger named '" + d.name + "' in this context. Duplicate names are not allowed."}
		}
		gone[strings.ToLower(d.name)] = true
		if !found && !d.ifExists {
			missing = append(missing, &numberedError{3728, "'" + d.name + "' is not a constraint."})
		}
	}
	if len(missing) > 0 {
		return exec.ErrorList(append(missing, &numberedError{3727, "Could not drop constraint. See previous errors."}))
	}
	cols := map[int]bool{}
	var order []int
	seenCol := map[string]bool{}
	for _, d := range drops {
		if !d.column {
			continue
		}
		if seenCol[strings.ToLower(d.name)] {
			return &numberedError{8168, "Cannot create, drop, enable, or disable more than one constraint, column, index, or trigger named '" + d.name + "' in this context. Duplicate names are not allowed."}
		}
		seenCol[strings.ToLower(d.name)] = true
		k := nt.column(d.name)
		if k < 0 {
			if d.ifExists {
				continue
			}
			return &numberedError{4924, "ALTER TABLE DROP COLUMN failed because column '" + d.name + "' does not exist in table '" + nt.storedName() + "'."}
		}
		cols[k] = true
		order = append(order, k)
	}
	for _, k := range order {
		if deps := nt.dependents(k, gone, true, true, true, true); len(deps) > 0 {
			return exec.ErrorList(append(deps, &numberedError{4922, "ALTER TABLE DROP COLUMN " + nt.cols[k].Name + " failed because one or more objects access this column."}))
		}
	}
	if len(cols) >= len(nt.cols) && len(order) > 0 {
		return &numberedError{4923, "ALTER TABLE DROP COLUMN failed because '" + nt.cols[order[len(order)-1]].Name + "' is the only data column in table '" + tname + "'. A table must have at least one data column."}
	}
	// constraints, from the last position to the first so the positions hold
	sort.Slice(targets, func(i, j int) bool { return targets[i].at > targets[j].at })
	for _, tg := range targets {
		switch tg.what {
		case 'k':
			nt.removeKey(tg.at)
		case 'c':
			nt.checks = append(nt.checks[:tg.at:tg.at], nt.checks[tg.at+1:]...)
			nt.checkNames = append(nt.checkNames[:tg.at:tg.at], nt.checkNames[tg.at+1:]...)
		case 'd':
			nt.cols[tg.at].Default, nt.defNames[tg.at] = "", ""
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(order)))
	for _, k := range order {
		nt.removeColumn(k)
	}
	return nil
}

// alterColumnSpec is ALTER COLUMN name type [COLLATE c] [NULL | NOT NULL].
type alterColumnSpec struct {
	name     string
	decl     string
	nullable bool
	nullSaid bool
	exact    bool
}

func parseAlterColumn(p *lx) (*alterColumnSpec, error) {
	name, ok := p.ident()
	if !ok {
		return nil, p.syntax()
	}
	if p.eof() {
		return nil, p.syntax()
	}
	word, tail := firstToken(p.src[p.cur().at:])
	decl := strings.Trim(word, "[]")
	tail = strings.TrimSpace(tail)
	if strings.HasPrefix(tail, "(") {
		e := batch.CloseParen(tail, 0)
		if e < 0 {
			return nil, p.syntax()
		}
		decl += tail[:e+1]
		tail = tail[e+1:]
	}
	o := columnOptions(tail)
	spec := &alterColumnSpec{name: name, decl: decl, nullable: o.nullable, nullSaid: o.nullSaid || !o.nullable}
	words := topWords(tail)
	for i, w := range words {
		if strings.EqualFold(w, "COLLATE") && i+1 < len(words) {
			spec.exact = fold.CaseSensitive(words[i+1])
		}
	}
	return spec, nil
}

// sameShape is whether altering a column of the type old to the type new leaves what the objects built on it read as it was: the same type, or a longer varchar, nvarchar or varbinary.
func sameShape(old, new types.Type) bool {
	on, nn := convName(old), convName(new)
	if on != nn {
		return false
	}
	switch on {
	case "varchar", "nvarchar", "varbinary":
		return new.MaxLen >= old.MaxLen
	case "varchar_max", "nvarchar_max", "varbinary_max":
		return true
	case "char", "nchar", "binary":
		return old.MaxLen == new.MaxLen
	case "decimal", "numeric":
		return old.Precision == new.Precision && old.Scale == new.Scale
	case "time", "datetime2", "datetimeoffset":
		return old.Scale == new.Scale
	}
	return true
}

// alterColumn is ALTER COLUMN: the column takes the new type, nullability and collation, and each value is converted as SQL Server converts it.
func (nt *tempTable) alterColumn(ctx context.Context, b tds.Backend, ref objRef, spec *alterColumnSpec) error {
	k := nt.column(spec.name)
	if k < 0 {
		return &numberedError{4924, "ALTER TABLE ALTER COLUMN failed because column '" + spec.name + "' does not exist in table '" + nt.storedName() + "'."}
	}
	col := nt.cols[k]
	if nt.isComputed(k) {
		return &numberedError{4928, "Cannot alter column '" + col.Name + "' because it is 'COMPUTED'."}
	}
	if err := declError(col.Name, k+1, spec.decl); err != nil {
		return err
	}
	typ := systypes.FromDeclared(spec.decl)
	if strings.Contains(spec.decl, "(") && typ.Kind == types.Time {
		typ.ScaleDeclared = true
	}
	if err := convRefusal(col.Name, col.Type, typ); err != nil {
		return err
	}
	nullable := spec.nullable
	if col.Identity {
		switch n := convName(typ); {
		case n != "int" && n != "bigint" && n != "smallint" && n != "tinyint" && !(n == "decimal" && typ.Scale == 0):
			return withState(2749, "Identity column '"+col.Name+"' must be of data type int, bigint, smallint, tinyint, or decimal or numeric with a scale of 0, unencrypted, and constrained to be nonnullable.", 3)
		case spec.nullSaid && spec.nullable:
			return &numberedError{8147, "Could not create IDENTITY attribute on nullable column '" + col.Name + "', table '" + ref.name() + "'."}
		}
		nullable = false
	}
	shapeChanged := !sameShape(col.Type, typ) || nt.exact[k] != spec.exact
	baseChanged := convName(col.Type) != convName(typ) || nt.exact[k] != spec.exact
	nullChanged := col.Type.Nullable != nullable
	if deps := nt.dependents(k, nil, baseChanged, true, baseChanged, shapeChanged || nullChanged); len(deps) > 0 {
		return exec.ErrorList(append(deps, &numberedError{4922, "ALTER TABLE ALTER COLUMN " + col.Name + " failed because one or more objects access this column."}))
	}
	decl := castable(spec.decl)
	if decl != "" && len(nt.rows) > 0 {
		probe := nt.clone()
		probe.decls[k] = decl
		for _, row := range nt.rows {
			if err := probe.truncation(k, row[k]); err != nil {
				msg := err.Error()
				return &numberedError{2628, msg[:strings.LastIndex(msg, "Truncated value: '")] + "Truncated value: ''."}
			}
		}
		pq, err := tsql.Parse("SELECT CAST([" + col.Name + "] AS " + decl + ") AS [v] FROM [" + nt.name + "]")
		if err != nil {
			return err
		}
		rs, err := exec.ApplyWith(nt.cols, nt.rows, pq, subEnv(ctx, b, pq, false))
		if err != nil {
			return err
		}
		_, vals, err := materialize(rs)
		if err != nil {
			return err
		}
		for i, row := range nt.rows {
			next := append([]any(nil), row...)
			next[k] = vals[i][0]
			nt.rows[i] = next
		}
	}
	typ.Nullable = nullable
	nt.cols[k].Type = typ
	nt.decls[k] = decl
	nt.exact[k] = spec.exact
	if !nullable {
		for _, row := range nt.rows {
			if row[k] == nil {
				return nt.nullViolation(row, "UPDATE")
			}
		}
	}
	return nil
}
