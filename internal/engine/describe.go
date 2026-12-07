// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/procedures/control"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

type describeKey struct{}

// withDescribe marks a run that only describes what a statement sends: its queries read no row and its statements that write do not run.
func withDescribe(ctx context.Context) context.Context {
	return context.WithValue(ctx, describeKey{}, true)
}

func describing(ctx context.Context) bool {
	d, _ := ctx.Value(describeKey{}).(bool)
	return d
}

// leadKeyword is the first word of a statement, upper-cased, past its comments.
func leadKeyword(sql string) string {
	s := strings.TrimLeft(batch.StripComments(sql), " \t\r\n;(")
	end := 0
	for end < len(s) && (s[end] >= 'A' && s[end] <= 'Z' || s[end] >= 'a' && s[end] <= 'z') {
		end++
	}
	return strings.ToUpper(s[:end])
}

// writesUnderDescribe is a statement that changes data or the catalog: a describing run does not run it, as SQL Server's FMTONLY and its metadata procedures do not.
func writesUnderDescribe(sql string) bool {
	switch leadKeyword(sql) {
	case "INSERT", "UPDATE", "DELETE", "MERGE", "TRUNCATE", "CREATE", "ALTER", "DROP":
		return true
	case "SELECT", "WITH":
		_, _, into := batch.SelectInto(sql)
		return into
	}
	return false
}

// parseFmtOnly reads SET FMTONLY ON and OFF.
func parseFmtOnly(sql string) (on, ok bool) {
	f := strings.Fields(strings.TrimSuffix(strings.TrimSpace(batch.StripComments(sql)), ";"))
	if len(f) == 3 && strings.EqualFold(f[0], "SET") && strings.EqualFold(f[1], "FMTONLY") {
		switch strings.ToUpper(f[2]) {
		case "ON":
			return true, true
		case "OFF":
			return false, true
		}
	}
	return false, false
}

var sigDescribe = procSig{name: "sp_describe_first_result_set", params: []string{"@tsql", "@params", "@browse_information_mode"}, required: "@tsql"}

// describeFirst is the columns of the first result set a batch sends, read without reading a row, and where each comes from; nil for a batch that sends none.
func describeFirst(ctx context.Context, b tds.Backend, text string) ([]catalog.Column, []colSource, error) {
	ctx = withDescribe(withTempStore(ctx))
	if control.HasControlFlow(text) && !batch.RoutineHead(text) {
		return nil, nil, nil
	}
	resolved, err := batch.Resolve(text)
	if err != nil {
		return nil, nil, err
	}
	for _, stmt := range batch.Split(resolved) {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		rs, _, err := queryOne(ctx, b, stmt)
		if err != nil {
			return nil, nil, err
		}
		if rs == nil {
			continue
		}
		sets := setsOf(rs)
		cols := append([]catalog.Column{}, sets[0].Columns()...)
		for _, s := range sets {
			s.Close()
		}
		return cols, sourcesOf(stmt, cols), nil
	}
	return nil, nil, nil
}

// colSource is what a describing run knows of where a result column comes from: a column of a table as written, a computed value, or neither (a column of a set operation, an aggregate or a window function), and its place in the statement's ORDER BY.
type colSource struct {
	kind                int // sourceColumn, sourceComputed or sourceOther
	ordinal, descending any // the position in the ORDER BY list and whether it descends; nil where the column is not in it
	listLength          any // the length of the ORDER BY list; nil with no list or a DISTINCT
}

const (
	sourceColumn = iota
	sourceComputed
	sourceOther
)

// sourcesOf reads the SELECT of a statement against the n columns it answered.
func sourcesOf(stmt string, cols []catalog.Column) []colSource {
	n := len(cols)
	out := make([]colSource, n)
	for i := range out {
		out[i].kind = sourceOther
	}
	q, err := tsql.Parse(stmt)
	if err != nil || q.Union != nil {
		return out
	}
	if len(q.Select) == 0 { // SELECT * leaves the list empty
		q.Select = []tds.SelectItem{{Column: "*"}}
	}
	star := func(it tds.SelectItem) bool { return strings.HasSuffix(it.Column, "*") && it.Expr == nil }
	stars := 0
	for _, it := range q.Select {
		if star(it) {
			stars++
		}
	}
	width := 0
	if stars == 1 {
		width = n - (len(q.Select) - 1)
	}
	var names []string // the select item that made each column, by the name ORDER BY reads it under
	pos := 0
	for _, it := range q.Select {
		switch {
		case star(it) && width > 0:
			for k := 0; k < width && pos < n; k++ {
				out[pos].kind = sourceColumn
				names = append(names, "")
				pos++
			}
		case star(it):
			return out
		case pos < n:
			switch {
			case it.Agg != tds.AggNone || it.Window != nil:
				out[pos].kind = sourceOther
			case it.Expr != nil || it.Column == "":
				out[pos].kind = sourceComputed
			default:
				out[pos].kind = sourceColumn
			}
			names = append(names, unqualified(it.Column))
			pos++
		}
	}
	if len(q.OrderBy) == 0 || q.Distinct || len(names) != n {
		return out
	}
	for i := range out {
		out[i].listLength = int64(len(q.OrderBy))
	}
	for k, o := range q.OrderBy {
		target := -1
		switch {
		case o.Ordinal > 0 && o.Ordinal <= n:
			target = o.Ordinal - 1
		case o.Expr == nil && o.Column != "":
			for i, c := range cols {
				if strings.EqualFold(c.Name, unqualified(o.Column)) || strings.EqualFold(names[i], unqualified(o.Column)) {
					target = i
					break
				}
			}
		}
		if target >= 0 && out[target].ordinal == nil {
			out[target].ordinal, out[target].descending = int64(k+1), o.Desc
		}
	}
	return out
}

func unqualified(col string) string {
	if i := strings.LastIndexByte(col, '.'); i >= 0 {
		return col[i+1:]
	}
	return col
}

// spDescribeFirstResultSet answers one row for each column of the first result set of the batch @tsql, 39 columns of what each is, from the description a result of the batch carries.
func spDescribeFirstResultSet(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigDescribe, args)
	if err != nil {
		return nil, true, err
	}
	text, _ := a.text("@tsql")
	if params, null := a.text("@params"); !null {
		text = bindDescribeParams(text, params)
	}
	cols, srcs, err := describeFirst(ctx, b, text)
	if err != nil {
		return nil, true, err
	}
	data := make([][]any, len(cols))
	for i, c := range cols {
		data[i] = describeRow(int64(i+1), c, srcs[i])
	}
	rs, err := exec.Apply(describeShape(), data, &tds.Query{})
	return rs, true, err
}

// bindDescribeParams puts a NULL of its declared type for each parameter @params declares, which is how a statement that names one is read without a value.
func bindDescribeParams(text, params string) string {
	decl := paramTypes(params)
	names := make([]string, 0, len(decl))
	for n := range decl {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, n := range names {
		text = replaceFold(text, n, "CAST(NULL AS "+decl[n]+")")
	}
	return text
}

// replaceFold replaces every case-insensitive occurrence of a parameter name that is not the start of a longer name.
func replaceFold(s, name, with string) string {
	var out strings.Builder
	low, ln := strings.ToLower(s), strings.ToLower(name)
	for i := 0; i < len(s); {
		if strings.HasPrefix(low[i:], ln) && !nameChar(low, i+len(ln)) {
			out.WriteString(with)
			i += len(ln)
			continue
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

func nameChar(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	c := s[i]
	return c == '_' || c == '@' || c == '#' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z'
}

func describeShape() []catalog.Column {
	col := func(name string, k types.Kind, nullable bool, max int) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: k, Nullable: nullable, NonNull: !nullable, MaxLen: max}}
	}
	s, i, n, t, bit := types.String, types.Int32, types.Int16, types.Int8, types.Bool
	return []catalog.Column{
		col("is_hidden", bit, false, 0), col("column_ordinal", i, false, 0), col("name", s, true, 128), col("is_nullable", bit, false, 0),
		col("system_type_id", i, false, 0), col("system_type_name", s, true, 128), col("max_length", n, false, 0), col("precision", t, false, 0),
		col("scale", t, false, 0), col("collation_name", s, true, 128), col("user_type_id", i, true, 0), col("user_type_database", s, true, 128),
		col("user_type_schema", s, true, 128), col("user_type_name", s, true, 128), col("assembly_qualified_type_name", s, true, 4000),
		col("xml_collection_id", i, true, 0), col("xml_collection_database", s, true, 128), col("xml_collection_schema", s, true, 128),
		col("xml_collection_name", s, true, 128), col("is_xml_document", bit, false, 0), col("is_case_sensitive", bit, false, 0),
		col("is_fixed_length_clr_type", bit, false, 0), col("source_server", s, true, 128), col("source_database", s, true, 128),
		col("source_schema", s, true, 128), col("source_table", s, true, 128), col("source_column", s, true, 128),
		col("is_identity_column", bit, true, 0), col("is_part_of_unique_key", bit, true, 0), col("is_updateable", bit, true, 0),
		col("is_computed_column", bit, true, 0), col("is_sparse_column_set", bit, true, 0), col("ordinal_in_order_by_list", n, true, 0),
		col("order_by_is_descending", bit, true, 0), col("order_by_list_length", n, true, 0), col("tds_type_id", i, false, 0),
		col("tds_length", i, false, 0), col("tds_collation_id", i, true, 0), col("tds_collation_sort_id", t, true, 0),
	}
}

// describeRow is the row sp_describe_first_result_set answers for one column of a result.
func describeRow(ordinal int64, c catalog.Column, src colSource) []any {
	t := c.Type
	n := systypes.Name(t)
	nullable := !t.NonNull
	prec, scale := systypes.PrecScale(t)
	size := systypes.Len(t)
	var name any
	if c.Name != "" {
		name = c.Name
	}
	tdsID, tdsLen := tdsTypeOf(n, size, nullable)
	var collID, sortID any
	coll := systypes.Collation(t)
	if coll != nil && (n == "char" || n == "varchar" || n == "nchar" || n == "nvarchar" || n == "text" || n == "ntext") {
		collID, sortID = int64(13632521), int64(52)
	}
	return []any{
		false, ordinal, name, nullable,
		systypes.SystemID(t), describeTypeName(t, n, prec, scale, size), size, prec,
		scale, coll, nil, nil,
		nil, nil, nil,
		nil, nil, nil,
		nil, false, false,
		false, nil, nil,
		nil, nil, nil,
		c.Identity, nil, src.kind == sourceColumn && !c.Identity && n != "timestamp",
		src.kind == sourceComputed, false, src.ordinal,
		src.descending, src.listLength, tdsID, tdsLen, collID, sortID,
	}
}

// describeTypeName is the type as T-SQL writes it: with its length, precision and scale where it has them.
func describeTypeName(t types.Type, n string, prec, scale, size int64) string {
	switch n {
	case "char", "varchar", "binary", "varbinary":
		if size < 0 {
			return n + "(max)"
		}
		return fmt.Sprintf("%s(%d)", n, size)
	case "nchar", "nvarchar":
		if size < 0 {
			return n + "(max)"
		}
		return fmt.Sprintf("%s(%d)", n, size/2)
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", n, prec, scale)
	case "time", "datetime2", "datetimeoffset":
		return fmt.Sprintf("%s(%d)", n, scale)
	}
	return n
}

// tdsTypeOf is the type code and length SQL Server's wire gives a column: the fixed-size types as themselves where they cannot hold NULL and as their nullable form where they can.
func tdsTypeOf(n string, size int64, nullable bool) (int64, int64) {
	fixed := map[string][2]int64{"tinyint": {48, 38}, "smallint": {52, 38}, "int": {56, 38}, "bigint": {127, 38}, "bit": {50, 104}, "real": {59, 109}, "float": {62, 109}, "money": {60, 110}, "smallmoney": {122, 110}, "datetime": {61, 111}, "smalldatetime": {58, 111}}
	if f, ok := fixed[n]; ok {
		id := f[0]
		if nullable {
			id = f[1]
		}
		return id, size
	}
	if size < 0 {
		size = 65535
	}
	switch n {
	case "decimal", "numeric":
		return systypes.SystemID(types.Type{Name: n}), 17
	case "timestamp":
		return 173, 8
	case "date":
		return 40, 3
	case "time":
		return 41, size
	case "datetime2":
		return 42, size
	case "datetimeoffset":
		return 43, size
	case "uniqueidentifier":
		return 36, 16
	}
	return systypes.SystemID(types.Type{Name: n}), size
}
