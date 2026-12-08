// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// outputSpec is the OUTPUT clause of an INSERT, an UPDATE or a DELETE of a # table or a table variable.
type outputSpec struct {
	items   string            // the select list as written
	into    string            // the target of INTO as written with its column list, "" when the rows go to the client
	old     bool              // the statement has deleted (an UPDATE or a DELETE)
	new     bool              // the statement has inserted (an INSERT or an UPDATE)
	sources []string          // the names the FROM list of the statement gives its sources other than the table it changes
	list    string            // the select list as bind rewrote it, over the table the rows are put in
	width   int               // the columns of the select list
	extras  []string          // the references to a source of the FROM list that the statement's own read brings along
	rows    tds.Rows          // the rows for the client once the statement has run, nil for an INTO
	shown   map[string]string // the name the clause wrote for each column the select list was given in its place
}

const outputPrefixOld, outputPrefixNew, outputPrefixSource = "d%", "i%", "x%"

// outputStops are the words that start a clause of a SELECT, which an OUTPUT list has no place for.
var outputStops = map[string]bool{"ORDER": true, "GROUP": true, "HAVING": true, "UNION": true, "DISTINCT": true}

var outputAggregates = map[string]bool{"COUNT": true, "COUNT_BIG": true, "SUM": true, "AVG": true, "MIN": true, "MAX": true, "STDEV": true, "STDEVP": true, "VAR": true, "VARP": true}

func bracketed(name string) string { return "[" + strings.ReplaceAll(name, "]", "]]") + "]" }

// bind reads the select list against the table the statement changes: a name of deleted or inserted becomes the column that holds it, a name of a source of the FROM list is brought along by the statement's read, and what SQL Server refuses when it reads the clause is refused with its number.
func (o *outputSpec) bind(s *tempStore, t *tempTable) error {
	toks := lexDDL(o.items)
	var out []string
	o.shown = map[string]string{}
	depth, from := 0, 0
	item := func(a, b int) error {
		if a >= b {
			return &numberedError{102, "Incorrect syntax near '" + o.items + "'."}
		}
		if b-a == 1 && toks[a].kind == 'p' && toks[a].text == "*" {
			return &numberedError{102, "Incorrect syntax near '*'."}
		}
		if b-a >= 3 && toks[a+1].kind == 'p' && toks[a+1].text == "=" {
			return &numberedError{102, "Incorrect syntax near '='."}
		}
		var sb strings.Builder
		at := toks[a].at
		sole := ""
		for i := a; i < b; i++ {
			tk := toks[i]
			if tk.kind == 'w' && outputStops[strings.ToUpper(tk.text)] {
				return &numberedError{156, "Incorrect syntax near the keyword '" + tk.text + "'."}
			}
			if tk.kind == 'w' && i+1 < b && toks[i+1].kind == 'p' && toks[i+1].text == "(" {
				switch {
				case outputAggregates[strings.ToUpper(tk.text)]:
					return &numberedError{158, "An aggregate may not appear in the OUTPUT clause."}
				case strings.EqualFold(tk.text, "OVER"):
					return &numberedError{4108, "Windowed functions can only appear in the SELECT or ORDER BY clauses."}
				}
			}
			if tk.kind == 'w' && strings.EqualFold(tk.text, "SELECT") {
				return &numberedError{10705, "Subqueries are not allowed in the OUTPUT clause."}
			}
			if tk.kind == 'p' && tk.text == "$" && i+1 < b && toks[i+1].at == tk.end && strings.EqualFold(toks[i+1].text, "action") {
				return &numberedError{207, "Invalid column name '$action'."}
			}
			if (tk.kind != 'w' && tk.kind != 'q') || i+2 >= b || toks[i+1].kind != 'p' || toks[i+1].text != "." {
				continue
			}
			col := toks[i+2]
			qual := strings.ToLower(tk.text)
			var rep string
			switch {
			case qual == "inserted" || qual == "deleted":
				prefix, has := outputPrefixNew, o.new
				if qual == "deleted" {
					prefix, has = outputPrefixOld, o.old
				}
				if col.kind == 'p' {
					if !has {
						return &numberedError{107, "The column prefix '" + tk.text + "' does not match with a table name or alias name used in the query."}
					}
					if b-a != 3 {
						near := "*"
						if i == a {
							near = toks[i+3].text
						}
						return &numberedError{102, "Incorrect syntax near '" + near + "'."}
					}
					var all []string
					for _, c := range t.cols {
						all = append(all, bracketed(prefix+c.Name)+" AS "+bracketed(c.Name))
					}
					out = append(out, all...)
					return nil
				}
				if !has {
					return &numberedError{4104, "The multi-part identifier \"" + tk.text + "." + col.text + "\" could not be bound."}
				}
				k := t.columnAt(col.text)
				if k < 0 {
					return &numberedError{207, "Invalid column name '" + col.text + "'."}
				}
				rep = bracketed(prefix + t.cols[k].Name)
				o.shown[prefix+t.cols[k].Name] = tk.text
				if b-a == 3 {
					sole = col.text
				}
			case col.kind == 'p':
				return &numberedError{107, "The column prefix '" + tk.text + "' does not match with a table name or alias name used in the query."}
			case !o.isSource(qual):
				return &numberedError{4104, "The multi-part identifier \"" + tk.text + "." + col.text + "\" could not be bound."}
			default:
				rep = bracketed(outputPrefixSource + strconv.Itoa(len(o.extras)))
				o.shown[outputPrefixSource+strconv.Itoa(len(o.extras))] = tk.text
				o.extras = append(o.extras, o.items[tk.at:col.end])
				if b-a == 3 {
					sole = col.text
				}
			}
			sb.WriteString(o.items[at:tk.at] + rep)
			at = col.end
			i += 2
		}
		sb.WriteString(o.items[at:toks[b-1].end])
		text := sb.String()
		if sole != "" {
			text += " AS " + bracketed(sole)
		}
		out = append(out, text)
		return nil
	}
	for i := 0; i <= len(toks); i++ {
		if i < len(toks) && toks[i].kind == 'p' {
			switch toks[i].text {
			case "(":
				depth++
			case ")":
				depth--
			}
		}
		if i == len(toks) || (depth == 0 && toks[i].kind == 'p' && toks[i].text == ",") {
			if err := item(from, i); err != nil {
				return err
			}
			from = i + 1
		}
	}
	o.list, o.width = strings.Join(out, ", "), len(out)
	return o.checkTarget(s)
}

func (o *outputSpec) isSource(name string) bool {
	for _, s := range o.sources {
		if strings.EqualFold(s, name) {
			return true
		}
	}
	return false
}

// intoParts is the table an OUTPUT ... INTO names and the column list written after it; a second INTO is Msg 156.
func (o *outputSpec) intoParts() (string, []string, error) {
	name, after := firstToken(strings.TrimSpace(o.into))
	after = strings.TrimSpace(after)
	if hasWordPrefix(after, "INTO") {
		return name, nil, &numberedError{156, "Incorrect syntax near the keyword 'INTO'."}
	}
	if !strings.HasPrefix(after, "(") {
		return name, nil, nil
	}
	end := matchParen(after)
	if end < 0 {
		return name, nil, nil
	}
	list := splitTopList(after[1:end])
	for i, c := range list {
		list[i] = listedName(c)
	}
	return name, list, nil
}

// checkTarget refuses an INTO table that is not there (Msg 208), a select list that does not fit its columns (Msg 213, 8101) and a column list that does not fit the select list (Msg 207 for each name the table lacks, Msg 120 or 121 for the count, else Msg 264).
func (o *outputSpec) checkTarget(s *tempStore) error {
	if o.into == "" {
		return nil
	}
	name, list, err := o.intoParts()
	if err != nil {
		return err
	}
	if !isTempName(name) {
		return nil
	}
	tt, ok := s.get(name)
	if !ok {
		return withState(208, "Invalid object name '"+strings.Trim(name, "[]\"")+"'.", 0)
	}
	errs := tt.unknownNames(list)
	if _, err := tt.shape(list, o.width, fromSelect); err != nil {
		errs = append(errs, err)
	}
	if len(errs) == 0 {
		if err := tt.repeated(list); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return exec.ErrorList(errs)
	}
	return nil
}

// written gives a syntax error of the select list the name the clause had for the token, not the column that stands in for it.
func (o *outputSpec) written(err error) error {
	if err == nil {
		return nil
	}
	near, ok := strings.CutPrefix(err.Error(), "Incorrect syntax near '")
	if !ok {
		return err
	}
	name, ok := o.shown[strings.TrimSuffix(near, "'.")]
	if !ok {
		return err
	}
	return &numberedError{102, "Incorrect syntax near '" + name + "'."}
}

// emit puts the rows the statement changed in the table a select list reads and answers the select list over them: the rows themselves for a client, or nil after they have been inserted into the INTO table. olds and news are the whole rows before and after, one of them nil where the statement has none; xcols and xrows are what the statement's read brought along for each row.
func (o *outputSpec) emit(ctx context.Context, b tds.Backend, s *tempStore, t *tempTable, olds, news [][]any, xcols []catalog.Column, xrows [][]any) (tds.Rows, error) {
	n := max(len(olds), len(news))
	var cols []catalog.Column
	var decls []string
	add := func(prefix string, rows [][]any) ([][]any, error) {
		rows = append([][]any(nil), rows...)
		for i := range rows {
			rows[i] = append([]any(nil), rows[i]...)
		}
		if err := t.fillAllComputed(ctx, b, rows); err != nil {
			return nil, err
		}
		for k, c := range t.cols {
			typ := c.Type
			typ.Nullable, typ.NonNull = true, false
			cols = append(cols, catalog.Column{Name: prefix + c.Name, Type: typ})
			decl := declAt(t, k)
			if decl == "" {
				decl = castable(declOf(typ))
			}
			decls = append(decls, decl)
		}
		return rows, nil
	}
	var err error
	if o.old {
		if olds, err = add(outputPrefixOld, olds); err != nil {
			return nil, err
		}
	}
	if o.new {
		if news, err = add(outputPrefixNew, news); err != nil {
			return nil, err
		}
	}
	for j, c := range xcols {
		typ := c.Type
		typ.Nullable, typ.NonNull = true, false
		cols = append(cols, catalog.Column{Name: outputPrefixSource + strconv.Itoa(j), Type: typ})
		decls = append(decls, "")
	}
	data := make([][]any, n)
	for i := range data {
		if o.old {
			data[i] = append(data[i], olds[i]...)
		}
		if o.new {
			data[i] = append(data[i], news[i]...)
		}
		if i < len(xrows) {
			data[i] = append(data[i], xrows[i]...)
		}
	}
	ones := make([]int64, len(cols))
	for i := range ones {
		ones[i] = 1
	}
	hidden := "#%out" + strconv.FormatInt(s.number(), 10)
	s.create(&catalog.Table{Name: hidden, Columns: cols}, &tempDef{cols: cols, decls: decls, seed: ones, step: ones})
	defer s.drop(hidden)
	if _, err := s.insertRows(ctx, b, hidden, nil, data); err != nil {
		return nil, err
	}
	if o.into == "" {
		rs, _, err := queryOne(ctx, b, "SELECT "+o.list+" FROM ["+hidden+"]")
		if err != nil {
			return nil, o.written(err)
		}
		got, rows, err := materialize(rs)
		if err != nil {
			return nil, err
		}
		return exec.Apply(got, rows, &tds.Query{})
	}
	sql := "INSERT " + o.into + " SELECT " + o.list + " FROM [" + hidden + "]"
	if handled, _, _, err := execTempInsertSource(ctx, b, sql); handled {
		return nil, o.written(err)
	}
	_, _, err = queryOne(ctx, b, sql)
	return nil, o.written(err)
}
