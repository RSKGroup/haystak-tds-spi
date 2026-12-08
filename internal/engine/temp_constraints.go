// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// tempKey is a PRIMARY KEY, a UNIQUE constraint or a unique index of a table: 'P', 'U' or 'I'.
type tempKey struct {
	kind    byte
	name    string
	want    []string
	cols    []int
	cluster bool
	include []int  // the columns an index carries beyond its key
	filter  string // the WHERE of a filtered index: only the rows it holds are kept unique
	ord     int    // the order the index was made in among the table's indexes
}

// tempIndex is an index CREATE INDEX made that is not unique: it keeps no rule, only its name and columns.
type tempIndex struct {
	name    string
	cols    []int
	include []int
	cluster bool
	ord     int
}

// tempCheck is a CHECK constraint: its expression and the one column the expression names, -1 when it names none or several.
type tempCheck struct {
	name string
	expr string
	col  int
	off  bool // NOCHECK CONSTRAINT: the table does not test its rows against it
}

func unbracket(s string) string { return strings.Trim(strings.TrimSpace(s), "[]\"") }

func (d *tempDef) fail(err error) {
	if d.err == nil {
		d.err = err
	}
}

func (d *tempDef) refuse(word string) {
	d.fail(&numberedError{156, "Incorrect syntax near the keyword '" + word + "'."})
}

// constraintWords is the words of a part of a column list, a parenthesis that follows a word without a blank set apart from it.
func constraintWords(s string) []string {
	var out []string
	for _, w := range topWords(s) {
		if i := strings.IndexByte(w, '('); i > 0 && plainWord(w[:i]) {
			out = append(out, w[:i], w[i:])
			continue
		}
		out = append(out, w)
	}
	return out
}

func plainWord(s string) bool {
	for _, r := range s {
		if !wordRune(r) {
			return false
		}
	}
	return s != ""
}

func clusterWord(words []string, i int) (clustered, non bool) {
	if i < len(words) {
		clustered, non = strings.EqualFold(words[i], "CLUSTERED"), strings.EqualFold(words[i], "NONCLUSTERED")
	}
	return
}

// columnRules reads the constraints a column's own definition carries after its type: a name from CONSTRAINT, PRIMARY KEY, UNIQUE, CHECK and REFERENCES.
func (d *tempDef) columnRules(k int, tail string, variable bool) {
	words := constraintWords(tail)
	name := ""
	for i := 0; i < len(words); i++ {
		switch strings.ToUpper(words[i]) {
		case "CONSTRAINT":
			if variable {
				d.refuse("CONSTRAINT")
				return
			}
			if i+1 < len(words) {
				name = unbracket(words[i+1])
				i++
			}
		case "COLLATE":
			if i > 0 { // it goes straight after the type, and once
				d.refuse("COLLATE")
				return
			}
			if i+1 < len(words) {
				d.exact[k] = fold.CaseSensitive(words[i+1])
				i++
			}
		case "DEFAULT":
			d.defNames[k] = name
			d.note(name, 'D', false)
			name = ""
			i = skipDefault(words, i+1)
		case "PRIMARY":
			if i+1 < len(words) && strings.EqualFold(words[i+1], "KEY") {
				i++
			}
			cl, non := clusterWord(words, i+1)
			if cl || non {
				i++
			}
			d.keys = append(d.keys, tempKey{kind: 'P', name: name, want: []string{d.cols[k].Name}, cluster: !non})
			d.note(name, 'K', !non)
			name = ""
		case "UNIQUE":
			cl, non := clusterWord(words, i+1)
			if cl || non {
				i++
			}
			d.keys = append(d.keys, tempKey{kind: 'U', name: name, want: []string{d.cols[k].Name}, cluster: cl})
			d.note(name, 'K', cl)
			name = ""
		case "CHECK":
			d.note(name, 'C', false)
			i = skipReplication(words, i+1)
			if i < len(words) && strings.HasPrefix(words[i], "(") {
				d.checks = append(d.checks, tempCheck{name: name, expr: strings.TrimSpace(words[i][1 : len(words[i])-1]), col: -1})
			}
			name = ""
		case "REFERENCES":
			if variable {
				d.refuse("REFERENCES")
				return
			}
			d.note(name, 'F', false)
			name = ""
		}
	}
}

// skipDefault is the position after the expression of a DEFAULT that starts at words[i] and the COLLATE of it, which are no column constraint.
func skipDefault(words []string, i int) int {
	if i+1 < len(words) && plainWord(strings.ReplaceAll(words[i], ".", "")) && strings.HasPrefix(words[i+1], "(") {
		i++ // a call and its arguments
	}
	if i+2 < len(words) && strings.EqualFold(words[i+1], "COLLATE") {
		i += 2
	}
	return i
}

// skipReplication is the position after NOT FOR REPLICATION, which may stand between CHECK and its parenthesis.
func skipReplication(words []string, i int) int {
	if i+2 < len(words) && strings.EqualFold(words[i], "NOT") && strings.EqualFold(words[i+1], "FOR") && strings.EqualFold(words[i+2], "REPLICATION") {
		return i + 3
	}
	return i
}

// tableRule reads a part of a column list that is a constraint or an index of the table.
func (d *tempDef) tableRule(part string, variable bool) {
	words := constraintWords(part)
	if len(words) == 0 {
		return
	}
	for _, w := range words {
		if strings.EqualFold(w, "COLLATE") {
			d.refuse("COLLATE")
			return
		}
	}
	i, name := 0, ""
	if strings.EqualFold(words[0], "CONSTRAINT") {
		if variable {
			d.refuse("CONSTRAINT")
			return
		}
		if len(words) < 3 {
			return
		}
		name, i = unbracket(words[1]), 2
	}
	switch strings.ToUpper(words[i]) {
	case "PRIMARY":
		i++
		if i < len(words) && strings.EqualFold(words[i], "KEY") {
			i++
		}
		cl, non := clusterWord(words, i)
		if cl || non {
			i++
		}
		d.note(name, 'K', !non)
		d.keyList('P', name, !non, words, i)
	case "UNIQUE":
		i++
		cl, non := clusterWord(words, i)
		if cl || non {
			i++
		}
		d.note(name, 'K', cl)
		d.keyList('U', name, cl, words, i)
	case "CHECK":
		d.note(name, 'C', false)
		i = skipReplication(words, i+1)
		if i < len(words) && strings.HasPrefix(words[i], "(") {
			d.checks = append(d.checks, tempCheck{name: name, expr: strings.TrimSpace(words[i][1 : len(words[i])-1]), col: -1})
		}
	case "FOREIGN":
		if variable {
			d.refuse("FOREIGN")
		}
		d.note(name, 'F', false)
	case "INDEX":
		i++
		ix := ""
		if i < len(words) && !strings.HasPrefix(words[i], "(") {
			ix = unbracket(words[i])
			i++
		}
		unique, cluster := false, false
		for ; i < len(words) && !strings.HasPrefix(words[i], "("); i++ {
			switch strings.ToUpper(words[i]) {
			case "UNIQUE":
				unique = true
			case "CLUSTERED":
				cluster = true
			}
		}
		d.note(ix, 'I', cluster)
		if unique {
			d.keyList('I', ix, cluster, words, i)
		}
	}
}

// keyList adds the key whose columns are the parenthesis at words[i], each with its ASC or DESC left off.
func (d *tempDef) keyList(kind byte, name string, cluster bool, words []string, i int) {
	if i >= len(words) || !strings.HasPrefix(words[i], "(") || !strings.HasSuffix(words[i], ")") {
		return
	}
	var want []string
	for _, item := range splitTopList(words[i][1 : len(words[i])-1]) {
		if w := topWords(item); len(w) > 0 {
			want = append(want, unbracket(w[0]))
		}
	}
	d.keys = append(d.keys, tempKey{kind: kind, name: name, want: want, cluster: cluster})
}

// settle puts each key on the columns it names and reads what PRIMARY KEY asks of them: one of them, not nullable. The keys are read in the order SQL Server makes them, and a key it cannot make is Msg 1750 after its own error.
func (d *tempDef) settle(table string) {
	if d.err != nil {
		return
	}
	primary := 0
	for _, key := range d.keys {
		if key.kind == 'P' {
			primary++
		}
	}
	if primary > 1 {
		d.fail(&numberedError{8110, "Cannot add multiple PRIMARY KEY constraints to table '" + table + "'."})
		return
	}
	for _, ki := range d.keyOrder() {
		key := &d.keys[ki]
		for _, n := range key.want {
			at := -1
			for k, c := range d.cols {
				if strings.EqualFold(c.Name, n) {
					at = k
				}
			}
			if at < 0 {
				d.fail(exec.ErrorList([]error{&numberedError{1911, "Column name '" + n + "' does not exist in the target table or view."}, couldNotCreate}))
				return
			}
			key.cols = append(key.cols, at)
		}
		if key.kind != 'P' {
			continue
		}
		for _, at := range key.cols {
			if d.nullSaid[at] {
				d.fail(exec.ErrorList([]error{&numberedError{8111, "Cannot define PRIMARY KEY constraint on nullable column in table '" + table + "'."}, couldNotCreate}))
				return
			}
			d.cols[at].Type.Nullable = false
		}
	}
}

// checkChecks reads each CHECK as SQL Server does, over the table's columns as typed NULLs: a column it names that the table lacks is Msg 207, a sub-select Msg 1046.
func (d *tempDef) checkChecks(ctx context.Context, b tds.Backend) error {
	if len(d.checks) == 0 {
		return nil
	}
	var src []string
	for k, c := range d.cols {
		decl := d.decls[k]
		if decl == "" {
			decl = declOf(c.Type)
		}
		src = append(src, "CAST(NULL AS "+decl+") AS ["+c.Name+"]")
	}
	for i := range d.checks {
		c := &d.checks[i]
		lit := stripStrings(c.expr)
		if hasWord(lit, "SELECT") {
			return &numberedError{1046, "Subqueries are not allowed in this context. Only scalar expressions are allowed."}
		}
		if _, _, err := queryOne(ctx, b, "SELECT CASE WHEN NOT ("+c.expr+") THEN 0 ELSE 1 END FROM (SELECT "+strings.Join(src, ", ")+") AS src WHERE 1 = 0"); err != nil {
			return err
		}
		named := -1
		for k, col := range d.cols {
			if hasWord(lit, col.Name) {
				if named >= 0 {
					named = -2
					break
				}
				named = k
			}
		}
		if named >= 0 {
			c.col = named
		}
	}
	return nil
}

// stripStrings is s with what lies inside its quotes blanked.
func stripStrings(s string) string {
	b := []byte(s)
	in := false
	for i, c := range b {
		switch {
		case c == '\'':
			in = !in
		case in:
			b[i] = ' '
		}
	}
	return string(b)
}

// keyOrder is the order SQL Server tries the unique keys of a row in: the clustered one, then the others by the order they were made in (ord), which is the last written to the first for the keys of one CREATE TABLE or ALTER TABLE.
func keyOrder(keys []tempKey) []int {
	var out []int
	for ki, k := range keys {
		if k.cluster {
			out = append(out, ki)
			break
		}
	}
	var rest []int
	for ki, k := range keys {
		if !k.cluster || (len(out) > 0 && out[0] != ki) {
			rest = append(rest, ki)
		}
	}
	sort.SliceStable(rest, func(i, j int) bool { return keys[rest[i]].ord < keys[rest[j]].ord })
	return append(out, rest...)
}

func hashOf(parts ...string) uint32 {
	h := fnv.New32a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum32()
}

// internalName is the name SQL Server keeps the table under: the name padded with _ for a local temporary table, the name of a global one, # and 8 digits for a table variable.
func (t *tempTable) internalName() string {
	switch {
	case strings.HasPrefix(t.name, "##"):
		return t.name
	case strings.HasPrefix(t.name, "#@"):
		return fmt.Sprintf("#%08X", uint32(t.id)*2654435761)
	}
	return t.name + strings.Repeat("_", 128)
}

// shaped is the name SQL Server gives a constraint written with none: the prefix, the table's name cut to leave 30 characters in all, the column when it is a CHECK that names one, and hexadecimal digits.
func (t *tempTable) shaped(prefix, col, digits string) string {
	room := 30 - len(prefix) - 4 - len(digits)
	if col != "" {
		if len(col) > 5 {
			col = col[:5]
		}
		room -= len(col) + 2
		col += "__"
	}
	in := t.internalName()
	if room < len(in) {
		in = in[:room]
	}
	return prefix + "__" + in + "__" + col + digits
}

// nameConstraints gives each key, CHECK and DEFAULT written without a name the name SQL Server would draw; those that have one are left.
func (t *tempTable) nameConstraints() {
	for len(t.keyNames) < len(t.keys) {
		t.keyNames = append(t.keyNames, "")
	}
	for len(t.checkNames) < len(t.checks) {
		t.checkNames = append(t.checkNames, "")
	}
	if len(t.defNames) != len(t.cols) {
		t.defNames = append(t.defNames[:min(len(t.defNames), len(t.cols))], make([]string, len(t.cols)-min(len(t.defNames), len(t.cols)))...)
	}
	for ki, k := range t.keys {
		if t.keyNames[ki] != "" {
			continue
		}
		if k.name != "" {
			t.keyNames[ki] = k.name
			continue
		}
		var cols []string
		for _, c := range k.cols {
			cols = append(cols, strings.ToLower(t.cols[c].Name))
		}
		prefix := "UQ"
		if k.kind == 'P' {
			prefix = "PK"
		}
		t.seq++
		digits := fmt.Sprintf("%08X%08X", hashOf(cols...), hashOf(strconv.FormatInt(t.id, 10), strconv.Itoa(t.seq)))
		t.keyNames[ki] = t.shaped(prefix, "", digits)
	}
	for ci, c := range t.checks {
		if t.checkNames[ci] != "" {
			continue
		}
		if c.name != "" {
			t.checkNames[ci] = c.name
			continue
		}
		col := ""
		if c.col >= 0 {
			col = t.cols[c.col].Name
		}
		t.seq++
		t.checkNames[ci] = t.shaped("CK", col, fmt.Sprintf("%08X", hashOf(strconv.FormatInt(t.id, 10), "check", strconv.Itoa(t.seq))))
	}
	for k, c := range t.cols {
		if c.Default != "" && t.defNames[k] == "" {
			t.seq++
			t.defNames[k] = t.shaped("DF", c.Name, fmt.Sprintf("%08X", hashOf(strconv.FormatInt(t.id, 10), "default", strconv.Itoa(t.seq))))
		}
	}
}

func (t *tempTable) variable() bool { return strings.HasPrefix(t.name, "#@") }

// object is how Msg 2627 and Msg 2601 name the table.
func (t *tempTable) object() string {
	if t.variable() {
		return "dbo.@" + t.name[2:]
	}
	return "dbo." + t.name
}

// conflictTable is how Msg 547 names the table.
func (t *tempTable) conflictTable() string {
	switch {
	case t.variable():
		return "@" + t.name[2:]
	case strings.HasPrefix(t.name, "##"):
		return "dbo." + t.name
	}
	return t.name
}

// nullTable is how Msg 515 names the table.
func (t *tempTable) nullTable() string {
	if t.variable() {
		return "@" + t.name[2:]
	}
	return t.label()
}

func (t *tempTable) hasRules() bool {
	if len(t.decls) != len(t.cols) {
		return false
	}
	if len(t.keys) > 0 || len(t.checks) > 0 {
		return true
	}
	for _, c := range t.cols {
		if !c.Type.Nullable {
			return true
		}
	}
	return false
}

// nullViolation is Msg 515 for the first column of the row that takes no NULL and holds one.
func (t *tempTable) nullViolation(row []any, verb string) error {
	for k, c := range t.cols {
		if !c.Type.Nullable && k < len(row) && row[k] == nil {
			return &numberedError{515, "Cannot insert the value NULL into column '" + c.Name + "', table '" + t.nullTable() + "'; column does not allow nulls. " + verb + " fails."}
		}
	}
	return nil
}

func (t *tempTable) exactAt(c int) bool { return c < len(t.exact) && t.exact[c] }

func (t *tempTable) keyString(ki int, row []any) string {
	cols := t.keys[ki].cols
	if len(cols) == 1 {
		return fold.RowKey([]any{row[cols[0]]}, []bool{t.exactAt(cols[0])})
	}
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = fold.RowKey([]any{row[c]}, []bool{t.exactAt(c)})
	}
	return strings.Join(parts, "\x00")
}

// needsComputed is whether the rules read a computed column, so the rows they judge must carry its value.
func (t *tempTable) needsComputed() bool {
	if len(t.keys)+len(t.checks) == 0 {
		return false
	}
	for _, e := range t.computed {
		if e != "" {
			return true
		}
	}
	return false
}

// withComputed is the rows with the computed columns filled in, the rows themselves when no rule reads them.
func (t *tempTable) withComputed(ctx context.Context, b tds.Backend, rows [][]any) ([][]any, error) {
	if !t.needsComputed() || len(rows) == 0 {
		return rows, nil
	}
	cp := make([][]any, len(rows))
	for i, r := range rows {
		cp[i] = append([]any(nil), r...)
	}
	ctx = context.WithValue(ctx, statementQueryKey{}, &tds.Query{})
	if err := t.fillComputed(ctx, b, &tds.Query{}, t.cols, cp); err != nil {
		return nil, err
	}
	return cp, nil
}

// keySets holds the key of every row of the table for each unique key, built when a rule first needs them and kept up to date as rows come and go.
func (t *tempTable) keySets(ctx context.Context, b tds.Backend) ([]map[string]struct{}, error) {
	if t.seen != nil || len(t.keys) == 0 {
		return t.seen, nil
	}
	rows, err := t.withComputed(ctx, b, t.rows)
	if err != nil {
		return nil, err
	}
	sets := make([]map[string]struct{}, len(t.keys))
	for ki := range t.keys {
		in, err := t.members(ctx, b, ki, rows)
		if err != nil {
			return nil, err
		}
		sets[ki] = make(map[string]struct{}, len(rows))
		for i, row := range rows {
			if in == nil || in[i] {
				sets[ki][t.keyString(ki, row)] = struct{}{}
			}
		}
	}
	t.seen = sets
	return sets, nil
}

// members is, for each of the rows, whether the key ki holds it: every row, as nil, unless the key is a filtered index, which holds the rows its WHERE is true for.
func (t *tempTable) members(ctx context.Context, b tds.Backend, ki int, rows [][]any) ([]bool, error) {
	filter := t.keys[ki].filter
	if filter == "" || len(rows) == 0 {
		return nil, nil
	}
	pq, err := tsql.Parse("SELECT CASE WHEN (" + filter + ") THEN 1 ELSE 0 END AS [m] FROM [" + t.name + "]")
	if err != nil {
		return nil, err
	}
	rs, err := exec.ApplyWith(t.cols, rows, pq, subEnv(ctx, b, pq, false))
	if err != nil {
		return nil, err
	}
	_, vals, err := materialize(rs)
	if err != nil {
		return nil, err
	}
	in := make([]bool, len(rows))
	for i, row := range vals {
		in[i] = fmt.Sprint(row[0]) == "1"
	}
	return in, nil
}

// failedChecks is, for each row, the first CHECK it fails or -1; a check that is NULL for the row is passed.
func (t *tempTable) failedChecks(ctx context.Context, b tds.Backend, rows [][]any) ([]int, error) {
	out := make([]int, len(rows))
	for i := range out {
		out[i] = -1
	}
	if len(t.checks) == 0 || len(rows) == 0 {
		return out, nil
	}
	items := make([]string, len(t.checks))
	for i, c := range t.checks {
		items[i] = "CASE WHEN NOT (" + c.expr + ") THEN 0 ELSE 1 END AS [c" + strconv.Itoa(i) + "]"
		if c.off {
			items[i] = "1 AS [c" + strconv.Itoa(i) + "]"
		}
	}
	pq, err := tsql.Parse("SELECT " + strings.Join(items, ", ") + " FROM [" + t.name + "]")
	if err != nil {
		return nil, err
	}
	rs, err := exec.ApplyWith(t.cols, rows, pq, subEnv(ctx, b, pq, false))
	if err != nil {
		return nil, err
	}
	_, vals, err := materialize(rs)
	if err != nil {
		return nil, err
	}
	for r, row := range vals {
		for i, v := range row {
			if fmt.Sprint(v) == "0" {
				out[r] = i
				break
			}
		}
	}
	return out, nil
}

func (t *tempTable) checkViolation(ci int, verb string) error {
	where := `table "` + t.conflictTable() + `"`
	if c := t.checks[ci]; c.col >= 0 && !t.variable() {
		where += ", column '" + t.cols[c.col].Name + "'"
	}
	return &numberedError{547, "The " + verb + " statement conflicted with the CHECK constraint \"" + t.checkNames[ci] + "\". The conflict occurred in database \"tempdb\", " + where + "."}
}

// keyText is the values of a key as Msg 2627 writes them: NULL as <NULL>, a binary in hexadecimal, the rest as a conversion to text gives them.
func (t *tempTable) keyText(ctx context.Context, b tds.Backend, cols []int, row []any) string {
	parts := make([]string, len(cols))
	var items []string
	var at []int
	for j, c := range cols {
		switch v := row[c].(type) {
		case nil:
			parts[j] = "<NULL>"
		case string:
			parts[j] = v
		case []byte:
			parts[j] = "0x" + hex.EncodeToString(v)
		default:
			items = append(items, "CAST(["+t.cols[c].Name+"] AS varchar(100)) AS [v"+strconv.Itoa(j)+"]")
			at = append(at, j)
			parts[j] = fmt.Sprint(v)
		}
	}
	if len(items) > 0 {
		if pq, err := tsql.Parse("SELECT " + strings.Join(items, ", ") + " FROM [" + t.name + "]"); err == nil {
			if rs, err := exec.ApplyWith(t.cols, [][]any{row}, pq, subEnv(ctx, b, pq, false)); err == nil {
				if _, vals, err := materialize(rs); err == nil && len(vals) == 1 {
					for i, j := range at {
						if s, ok := vals[0][i].(string); ok {
							parts[j] = s
						}
					}
				}
			}
		}
	}
	for j, c := range cols {
		if t.cols[c].Type.Kind == types.UUID {
			parts[j] = strings.ToLower(parts[j])
		}
	}
	return strings.Join(parts, ", ")
}

func (t *tempTable) duplicate(ctx context.Context, b tds.Backend, ki int, row []any) error {
	k := t.keys[ki]
	text := t.keyText(ctx, b, k.cols, row)
	if k.kind == 'I' {
		return &numberedError{2601, "Cannot insert duplicate key row in object '" + t.object() + "' with unique index '" + t.keyNames[ki] + "'. The duplicate key value is (" + text + ")."}
	}
	kind := "UNIQUE KEY"
	if k.kind == 'P' {
		kind = "PRIMARY KEY"
	}
	return &numberedError{2627, "Violation of " + kind + " constraint '" + t.keyNames[ki] + "'. Cannot insert duplicate key in object '" + t.object() + "'. The duplicate key value is (" + text + ")."}
}

// enforceInsert is the first rule the new rows break, row by row and in SQL Server's order within a row (NOT NULL, the unique keys, the checks); the keys of the rows it passes, for the table to take with them.
func (t *tempTable) enforceInsert(ctx context.Context, b tds.Backend, rows [][]any) ([][]string, error) {
	if !t.hasRules() {
		return nil, nil
	}
	seen, err := t.keySets(ctx, b)
	if err != nil {
		return nil, err
	}
	eval, err := t.withComputed(ctx, b, rows)
	if err != nil {
		return nil, err
	}
	failed, err := t.failedChecks(ctx, b, eval)
	if err != nil {
		return nil, err
	}
	fresh := make([]map[string]struct{}, len(t.keys))
	adds := make([][]string, len(t.keys))
	held := make([][]bool, len(t.keys))
	for ki := range fresh {
		fresh[ki] = map[string]struct{}{}
		if held[ki], err = t.members(ctx, b, ki, eval); err != nil {
			return nil, err
		}
	}
	for r, row := range rows {
		if err := t.nullViolation(row, "INSERT"); err != nil {
			return nil, err
		}
		for _, ki := range t.order {
			if held[ki] != nil && !held[ki][r] {
				continue
			}
			key := t.keyString(ki, eval[r])
			if _, dup := seen[ki][key]; dup {
				return nil, t.duplicate(ctx, b, ki, eval[r])
			}
			if _, dup := fresh[ki][key]; dup {
				return nil, t.duplicate(ctx, b, ki, eval[r])
			}
			fresh[ki][key] = struct{}{}
			adds[ki] = append(adds[ki], key)
		}
		if failed[r] >= 0 {
			return nil, t.checkViolation(failed[r], "INSERT")
		}
	}
	return adds, nil
}

// takeKeys adds the keys of rows just stored to the sets kept.
func (t *tempTable) takeKeys(adds [][]string) {
	for ki, keys := range adds {
		for _, k := range keys {
			t.seen[ki][k] = struct{}{}
		}
	}
}

// keyLog is what an UPDATE took out of one key's set and put in, to put back when a rule stops it.
type keyLog struct {
	ki             int
	removed, added []string
}

// enforceUpdate is the first rule the changed rows break once all of them have their new values: NOT NULL, then the unique keys that read a column the statement set (a value another changed row leaves is free), then the checks. The key sets it passes are left as the new rows make them.
func (t *tempTable) enforceUpdate(ctx context.Context, b tds.Backend, at []int, news [][]any, targets []int) error {
	if !t.hasRules() || len(news) == 0 {
		return nil
	}
	for _, row := range news {
		if err := t.nullViolation(row, "UPDATE"); err != nil {
			return err
		}
	}
	evalNew, err := t.withComputed(ctx, b, news)
	if err != nil {
		return err
	}
	var logs []keyLog
	undo := func() {
		for _, l := range logs {
			for _, k := range l.added {
				delete(t.seen[l.ki], k)
			}
			for _, k := range l.removed {
				t.seen[l.ki][k] = struct{}{}
			}
		}
	}
	if touched := t.touchedKeys(targets); len(touched) > 0 {
		if _, err := t.keySets(ctx, b); err != nil {
			return err
		}
		old := make([][]any, len(at))
		for i, p := range at {
			old[i] = t.rows[p]
		}
		evalOld, err := t.withComputed(ctx, b, old)
		if err != nil {
			return err
		}
		for _, ki := range touched {
			l := keyLog{ki: ki}
			inOld, err := t.members(ctx, b, ki, evalOld)
			if err != nil {
				undo()
				return err
			}
			for i, row := range evalOld {
				if inOld != nil && !inOld[i] {
					continue
				}
				k := t.keyString(ki, row)
				delete(t.seen[ki], k)
				l.removed = append(l.removed, k)
			}
			logs = append(logs, l)
			last := &logs[len(logs)-1]
			inNew, err := t.members(ctx, b, ki, evalNew)
			if err != nil {
				undo()
				return err
			}
			for i, row := range evalNew {
				if inNew != nil && !inNew[i] {
					continue
				}
				k := t.keyString(ki, row)
				if _, dup := t.seen[ki][k]; dup {
					undo()
					return t.duplicate(ctx, b, ki, evalNew[i])
				}
				t.seen[ki][k] = struct{}{}
				last.added = append(last.added, k)
			}
		}
	}
	failed, err := t.failedChecks(ctx, b, evalNew)
	if err != nil {
		undo()
		return err
	}
	for _, ci := range failed {
		if ci >= 0 {
			undo()
			return t.checkViolation(ci, "UPDATE")
		}
	}
	return nil
}

// touchedKeys is the unique keys, in the order they are tried, that read a column the statement sets or one computed from the others.
func (t *tempTable) touchedKeys(targets []int) []int {
	set := map[int]bool{}
	for _, c := range targets {
		set[c] = true
	}
	for k := range t.cols {
		if t.isComputed(k) {
			set[k] = true
		}
	}
	var out []int
	for _, ki := range t.order {
		touched := false
		for _, c := range t.keys[ki].cols {
			touched = touched || set[c]
		}
		if f := t.keys[ki].filter; f != "" {
			for c := range set {
				touched = touched || hasWord(f, t.cols[c].Name)
			}
		}
		if touched {
			out = append(out, ki)
		}
	}
	return out
}

// forgetKeys takes the keys of rows just deleted out of the sets kept; the sets are dropped when a computed column keeps them from being read.
func (t *tempTable) forgetKeys(ctx context.Context, b tds.Backend, rows [][]any) {
	if t.seen == nil || len(rows) == 0 {
		return
	}
	eval, err := t.withComputed(ctx, b, rows)
	if err != nil {
		t.seen = nil
		return
	}
	for ki := range t.keys {
		in, err := t.members(ctx, b, ki, eval)
		if err != nil {
			t.seen = nil
			return
		}
		for i, row := range eval {
			if in == nil || in[i] {
				delete(t.seen[ki], t.keyString(ki, row))
			}
		}
	}
}
