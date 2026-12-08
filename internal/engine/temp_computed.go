// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"reflect"
	"strings"
	"unicode"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// statementQueryKey carries the SELECT a statement runs, so that a table read for one of its joins or sub-selects knows which columns the statement as a whole names.
type statementQueryKey struct{}

func (t *tempTable) isComputed(k int) bool { return k < len(t.computed) && t.computed[k] != "" }

// insertable is the positions of the columns an insert with no column list gives values to: those that are not computed, in table order.
func (t *tempTable) insertable() []int {
	var out []int
	for k := range t.cols {
		if !t.isComputed(k) {
			out = append(out, k)
		}
	}
	return out
}

// computedRefused is Msg 271 for an insert or an update that names a computed column, or nil.
func (t *tempTable) computedRefused(names []string) error {
	for _, n := range names {
		for k, c := range t.cols {
			if t.isComputed(k) && strings.EqualFold(c.Name, strings.Trim(n, "[]\"")) {
				return &numberedError{271, "The column \"" + c.Name + "\" cannot be modified because it is either a computed column or is the result of a UNION operator."}
			}
		}
	}
	return nil
}

// computedExpr is the expression of a computed column from the text after its AS: the words up to PERSISTED or a constraint (UNIQUE or CONSTRAINT: SQL Server allows no other constraint on a column that is not persisted, and PERSISTED comes first for those that need it), the parentheses written round it kept.
func computedExpr(tail string) string {
	words := topWords(tail)
	end := len(words)
	for i := 1; i < len(words) && end == len(words); i++ {
		switch strings.ToUpper(words[i]) {
		case "PERSISTED", "CONSTRAINT", "UNIQUE":
			end = i
		}
	}
	return strings.TrimSpace(strings.Join(words[:end], " "))
}

// typeComputed gives each computed column the type SQL Server gives its expression: the expression read over the table's other columns as typed NULLs, described. A column the expression names that the table lacks is Msg 207 here, as it is there.
func (d *tempDef) typeComputed(ctx context.Context, b tds.Backend) error {
	has := false
	for _, e := range d.computed {
		has = has || e != ""
	}
	if !has {
		return nil
	}
	var src, items []string
	var at []int
	for k, c := range d.cols {
		if d.computed[k] != "" {
			items = append(items, "("+d.computed[k]+") AS ["+c.Name+"]")
			at = append(at, k)
			continue
		}
		decl := d.decls[k]
		if decl == "" {
			decl = declOf(c.Type)
		}
		src = append(src, "CAST(NULL AS "+decl+") AS ["+c.Name+"]")
	}
	rs, _, err := queryOne(ctx, b, "SELECT "+strings.Join(items, ", ")+" FROM (SELECT "+strings.Join(src, ", ")+") AS src WHERE 1 = 0")
	if err != nil {
		return err
	}
	cols, _, err := materialize(rs)
	if err != nil {
		return err
	}
	for j, k := range at {
		typ := cols[j].Type
		if typ.Kind == types.Unknown {
			typ = types.Type{Kind: types.Int32, Name: "int"}
		}
		typ.Nullable, typ.NonNull = true, false
		d.cols[k].Type = typ
	}
	return nil
}

// fillComputed puts the value of each computed column the query reads into the rows it is given (all the columns of the table, the computed ones empty), as SQL Server computes them when the column is read: a column the query does not name is not computed, so an expression that fails for a row fails only the queries that read it.
func (t *tempTable) fillComputed(ctx context.Context, b tds.Backend, q *tds.Query, cols []catalog.Column, data [][]any) error {
	var which []int
	var items []string
	root, _ := ctx.Value(statementQueryKey{}).(*tds.Query)
	if root == nil {
		root = q
	}
	for k, e := range t.computed {
		if e != "" && (readsAll(root) || mentionsColumn(root, t.cols[k].Name)) {
			which = append(which, k)
			items = append(items, "("+e+") AS ["+t.cols[k].Name+"]")
		}
	}
	return t.computeColumns(ctx, b, which, items, cols, data)
}

// fillAllComputed puts the value of every computed column into the rows it is given.
func (t *tempTable) fillAllComputed(ctx context.Context, b tds.Backend, data [][]any) error {
	var which []int
	var items []string
	for k, e := range t.computed {
		if e != "" {
			which = append(which, k)
			items = append(items, "("+e+") AS ["+t.cols[k].Name+"]")
		}
	}
	return t.computeColumns(ctx, b, which, items, t.cols, data)
}

// computeColumns evaluates the expressions of the computed columns at the positions in which over the rows and puts each value in its place.
func (t *tempTable) computeColumns(ctx context.Context, b tds.Backend, which []int, items []string, cols []catalog.Column, data [][]any) error {
	if len(which) == 0 || len(data) == 0 {
		return nil
	}
	pq, err := tsql.Parse("SELECT " + strings.Join(items, ", ") + " FROM [" + t.name + "]")
	if err != nil {
		return err
	}
	rs, err := exec.ApplyWith(cols, data, pq, subEnv(ctx, b, pq, false))
	if err != nil {
		return err
	}
	_, vals, err := materialize(rs)
	if err != nil {
		return err
	}
	for i, row := range vals {
		for j, k := range which {
			data[i][k] = row[j]
		}
	}
	return nil
}

// readsAll is whether the query selects every column of its table, with * or alias.*.
func readsAll(q *tds.Query) bool {
	if len(q.Select) == 0 {
		return true
	}
	for _, it := range q.Select {
		if it.Column == "*" || strings.HasSuffix(it.Column, ".*") {
			return true
		}
	}
	return false
}

// mentionsColumn is whether a query names the column anywhere (a select item, a condition, an order, a join, a sub-select); a word of a text that merely looks like the name counts, which only makes the column computed when it need not be.
func mentionsColumn(q *tds.Query, name string) bool {
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value) bool
	walk = func(v reflect.Value) bool {
		switch v.Kind() {
		case reflect.String:
			return hasWord(v.String(), name)
		case reflect.Pointer, reflect.Interface:
			if v.IsNil() {
				return false
			}
			if v.Kind() == reflect.Pointer {
				if seen[v.Pointer()] {
					return false
				}
				seen[v.Pointer()] = true
			}
			return walk(v.Elem())
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if walk(v.Field(i)) {
					return true
				}
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				if walk(v.Index(i)) {
					return true
				}
			}
		case reflect.Map:
			for _, key := range v.MapKeys() {
				if walk(key) || walk(v.MapIndex(key)) {
					return true
				}
			}
		}
		return false
	}
	return walk(reflect.ValueOf(q))
}

// hasWord is whether s holds name as a whole word, in any case; a name with a blank in it ([b c]) is a word of its own.
func hasWord(s, name string) bool {
	ls, ln := strings.ToLower(s), strings.ToLower(name)
	for from := 0; ; {
		i := strings.Index(ls[from:], ln)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(ln)
		before := i == 0 || !wordRune(rune(ls[i-1]))
		after := end >= len(ls) || !wordRune(rune(ls[end]))
		if before && after {
			return true
		}
		from = i + 1
	}
}

func wordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
