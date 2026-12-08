// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

var couldNotCreate = &numberedError{1750, "Could not create constraint or index. See previous errors."}

// firstWords is the first n words of a statement, in upper case.
func firstWords(sql string, n int) []string {
	f := strings.Fields(strings.TrimLeft(batch.StripComments(sql), " \t\r\n;"))
	for i := range f {
		f[i] = strings.ToUpper(f[i])
	}
	if len(f) > n {
		f = f[:n]
	}
	return f
}

// execTempDDL runs CREATE INDEX, DROP INDEX and ALTER TABLE for a temporary table or a table variable of the session; a statement of any other table goes on as before.
func execTempDDL(ctx context.Context, b tds.Backend, sql string) (bool, error) {
	s := tempStoreFrom(ctx)
	if s == nil {
		return false, nil
	}
	w := firstWords(sql, 5)
	if len(w) < 2 {
		return false, nil
	}
	switch w[0] {
	case "CREATE":
		for _, x := range w[1:] {
			switch {
			case x == "INDEX":
				return createTempIndex(ctx, b, s, sql)
			case x == "UNIQUE" || x == "CLUSTERED" || x == "NONCLUSTERED":
				continue
			}
			break
		}
	case "DROP":
		if w[1] == "INDEX" {
			return dropTempIndex(ctx, b, s, sql)
		}
	case "ALTER":
		if w[1] == "TABLE" {
			return alterTempTable(ctx, b, s, sql)
		}
	case "TRUNCATE":
		return truncateTemp(ctx, b, s, sql)
	}
	return false, nil
}

// indexSpec is a CREATE INDEX as written.
type indexSpec struct {
	name                string
	unique              bool
	cluster, nonCluster bool
	table               objRef
	keys, include       []string
	filter              string
	dropExisting        bool
}

// indexOptions are the options a CREATE INDEX takes in WITH (...).
var indexOptions = map[string]bool{
	"PAD_INDEX": true, "FILLFACTOR": true, "SORT_IN_TEMPDB": true, "IGNORE_DUP_KEY": true, "STATISTICS_NORECOMPUTE": true,
	"STATISTICS_INCREMENTAL": true, "DROP_EXISTING": true, "ONLINE": true, "RESUMABLE": true, "MAX_DURATION": true,
	"ALLOW_ROW_LOCKS": true, "ALLOW_PAGE_LOCKS": true, "OPTIMIZE_FOR_SEQUENTIAL_KEY": true, "MAXDOP": true,
	"DATA_COMPRESSION": true, "XML_COMPRESSION": true, "COMPRESSION_DELAY": true,
}

// names reads the parenthesis of an index's columns: each a name, with ASC or DESC after it where order is true.
func (p *lx) names(order bool) ([]string, error) {
	if !p.eatPunct("(") {
		return nil, p.syntax()
	}
	var out []string
	for {
		name, ok := p.ident()
		if !ok {
			return nil, p.syntax()
		}
		out = append(out, name)
		if order && (p.is(0, "ASC") || p.is(0, "DESC")) {
			p.i++
		}
		if p.eatPunct(",") {
			continue
		}
		if p.eatPunct(")") {
			return out, nil
		}
		return nil, p.syntax()
	}
}

// parseIndex reads CREATE [UNIQUE] [CLUSTERED|NONCLUSTERED] INDEX name ON table (columns) and the clauses after it; the table is read before the rest so that a caller can leave a statement of another table alone (rest false).
func parseIndex(p *lx) (spec *indexSpec, rest func() error, err error) {
	spec = &indexSpec{}
	p.eat("CREATE")
	for {
		switch {
		case p.eat("UNIQUE"):
			spec.unique = true
			continue
		case p.eat("CLUSTERED"):
			spec.cluster = true
			continue
		case p.eat("NONCLUSTERED"):
			spec.nonCluster = true
			continue
		}
		break
	}
	p.eat("INDEX")
	name, ok := p.ident()
	if !ok {
		return nil, nil, p.syntax()
	}
	spec.name = name
	if !p.eat("ON") {
		return nil, nil, p.syntax()
	}
	ref, ok := p.tableRef()
	if !ok {
		return nil, nil, p.syntax()
	}
	spec.table = ref
	return spec, func() error { return p.indexTail(spec) }, nil
}

// indexTail reads the key list and the clauses after the table of a CREATE INDEX.
func (p *lx) indexTail(spec *indexSpec) error {
	if p.eof() {
		return &numberedError{35336, "The statement failed because specifying key list is missing when creating an index. Create the index with specifying key list ."}
	}
	keys, err := p.names(true)
	if err != nil {
		return err
	}
	spec.keys = keys
	for !p.eof() {
		switch {
		case p.eat("INCLUDE"):
			if spec.include, err = p.names(false); err != nil {
				return err
			}
		case p.eat("WHERE"):
			start := p.i
			depth := 0
			for !p.eof() && (depth != 0 || (!p.is(0, "WITH") && !p.is(0, "ON"))) {
				if p.isPunct(0, "(") {
					depth++
				} else if p.isPunct(0, ")") {
					depth--
				}
				p.i++
			}
			if spec.filter = p.text(start, p.i); spec.filter == "" {
				return p.syntax()
			}
		case p.eat("WITH"):
			if err := p.indexOptions(spec); err != nil {
				return err
			}
		case p.eat("ON"):
			if _, ok := p.ident(); !ok {
				return p.syntax()
			}
			if p.isPunct(0, "(") {
				p.i = p.closing(p.i) + 1
			}
		default:
			return p.syntax()
		}
	}
	return nil
}

// optionName reads the name of an option, which may be a word SQL Server reserves.
func (p *lx) optionName() (string, bool) {
	if p.eof() || (p.cur().kind != 'w' && p.cur().kind != 'q') {
		return "", false
	}
	p.i++
	return p.t[p.i-1].text, true
}

// indexOptions reads WITH ( name [= value] [, ...] ).
func (p *lx) indexOptions(spec *indexSpec) error {
	if !p.eatPunct("(") {
		return p.syntax()
	}
	for {
		name, ok := p.optionName()
		if !ok {
			return p.syntax()
		}
		if !indexOptions[strings.ToUpper(name)] {
			return exec.ErrorList([]error{
				&numberedError{155, "'" + name + "' is not a recognized CREATE INDEX option."},
				&numberedError{153, "Invalid usage of the option " + name + " in the INDEX statement."},
			})
		}
		on := true
		if p.eatPunct("=") {
			depth := 0
			start := p.i
			for !p.eof() && (depth != 0 || (!p.isPunct(0, ",") && !p.isPunct(0, ")"))) {
				if p.isPunct(0, "(") {
					depth++
				} else if p.isPunct(0, ")") {
					depth--
				}
				p.i++
			}
			on = strings.EqualFold(p.text(start, p.i), "ON")
		}
		if strings.EqualFold(name, "DROP_EXISTING") {
			spec.dropExisting = on
		}
		if p.eatPunct(",") {
			continue
		}
		if p.eatPunct(")") {
			return nil
		}
		return p.syntax()
	}
}

// ownName is the name of a table as a statement of the session writes it: a table variable is @name, a temporary table its own name.
func ownName(name string) string {
	if strings.HasPrefix(name, "#@") {
		return name[1:]
	}
	return name
}

// isVariableName is whether a name read from a statement is a table variable, resolved (#@t) or not (@t).
func isVariableName(name string) bool {
	return strings.HasPrefix(name, "#@") || strings.HasPrefix(name, "@")
}

func cannotFind(ref objRef) error {
	return &numberedError{1088, "Cannot find the object \"" + ref.text + "\" because it does not exist or you do not have permissions."}
}

func createTempIndex(ctx context.Context, b tds.Backend, s *tempStore, sql string) (bool, error) {
	p := newLx(sql)
	spec, rest, err := parseIndex(p)
	if err != nil {
		return true, err
	}
	name := spec.table.name()
	if !strings.HasPrefix(name, "#") && !strings.HasPrefix(name, "@") {
		return false, nil
	}
	if isVariableName(name) {
		return true, &numberedError{102, "Incorrect syntax near '" + ownName(name) + "'."}
	}
	if err := rest(); err != nil {
		return true, err
	}
	t, ok := s.get(name)
	if !ok {
		return true, cannotFind(spec.table)
	}
	nt := t.clone()
	if err := nt.addIndex(ctx, b, spec); err != nil {
		return true, err
	}
	s.replace(t, nt)
	return true, nil
}

// column is the position of the column the name gives, -1 where the table has none.
func (t *tempTable) column(name string) int {
	for i, c := range t.cols {
		if strings.EqualFold(c.Name, name) {
			return i
		}
	}
	return -1
}

// indexNamed is what holds the index name on the table: 'k' a PRIMARY KEY or UNIQUE constraint, 'i' a unique index, 'x' a plain index, 0 nothing; at is its place among those of its kind.
func (t *tempTable) indexNamed(name string) (kind byte, at int) {
	for ki, k := range t.keys {
		if ki < len(t.keyNames) && strings.EqualFold(t.keyNames[ki], name) {
			if k.kind == 'I' {
				return 'i', ki
			}
			return 'k', ki
		}
	}
	for i, x := range t.indexes {
		if strings.EqualFold(x.name, name) {
			return 'x', i
		}
	}
	return 0, -1
}

// clustered is the name of the clustered index the table has, "" where it has none.
func (t *tempTable) clustered() string {
	for ki, k := range t.keys {
		if k.cluster {
			return t.keyNames[ki]
		}
	}
	for _, x := range t.indexes {
		if x.cluster {
			return x.name
		}
	}
	return ""
}

// invalidKeyType is whether the column's type cannot be the key of an index: a text, an image, an xml or a (max) type.
func invalidKeyType(c catalog.Column) bool {
	switch systypes.Name(c.Type) {
	case "text", "ntext", "image", "xml", "geography", "geometry":
		return true
	case "varchar", "nvarchar", "varbinary":
		return c.Type.MaxLen == 0 && c.Type.Name != ""
	}
	return false
}

func (t *tempTable) removeKey(ki int) {
	t.keys = append(t.keys[:ki:ki], t.keys[ki+1:]...)
	t.keyNames = append(t.keyNames[:ki:ki], t.keyNames[ki+1:]...)
	t.order = keyOrder(t.keys)
	t.seen = nil
}

func (t *tempTable) removeIndex(at int) {
	t.indexes = append(t.indexes[:at:at], t.indexes[at+1:]...)
}

// addIndex makes the index of a CREATE INDEX on the table (a copy the caller keeps only on success), as SQL Server checks it: duplicate names, the columns, the name, the clustered index, the filter, then the rows already there.
func (t *tempTable) addIndex(ctx context.Context, b tds.Backend, spec *indexSpec) error {
	seen := map[string]bool{}
	for _, n := range append(append([]string(nil), spec.keys...), spec.include...) {
		if seen[strings.ToLower(n)] {
			return &numberedError{1909, "Cannot use duplicate column names in index. Column name '" + n + "' listed more than once."}
		}
		seen[strings.ToLower(n)] = true
	}
	var cols, inc []int
	for _, n := range spec.keys {
		at := t.column(n)
		if at < 0 {
			return &numberedError{1911, "Column name '" + n + "' does not exist in the target table or view."}
		}
		if invalidKeyType(t.cols[at]) {
			return &numberedError{1919, "Column '" + t.cols[at].Name + "' in table '" + t.name + "' is of a type that is invalid for use as a key column in an index."}
		}
		cols = append(cols, at)
	}
	for _, n := range spec.include {
		at := t.column(n)
		if at < 0 {
			return &numberedError{1911, "Column name '" + n + "' does not exist in the target table or view."}
		}
		inc = append(inc, at)
	}
	kind, at := t.indexNamed(spec.name)
	switch {
	case spec.dropExisting && kind == 0:
		return &numberedError{7999, "Could not find any index named '" + spec.name + "' for table '" + spec.table.name() + "'."}
	case spec.dropExisting && kind == 'k':
		return &numberedError{1907, "Cannot recreate index '" + spec.name + "'. The new index definition does not match the constraint being enforced by the existing index."}
	case spec.dropExisting && kind == 'i':
		t.removeKey(at)
	case spec.dropExisting:
		t.removeIndex(at)
	case kind != 0:
		return &numberedError{1913, "The operation failed because an index or statistics with name '" + spec.name + "' already exists on table '" + spec.table.name() + "'."}
	}
	if spec.cluster {
		if have := t.clustered(); have != "" {
			return &numberedError{1902, "Cannot create more than one clustered index on table '" + spec.table.name() + "'. Drop the existing clustered index '" + have + "' before creating another."}
		}
	}
	if spec.filter != "" {
		if err := t.checkFilter(ctx, b, spec.filter); err != nil {
			return err
		}
	}
	t.seq++
	if !spec.unique {
		t.indexes = append(t.indexes, tempIndex{name: spec.name, cols: cols, include: inc, cluster: spec.cluster, ord: t.seq})
		return nil
	}
	t.keys = append(t.keys, tempKey{kind: 'I', name: spec.name, cols: cols, include: inc, cluster: spec.cluster, filter: spec.filter, ord: t.seq})
	t.nameConstraints()
	t.order = keyOrder(t.keys)
	t.seen = nil
	return t.uniqueHolds(ctx, b, len(t.keys)-1, false)
}

// checkFilter reads the WHERE of a filtered index as SQL Server does, over the table's columns as typed NULLs: a column it names that the table lacks is Msg 207, a sub-select Msg 1046.
func (t *tempTable) checkFilter(ctx context.Context, b tds.Backend, filter string) error {
	if hasWord(stripStrings(filter), "SELECT") {
		return &numberedError{1046, "Subqueries are not allowed in this context. Only scalar expressions are allowed."}
	}
	var src []string
	for k, c := range t.cols {
		decl := declAt(t, k)
		if decl == "" {
			decl = declOf(c.Type)
		}
		src = append(src, "CAST(NULL AS "+decl+") AS ["+c.Name+"]")
	}
	_, _, err := queryOne(ctx, b, "SELECT CASE WHEN ("+filter+") THEN 0 ELSE 1 END FROM (SELECT "+strings.Join(src, ", ")+") AS src WHERE 1 = 0")
	return err
}

// uniqueHolds is Msg 1505 (and Msg 1750 after it for a constraint) when two rows the table holds share the key ki, naming the smallest key they share.
func (t *tempTable) uniqueHolds(ctx context.Context, b tds.Backend, ki int, constraint bool) error {
	rows, err := t.withComputed(ctx, b, t.rows)
	if err != nil {
		return err
	}
	in, err := t.members(ctx, b, ki, rows)
	if err != nil {
		return err
	}
	count := map[string]int{}
	for i, row := range rows {
		if in == nil || in[i] {
			count[t.keyString(ki, row)]++
		}
	}
	var dup [][]any
	for i, row := range rows {
		if (in == nil || in[i]) && count[t.keyString(ki, row)] > 1 {
			dup = append(dup, row)
		}
	}
	if len(dup) == 0 {
		return nil
	}
	k := t.keys[ki]
	var list []string
	for _, c := range k.cols {
		list = append(list, "["+t.cols[c].Name+"]")
	}
	row := dup[0]
	if pq, err := tsql.Parse("SELECT " + strings.Join(list, ", ") + " FROM [" + t.name + "] ORDER BY " + strings.Join(list, ", ")); err == nil {
		if rs, err := exec.ApplyWith(t.cols, dup, pq, subEnv(ctx, b, pq, false)); err == nil {
			if _, vals, err := materialize(rs); err == nil && len(vals) > 0 {
				row = make([]any, len(t.cols))
				for j, c := range k.cols {
					row[c] = vals[0][j]
				}
			}
		}
	}
	e := &numberedError{1505, "The CREATE UNIQUE INDEX statement terminated because a duplicate key was found for the object name '" + strings.TrimPrefix(t.label(), "tempdb.") + "' and the index name '" + t.keyNames[ki] + "'. The duplicate key value is (" + t.keyText(ctx, b, k.cols, row) + ")."}
	if constraint {
		return exec.ErrorList([]error{e, couldNotCreateIndex})
	}
	return e
}

// dropTempIndex runs DROP INDEX [IF EXISTS] of a list of index ON table (or table.index) for the session's temporary tables, each in turn; the first it cannot drop is the error and the rest are left.
func dropTempIndex(ctx context.Context, b tds.Backend, s *tempStore, sql string) (bool, error) {
	p := newLx(sql)
	p.eat("DROP")
	p.eat("INDEX")
	ifExists := false
	if p.is(0, "IF") && p.is(1, "EXISTS") {
		p.i += 2
		ifExists = true
	}
	type item struct {
		index string
		table objRef
	}
	var items []item
	for {
		ref, ok := p.tableRef()
		if !ok {
			return true, p.syntax()
		}
		var it item
		switch {
		case p.eat("ON"):
			if len(ref.parts) != 1 {
				return true, p.syntax()
			}
			tbl, ok := p.tableRef()
			if !ok {
				return true, p.syntax()
			}
			it = item{ref.parts[0], tbl}
		case len(ref.parts) < 2:
			return true, &numberedError{159, "Must specify the table name and index name for the DROP INDEX statement."}
		default:
			n := len(ref.parts)
			it = item{ref.parts[n-1], objRef{parts: ref.parts[:n-1], text: strings.Join(ref.parts[:n-1], ".")}}
		}
		items = append(items, it)
		if !p.eatPunct(",") {
			break
		}
	}
	if p.eat("WITH") {
		if !p.isPunct(0, "(") || p.closing(p.i) < 0 {
			return true, p.syntax()
		}
		p.i = p.closing(p.i) + 1
	}
	if !p.eof() {
		return true, p.syntax()
	}
	if !strings.HasPrefix(items[0].table.name(), "#") {
		return false, nil
	}
	for _, it := range items {
		missing := func(state uint8) error {
			return withState(3701, "Cannot drop the index '"+it.table.text+"."+it.index+"', because it does not exist or you do not have permission.", state)
		}
		t, ok := s.get(it.table.name())
		if !ok {
			if !ifExists {
				return true, missing(6)
			}
			continue
		}
		kind, at := t.indexNamed(it.index)
		switch kind {
		case 0:
			if !ifExists {
				return true, missing(7)
			}
		case 'k':
			what, state := "UNIQUE KEY", uint8(5)
			if t.keys[at].kind == 'P' {
				what, state = "PRIMARY KEY", 4
			}
			return true, withState(3723, "An explicit DROP INDEX is not allowed on index '"+it.table.text+"."+it.index+"'. It is being used for "+what+" constraint enforcement.", state)
		default:
			nt := t.clone()
			if kind == 'i' {
				nt.removeKey(at)
			} else {
				nt.removeIndex(at)
			}
			s.replace(t, nt)
		}
	}
	return true, nil
}
