// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Apply runs a logical query against in-memory rows. It is the core thin-path evaluator,
// used for the catalog projection and any Scanner-style backend.
func Apply(cols []catalog.Column, data [][]any, q *tds.Query) (tds.Rows, error) {
	return ApplyWith(cols, data, q, nil)
}

// ApplySet is Apply for the rows of a UNION, INTERSECT or EXCEPT, whose ORDER BY may name only the select list of the set.
func ApplySet(cols []catalog.Column, data [][]any, q *tds.Query) (tds.Rows, error) {
	return ApplyWith(cols, data, q, &Env{setOp: true})
}

// ApplySetFrom is ApplySet told the first SELECT of the set and the columns of its source, so an ORDER BY may name a column of that source the first SELECT puts in its list under another name, and one it leaves out is Msg 104 alone; labels are the COLLATEs written in the SELECTs, which order their columns.
func ApplySetFrom(cols []catalog.Column, data [][]any, q *tds.Query, first *tds.Query, sources []catalog.Column, labels []string) (tds.Rows, error) {
	return ApplyWith(cols, data, q, &Env{setOp: true, setFirst: first, setSources: sources, setLabels: labels})
}

func ApplyWith(cols []catalog.Column, data [][]any, q *tds.Query, env *Env) (tds.Rows, error) {
	rs, err := applyWith(cols, data, q, env)
	if err != nil && env != nil && env.Stream {
		if got, ok := streamedBeforeError(cols, data, q, env); ok {
			return got, nil
		}
	}
	return rs, err
}

func colTypeOf(cols []catalog.Column, idx map[string]int) func(string) (types.Type, bool) {
	return func(name string) (types.Type, bool) {
		if i, ok := resolveCol(idx, name); ok {
			return cols[i].Type, true
		}
		return types.Type{}, false
	}
}

func applyWith(cols []catalog.Column, data [][]any, q *tds.Query, env *Env) (tds.Rows, error) {
	idx := indexCols(cols)
	if env == nil {
		env = &Env{}
	}
	carry := &carrier{cols: cols, idx: idx, labels: env.SrcLabels, alias: q.FromAlias}
	{
		e := *env
		e.SrcLabels = nil
		e.colType = func(name string) (types.Type, bool) { return colTypeOf(cols, idx)(name) }
		e.colFrom = columnSource(q, cols, idx, e.CurrentDB)
		e.srcTypes(cols, idx)
		e.collated = q.Collated
		e.kinds = map[string]collKind{}
		for name, k := range e.hoisted {
			e.markKind(name, k)
		}
		for i, label := range e.setLabels {
			if i < len(cols) {
				e.markKind(cols[i].Name, settled(collationOrder(label), isNationalType(cols[i].Type)))
			}
		}
		e.markCarried(carry)
		env = &e
	}
	if len(carry.labels) > 0 {
		if q = carry.carryQuery(q); carry.err != nil {
			return nil, carry.err
		}
	}
	typeSubSelects(cols, idx, q, env)
	if err := staticChecks(q, env); err != nil {
		return nil, err
	}
	if env.setOp && env.setFirst != nil {
		q = setOrderByOutput(q, env, cols)
	}
	data = realRows(cols, data)

	where := q.Where
	if t, folded := foldLiterals(where); q.LimitTop && q.Limit == 0 && q.LimitExpr == nil {
		where = constCond(false)
	} else if folded {
		where = constCond(t == truthTrue)
	}
	var filtered [][]any
	for _, row := range data {
		ok, err := evalExpr(idx, row, where, env)
		if err != nil {
			return nil, err
		}
		if ok {
			filtered = append(filtered, row)
		}
	}

	if isAggregate(q) {
		q = withStarsExpanded(q, cols)
		if queryHasWindow(q) {
			return aggWindows(cols, idx, filtered, q, env)
		}
		mCols, mRows, mSel, err := materializeAggArgs(cols, idx, filtered, q.Select, env)
		if err != nil {
			return nil, err
		}
		gCols, gRows, err := materializeGroupExprs(mCols, indexCols(mCols), mRows, q.GroupExprs, env)
		if err != nil {
			return nil, err
		}
		q2 := *q
		q2.Select = mSel
		return aggregate(gCols, indexCols(gCols), gRows, &q2, env)
	}

	wCols, wRows, wSel, wOrder, err := materializeWindows(cols, idx, filtered, q.Select, q.OrderBy, env)
	if err != nil {
		return nil, err
	}
	if len(wCols) != len(cols) {
		env.srcTypes(wCols, indexCols(wCols))
	}
	cols, filtered, idx = wCols, wRows, indexCols(wCols)

	mCols, mRows, mSel, err := materializeExprs(cols, idx, filtered, wSel, env)
	if err != nil {
		return nil, err
	}
	cols, filtered, idx = mCols, mRows, indexCols(mCols)

	var tieOrder []tds.OrderItem
	if len(wOrder) > 0 {
		order, err := resolveOrdinals(resolveOrderAliases(wOrder, mSel), cols, idx, mSel)
		if err != nil {
			return nil, err
		}
		if hasOrderExpr(order) {
			var err error
			order = evaluateOnce(order, idx, env)
			cols, filtered, idx, order, err = materializeOrderExprs(cols, idx, filtered, order, env)
			if err != nil {
				return nil, err
			}
		}
		for _, o := range order {
			if _, ok := resolveCol(idx, o.Column); !ok {
				return nil, &sqlError{207, "Invalid column name '" + bareName(o.Column) + "'."}
			}
		}
		sort.SliceStable(filtered, func(i, j int) bool {
			return less(idx, filtered[i], filtered[j], order, env)
		})
		tieOrder = order
	}

	outCols, proj, err := projectItems(cols, idx, mSel)
	if err != nil {
		return nil, err
	}
	if len(mSel) == 0 && len(q.Joins) > 0 {
		outCols = unqualified(outCols)
	}
	var out [][]any
	for _, row := range filtered {
		out = append(out, pick(row, proj))
	}
	picked := filtered
	if q.Distinct {
		out, picked = dedupePaired(out, filtered, exactOutput(cols, mSel, env), nationalCols(outCols))
	}
	limit := effLimit(q, len(out))
	if q.WithTies && len(tieOrder) > 0 {
		limit = withTies(limit, len(out), func(i, j int) bool {
			return !less(idx, picked[i], picked[j], tieOrder, env) && !less(idx, picked[j], picked[i], tieOrder, env)
		})
	}
	out = paginate(out, q.Offset, limit)
	return &memRows{cols: outCols, data: out}, nil
}

// IsAggregate reports whether q is a GROUP BY / aggregate-function query.
func toFloat(v any) float64 {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return x.Float64()
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case float64:
		return x
	case float32:
		return float64(x)
	}
	return 0
}

func effLimit(q *tds.Query, total int) int {
	if q.LimitTop && q.Limit == 0 {
		return -1
	}
	if q.LimitPercent && q.Limit > 0 {
		if q.LimitPct > 0 {
			return int(math.Ceil(q.LimitPct * float64(total) / 100))
		}
		return (q.Limit*total + 99) / 100
	}
	return q.Limit
}

// withTies is how many rows a TOP n WITH TIES returns: the n it names and the rows after them that tie the last on every ORDER BY term, tied(i, j) telling whether the sorted rows i and j do.
func withTies(n, total int, tied func(i, j int) bool) int {
	for n > 0 && n < total && tied(n-1, n) {
		n++
	}
	return n
}

func paginate(out [][]any, offset, limit int) [][]any {
	if limit < 0 {
		return nil
	}
	if offset > 0 {
		if offset >= len(out) {
			return nil
		}
		out = out[offset:]
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// dedupePaired is dedupe that keeps beside each row the one it was picked from.
func dedupePaired(rows, src [][]any, exact, national []bool) ([][]any, [][]any) {
	seen := make(map[string]bool, len(rows))
	var out, from [][]any
	for i, row := range rows {
		k := fold.RowKeyKinds(row, exact, national)
		if !seen[k] {
			seen[k] = true
			out = append(out, row)
			from = append(from, src[i])
		}
	}
	return out, from
}

// Join nested-loops two materialized tables on the ON expr (INNER/LEFT/CROSS).
func resolveCol(idx map[string]int, name string) (int, bool) {
	if i, ok := idx[name]; ok {
		return i, true
	}
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		if i, ok := idx[name[dot+1:]]; ok {
			return i, true
		}
	}
	short := tableColumn(name)
	// The default collation reads a name without regard to case.
	at, found := -1, 0
	for k, i := range idx {
		if strings.EqualFold(k, name) || strings.EqualFold(k, bareName(name)) || strings.EqualFold(k, short) {
			if found == 0 || i < at {
				at = i
			}
			found++
		}
	}
	return at, found > 0
}

func indexCols(cols []catalog.Column) map[string]int {
	m := make(map[string]int, len(cols))
	for i, c := range cols {
		m[c.Name] = i
	}
	// Add unambiguous short names (alias.col → col) so bare refs resolve on joined rows.
	dup := map[string]bool{}
	for i, c := range cols {
		dot := strings.LastIndex(c.Name, ".")
		if dot < 0 {
			continue
		}
		short := c.Name[dot+1:]
		if _, taken := m[short]; taken {
			dup[short] = true
			continue
		}
		m[short] = i
	}
	for s := range dup {
		delete(m, s)
	}
	return m
}

func projectItems(cols []catalog.Column, idx map[string]int, sel []tds.SelectItem) ([]catalog.Column, []int, error) {
	if len(sel) == 0 {
		proj := make([]int, len(cols))
		for i := range cols {
			proj[i] = i
		}
		return cols, proj, nil
	}
	outCols := make([]catalog.Column, 0, len(sel))
	proj := make([]int, 0, len(sel))
	for _, it := range sel {
		if isStar(it) {
			for _, i := range starColumns(cols, it.Column) {
				cc := cols[i]
				if dot := strings.LastIndex(cc.Name, "."); dot >= 0 {
					cc.Name = cc.Name[dot+1:]
				}
				outCols = append(outCols, cc)
				proj = append(proj, i)
			}
			continue
		}
		i, ok := resolveCol(idx, it.Column)
		if !ok {
			return nil, nil, unknownColumn(idx, it.Column)
		}
		c := cols[i]
		if it.Alias != "" {
			c.Name = it.Alias
		} else if syntheticName(c.Name) {
			c.Name = ""
		} else if dot := strings.LastIndex(c.Name, "."); dot >= 0 {
			c.Name = c.Name[dot+1:]
		}
		outCols = append(outCols, c)
		proj = append(proj, i)
	}
	return outCols, proj, nil
}

// unqualified is the columns of a join as the tables name them: a join holds each column as alias.name, and a SELECT * answers name, whatever dots the name has.
func unqualified(cols []catalog.Column) []catalog.Column {
	out := make([]catalog.Column, len(cols))
	for i, c := range cols {
		if dot := strings.Index(c.Name, "."); dot >= 0 {
			c.Name = c.Name[dot+1:]
		}
		out[i] = c
	}
	return out
}

func isStar(it tds.SelectItem) bool {
	return it.Column == "*" || strings.HasSuffix(it.Column, ".*")
}

// starColumns are the places of the columns a * or an alias.* reads: every column of the sources, or the columns of one.
func starColumns(cols []catalog.Column, star string) []int {
	var at []int
	if star == "*" {
		for i, c := range cols {
			if !syntheticName(c.Name) {
				at = append(at, i)
			}
		}
		return at
	}
	prefix := strings.ToLower(bareName(star[:len(star)-2]) + ".")
	// Rows from a single source carry bare names, so alias.* is each of its own columns.
	single := !anyQualified(cols)
	for i, c := range cols {
		if strings.HasPrefix(strings.ToLower(c.Name), prefix) || (single && !strings.HasPrefix(c.Name, "__")) {
			at = append(at, i)
		}
	}
	return at
}

// withStarsExpanded names the columns a * stands for, so a grouped query answers them as it answers any grouped column.
func withStarsExpanded(q *tds.Query, cols []catalog.Column) *tds.Query {
	if len(q.Select) > 0 && !slices.ContainsFunc(q.Select, isStar) {
		return q
	}
	sel := make([]tds.SelectItem, 0, len(cols)+len(q.Select))
	for _, it := range q.Select {
		if !isStar(it) {
			sel = append(sel, it)
			continue
		}
		for _, i := range starColumns(cols, it.Column) {
			sel = append(sel, tds.SelectItem{Column: cols[i].Name})
		}
	}
	if len(q.Select) == 0 {
		for _, i := range starColumns(cols, "*") {
			sel = append(sel, tds.SelectItem{Column: cols[i].Name})
		}
	}
	c := *q
	c.Select = sel
	return &c
}

// syntheticName is a column the executor adds to hold a computed value; the client never reads its name.
func syntheticName(name string) bool {
	for _, p := range []string{"__expr", "__win", "__agg", "__ord", "__grp"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func anyQualified(cols []catalog.Column) bool {
	for _, c := range cols {
		if strings.Contains(c.Name, ".") {
			return true
		}
	}
	return false
}

func resolveOrderAliases(order []tds.OrderItem, sel []tds.SelectItem) []tds.OrderItem {
	alias := map[string]string{}
	for _, it := range sel {
		if it.Alias != "" && it.Column != "" {
			alias[strings.ToLower(it.Alias)] = it.Column
		}
	}
	plain := map[string][]string{} // an unaliased column of a source, by the name the select list gives it
	for _, it := range sel {
		if it.Alias == "" && it.Agg == tds.AggNone && it.Expr == nil && it.Window == nil && it.Column != "" {
			k := strings.ToLower(bareName(it.Column))
			plain[k] = append(plain[k], it.Column)
		}
	}
	out := make([]tds.OrderItem, len(order))
	for i, o := range order {
		out[i] = o
		k := strings.ToLower(o.Column)
		if col, ok := alias[k]; ok {
			out[i].Column = col
		} else if cols := plain[k]; len(cols) == 1 {
			out[i].Column = cols[0]
		}
	}
	return out
}

// A position is the column at that place of the projection, whatever name the parser read it as: an expression, a window, a constant or a star has none, and the last arm of a UNION names the column otherwise than the first arm, whose names the result carries.
func resolveOrdinals(order []tds.OrderItem, cols []catalog.Column, idx map[string]int, sel []tds.SelectItem) ([]tds.OrderItem, error) {
	var proj []int
	var projected bool
	for i, o := range order {
		if o.Expr != nil || (o.Ordinal <= 0 && o.Column != "") {
			continue
		}
		if !projected {
			_, p, err := projectItems(cols, idx, sel)
			if err != nil {
				return order, nil
			}
			proj, projected = p, true
		}
		if err := orderPositionError(o, len(proj)); err != nil {
			return nil, err
		}
		at := proj[o.Ordinal-1]
		if j, ok := resolveCol(idx, cols[at].Name); ok && j == at {
			order[i].Column = cols[at].Name
		} else if cols[at].Name != "" {
			// A name that another column has too (a star over a join has Id twice) cannot say which of them the position is: the position is given a name of its own.
			key := "\x00" + strconv.Itoa(at)
			idx[key] = at
			order[i].Column = key
		}
	}
	return order, nil
}

// orderPositionError is SQL Server's error 108 for an ORDER BY position outside the select list; a literal 0 reaches here as a term with neither a position nor a column.
func orderPositionError(o tds.OrderItem, items int) error {
	if o.Expr != nil || (o.Ordinal <= 0 && o.Column != "") || (o.Ordinal >= 1 && o.Ordinal <= items) {
		return nil
	}
	return &sqlError{108, "The ORDER BY position number " + strconv.Itoa(o.Ordinal) + " is out of range of the number of items in the select list."}
}

func pick(row []any, proj []int) []any {
	out := make([]any, len(proj))
	for j, i := range proj {
		out[j] = row[i]
	}
	return out
}

// SubFn evaluates a correlated subquery against the current outer row.
type SubFn func(outerRow []any, idx map[string]int, cols []catalog.Column, sub *tds.Query) ([][]any, error)

// SubTypeFn reads the type of the one column a correlated scalar sub-select answers, from the sub-query bound to a NULL of each outer column's type.
type SubTypeFn func(cols []catalog.Column, idx map[string]int, sub *tds.Query) (types.Type, bool)

// Env carries query-time context the pure evaluator can't infer: the correlated-subquery runner plus
// the catalog id→name resolvers behind OBJECT_NAME/DB_NAME. A nil *Env disables all three.
type Env struct {
	Sub        SubFn
	Exists     SubFn // the runner of an EXISTS sub-select, which SQL Server answers without computing its select list; nil runs it as Sub
	SubType    SubTypeFn
	OuterRefs  OuterRefsFn // the columns of the grouped statement a sub-select of its HAVING or select list reads outside an aggregate of them; nil finds none
	GroupSub   GroupSubFn  // binds the aggregates of the grouped statement's own columns in a sub-select of its HAVING or select list; nil leaves them to the sub-select
	SubAgg     SubAggFn    // whether a sub-select holds an aggregate over the statement's own columns alone, which is Msg 147 in its WHERE; nil finds none
	ObjectName func(int64) (string, bool)
	DBName     func(int64) (string, bool)
	Table      func(int64) (catalog.Table, bool) // table by object id (COL_*/OBJECTPROPERTY)
	ObjectProp func(int64, string) (int64, bool) // OBJECTPROPERTY by object id and property, false where SQL Server answers NULL
	RoutineDef func(int64) (string, bool)        // CREATE text by object id (OBJECT_DEFINITION)
	ObjectID   ObjectIDFunc                      // OBJECT_ID by name; nil answers a number for any name
	DBReadOnly func(string) (bool, bool)         // DATABASEPROPERTYEX: whether the named database is read-only and whether the backend has it; nil leaves the answer to the function's own table
	DBUserID   func(string) (int64, bool)        // DATABASE_PRINCIPAL_ID: the id of a database principal by name, the caller's for the empty name; false where SQL Server answers NULL
	CurrentDB  string
	SPID       int            // @@SPID; 0 = no session
	RowCount   func() int64   // @@ROWCOUNT: the rows the session's last statement affected or sent; nil = 0
	LastError  func() int64   // @@ERROR: the number of the error of the session's last statement, 0 when it ran clean; nil = 0
	TranCount  func() int64   // @@TRANCOUNT: the transactions the session has open; nil = 0
	XactState  func() int64   // XACT_STATE(): 1 for an open transaction, -1 for one that cannot be committed, 0 for none; nil = 0
	Error      *tds.ErrorInfo // the caught error inside a CATCH block (nil otherwise), for ERROR_*

	colType   func(string) (types.Type, bool)             // the declared type of a source column, for CAST's default text
	colFrom   func(string) (string, string, bool)         // the table a source column comes from as the FROM names it and the column's own name, for error 260
	OuterFrom func(*tds.ValueExpr) (string, string, bool) // the same for a literal bound from a column of an enclosing query; nil where there is none
	setOp     bool                                        // the rows are the result of a UNION, INTERSECT or EXCEPT, whose ORDER BY may name only its select list

	setFirst   *tds.Query       // setOp: the first SELECT of the set
	setSources []catalog.Column // setOp: the columns the first SELECT reads, nil where they are not known
	setLabels  []string         // setOp: for each column the _CS_ or _BIN collation a COLLATE in one of its SELECTs names, "" where none

	collated []*tds.ValueExpr    // the operands of the statement a COLLATE follows, which say how a text is ordered
	kinds    map[string]collKind // the synthetic columns of this SELECT whose texts a COLLATE orders, and how
	hoisted  map[string]collKind // the columns a grouped query with windows hands its second stage, and how a COLLATE orders each

	// SrcLabels is for each column of the rows the statement reads the COLLATE it carries, "" where none, nil where no column does, and shorter where the columns after the last that carries one do not: a column of a derived table or a WITH name answers the COLLATE of the select item it came from.
	SrcLabels []string

	srcCols []catalog.Column // the columns an expression reads, to type the branches of a CASE that are not chosen
	srcIdx  map[string]int
	plans   *typePlans
	memo    *typeMemo // the types read so far where the typing of one expression is under way

	Stream bool // the statement the client sent: its rows are answered up to the row that fails, where a query nested in it answers the error alone

	ArithNull bool // the session has ARITHABORT and ANSI_WARNINGS OFF: a divide by zero or an overflow is NULL, not an error

	gset *groupSet // the grouping set the group row being read stands for, which GROUPING and a rolled-up GROUP BY expression read
}

// errNoSubRunner is a sub-select that reached the evaluator with nothing to run it, which would otherwise read as no rows.
var errNoSubRunner = errors.New("exec: a sub-select cannot be run here")

func (e *Env) subFn() SubFn {
	if e == nil {
		return nil
	}
	return e.Sub
}

func (e *Env) existsFn() SubFn {
	if e != nil && e.Exists != nil {
		return e.Exists
	}
	return e.subFn()
}

// evalExpr reports whether e is TRUE for row; FALSE and UNKNOWN both filter it out.
func evalExpr(idx map[string]int, row []any, e *tds.Expr, env *Env) (bool, error) {
	t, err := evalTruth(e, func(p *tds.Predicate) (truth, error) { return evalPred(idx, row, p, env) })
	return t == truthTrue, err
}

func evalPred(idx map[string]int, row []any, p *tds.Predicate, env *Env) (truth, error) {
	sub := env.subFn()
	if p.Op == tds.OpExists && p.Sub != nil {
		exists := env.existsFn()
		if exists == nil {
			return truthFalse, errNoSubRunner
		}
		rows, err := exists(row, idx, env.srcCols, p.Sub)
		if err != nil {
			return truthFalse, err
		}
		return truthOf(len(rows) > 0), nil
	}
	var v any
	if p.LeftExpr != nil {
		lv, err := evalValue(idx, row, p.LeftExpr, env)
		if err != nil {
			return truthFalse, err
		}
		v = lv
	} else {
		i, ok := resolveCol(idx, p.Column)
		if !ok {
			return truthFalse, unknownColumn(idx, p.Column)
		}
		v = row[i]
	}
	if p.Op == tds.OpAny || p.Op == tds.OpAll {
		set, err := subValues(idx, row, env.srcCols, p, env)
		if err != nil {
			return truthFalse, err
		}
		return quantifiedTruth(env, p, v, set)
	}
	if p.Op == tds.OpIn && p.Sub != nil {
		if sub == nil {
			return truthFalse, errNoSubRunner
		}
		vals, err := subValues(idx, row, env.srcCols, p, env)
		if err != nil {
			return truthFalse, err
		}
		return inListTruth(env, p, v, vals)
	}
	switch p.Op {
	case tds.OpIsNull, tds.OpIsNotNull:
		return nullTruth(p.Op, v), nil
	case tds.OpIn:
		list, _ := p.Value.([]any)
		return inListTruth(env, p, v, list)
	case tds.OpLike:
		pat := p.Value
		if ve, ok := pat.(*tds.ValueExpr); ok {
			pv, err := evalValue(idx, row, ve, env)
			if err != nil {
				return truthFalse, err
			}
			pat = pv
		}
		return likeTruth(v, pat, p.CaseSensitive, env.predicateKind(p), windowsCI(p.Collate), p.Escape, env.likeNationalOf(p)), nil
	default:
		rhs := p.Value
		switch r := rhs.(type) {
		case *tds.ValueExpr:
			rv, err := evalValue(idx, row, r, env)
			if err != nil {
				return truthFalse, err
			}
			rhs = rv
		case tds.ColRef:
			j, ok := resolveCol(idx, r.Name)
			if !ok {
				return truthFalse, unknownColumn(idx, r.Name)
			}
			rhs = row[j]
		}
		return compareOperands(env, p, p.Op, v, rhs)
	}
}

// inListTruth is `v IN (list)` for the members of a list written out and the values of a sub-select, each read as SQL Server reads its type beside the left side.
func inListTruth(env *Env, p *tds.Predicate, v any, list []any) (truth, error) {
	if uuidOperandOf(env, p.LeftExpr, p.Column) {
		return guidIn(v, list)
	}
	list, err := timeTextList(env, p, v, list)
	if err != nil {
		return truthFalse, err
	}
	if v, err = subTextLeft(env, p, v, list); err != nil {
		return truthFalse, err
	}
	if v, err = timeNumberLeft(env, p, v, list); err != nil {
		return truthFalse, err
	}
	v = subBinaryLeft(env, p, v, list)
	if list, err = timeNumberList(env, p, v, list); err != nil {
		return truthFalse, err
	}
	v, list, err = numberTextIn(env, p, v, list)
	if err != nil {
		return truthFalse, err
	}
	if t, ok := binaryNationalIn(env, p, v, list); ok {
		return t, nil
	}
	v, list = realIn(env, p, v, binaryWholeList(env, p, v, list))
	left := env.predNational(p)
	return inTruth(v, list, p.CaseSensitive, func(i int) bool { return left || memberNational(env, p, i) }), nil
}

// compareOperands is `v op rhs` for the left side and the right side of p once both are values, read as SQL Server reads their types.
func compareOperands(env *Env, p *tds.Predicate, op tds.Op, v, rhs any) (truth, error) {
	lGUID, rGUID := uuidOperandOf(env, p.LeftExpr, p.Column), false
	switch r := p.Value.(type) {
	case *tds.ValueExpr:
		rGUID = uuidOperandOf(env, r, "")
	case tds.ColRef:
		rGUID = uuidOperandOf(env, nil, r.Name)
	}
	if lGUID || rGUID {
		return guidTruth(op, v, rhs, lGUID, rGUID, guidPartnerName(env, p, lGUID))
	}
	var err error
	if v, rhs, err = moneyTextOperands(env, p, v, rhs); err != nil {
		return truthFalse, err
	}
	if v, rhs, err = timeTextOperands(env, p, v, rhs); err != nil {
		return truthFalse, err
	}
	if v, rhs, err = timeNumberValues(env, sideExpr(p.LeftExpr, p.Column), rightOf(env, p), v, rhs); err != nil {
		return truthFalse, err
	}
	if v, rhs, err = numberTextOperands(env, p, v, rhs); err != nil {
		return truthFalse, err
	}
	v, rhs = binaryNationalOperands(env, p, v, rhs)
	v, rhs = binaryWholeOperands(env, p, v, rhs)
	v, rhs = realOperands(env, p, v, rhs)
	if t, ok := env.orderedTruth(p, op, v, rhs); ok {
		return t, nil
	}
	return cmpTruth(op, v, rhs, p.CaseSensitive, env.predNational(p)), nil
}

// quantifiedTruth is `v op ANY (set)` or `v op ALL (set)` in three-valued logic; an empty set is false for ANY and true for ALL.
func quantifiedTruth(env *Env, p *tds.Predicate, v any, set []any) (truth, error) {
	isAny := p.Op == tds.OpAny
	unknown := false
	for _, m := range set {
		t, err := compareOperands(env, p, p.Cmp, v, m)
		if err != nil {
			return truthFalse, err
		}
		switch {
		case t == truthUnknown:
			unknown = true
		case (t == truthTrue) == isAny:
			return truthOf(isAny), nil
		}
	}
	if unknown {
		return truthUnknown, nil
	}
	return truthOf(!isAny), nil
}

// subValues is the first column of each row a sub-select of IN, ANY, SOME or ALL answers for this row, or the list already read.
func subValues(idx map[string]int, row []any, cols []catalog.Column, p *tds.Predicate, env *Env) ([]any, error) {
	if p.Sub == nil {
		list, _ := p.Value.([]any)
		return list, nil
	}
	sub := env.subFn()
	if sub == nil {
		return nil, errNoSubRunner
	}
	rows, err := sub(row, idx, cols, p.Sub)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(rows))
	for _, r := range rows {
		if len(r) != 1 {
			return nil, OneColumnError()
		}
		out = append(out, r[0])
	}
	return out, nil
}

// Like is T-SQL's LIKE under the default case-insensitive collation, as a catalog procedure reads a name pattern.
func Like(s, pattern string) bool { return likeMatch(s, pattern, false, collNone, false, 0) }

// likeMatch is T-SQL's LIKE (% _ [set] [a-f] [^set], esc before a character makes it literal; 0 for none); a range of an exact collation follows the order kind says, and one of a case-insensitive condition the Windows order, of the characters as they were written, where windows is true.
func likeMatch(s, pattern string, exact bool, kind collKind, windows bool, esc rune) bool {
	var ostr, opat []rune
	if windows && !exact {
		ostr, opat = []rune(s), []rune(pattern)
	}
	if !exact {
		s, pattern = fold.Key(s), fold.Key(pattern)
		if esc >= 'A' && esc <= 'Z' {
			esc += 'a' - 'A'
		}
	}
	str, pat := []rune(s), []rune(pattern)
	si, pi, starP, starS := 0, 0, -1, 0
	for si < len(str) {
		matched := false
		if pi < len(pat) {
			switch c := pat[pi]; {
			case esc != 0 && c == esc:
				if pi+1 >= len(pat) {
					return false // an escape with nothing after it makes the pattern invalid: FALSE
				}
				matched, pi = pat[pi+1] == str[si], pi+2
			case c == '%':
				starP, starS = pi, si
				pi++
				continue
			case c == '_':
				matched, pi = true, pi+1
			case c == '[':
				var rest []rune
				var co rune
				if ostr != nil {
					rest, co = opat[pi:], ostr[si]
				}
				if in, n := likeClass(pat[pi:], str[si], esc, exact, kind, rest, co); n > 0 {
					matched, pi = in, pi+n
				} else {
					matched, pi = str[si] == '[', pi+1
				}
			default:
				matched, pi = c == str[si], pi+1
			}
		}
		if matched {
			si++
			continue
		}
		if starP < 0 {
			return false
		}
		starS++
		si, pi = starS, starP+1
	}
	for pi < len(pat) && pat[pi] == '%' {
		pi++
	}
	return pi == len(pat)
}

// likeClass matches c against the [set] opening p (n its length, 0 if unclosed); esc makes ^ - ] plain members. rest, the same set of the pattern as it was written, and co, the character as it was written, are given where a range reads the Windows order, which tells a capital letter by its code point.
func likeClass(p []rune, c rune, esc rune, exact bool, kind collKind, rest []rune, co rune) (in bool, n int) {
	i := 1
	neg := i < len(p) && p[i] == '^'
	if neg {
		i++
	}
	start := i
	var set, written []rune
	var plain []bool
	for i < len(p) && (p[i] != ']' || i == start) {
		if esc != 0 && p[i] == esc && i+1 < len(p) {
			set, plain = append(set, p[i+1]), append(plain, true)
			if rest != nil {
				written = append(written, rest[i+1])
			}
			i += 2
			continue
		}
		set, plain = append(set, p[i]), append(plain, false)
		if rest != nil {
			written = append(written, rest[i])
		}
		i++
	}
	if i >= len(p) {
		return false, 0
	}
	for k := 0; k < len(set); k++ {
		if k+2 < len(set) && set[k+1] == '-' && !plain[k+1] {
			if rest != nil {
				in = in || inRange(co, written[k], written[k+2], false, kind, true)
			} else {
				in = in || inRange(c, set[k], set[k+2], exact, kind, false)
			}
			k += 2
			continue
		}
		in = in || set[k] == c
	}
	return in != neg, i + 1
}

// inRange is whether c lies from lo to hi: in the Windows order where windows is true (a condition that is not case-sensitive reads it for an nvarchar and under a Windows collation); else, where the condition is not case-sensitive, in the order of the default collation; else by the order of the COLLATE where kind is one, otherwise by code point.
func inRange(c, lo, hi rune, exact bool, kind collKind, windows bool) bool {
	switch {
	case windows:
		return fold.CompareCharCI(c, lo) >= 0 && fold.CompareCharCI(c, hi) <= 0
	case !exact:
		return fold.CompareRune(c, lo) >= 0 && fold.CompareRune(c, hi) <= 0
	case kind == collNone:
		return c >= lo && c <= hi
	}
	return charCompare(c, lo, kind) >= 0 && charCompare(c, hi, kind) <= 0
}

// charCompare orders two characters of a range under the COLLATE kind: as the Windows rules do for a range, otherwise as texts.
func charCompare(a, b rune, kind collKind) int {
	if kind == collDict {
		return fold.CompareChar(a, b)
	}
	return textCompare(string(a), string(b), kind)
}

func satisfies(op tds.Op, c int) bool {
	switch op {
	case tds.OpEq:
		return c == 0
	case tds.OpNe:
		return c != 0
	case tds.OpLt:
		return c < 0
	case tds.OpLe:
		return c <= 0
	case tds.OpGt:
		return c > 0
	case tds.OpGe:
		return c >= 0
	}
	return false
}

func less(idx map[string]int, a, b []any, order []tds.OrderItem, env *Env) bool {
	for _, o := range order {
		i, ok := resolveCol(idx, o.Column)
		if !ok {
			continue
		}
		c := orderCompare(a[i], b[i], o.CaseSensitive, uuidOperandOf(env, nil, o.Column), env.orderKind(o), env.orderNational(o))
		if c == 0 {
			continue
		}
		if o.Desc {
			return c > 0
		}
		return c < 0
	}
	return false
}

// orderCompare orders two sort keys as SQL Server does: NULL before every value, a uniqueidentifier by its bytes as they lie in memory, a pair it cannot compare as equal.
func orderCompare(a, b any, exact, uuid bool, kind collKind, national bool) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	case uuid:
		return strings.Compare(guidOrderKey(toStr(a)), guidOrderKey(toStr(b)))
	}
	if kind != collNone {
		as, aok := a.(string)
		bs, bok := b.(string)
		if aok && bok {
			return textCompare(as, bs, kind)
		}
	}
	c, ok := compareCS(a, b, exact, national)
	if !ok {
		return 0
	}
	return c
}

func compare(a, b any) (int, bool) { return compareCS(a, b, false, false) }

// kindOf is the order rules of a text that is an nvarchar (national) or not.
func kindOf(national bool) fold.Kind {
	if national {
		return fold.National
	}
	return fold.Varchar
}

// compareCS orders two values; strings compare in SQL Server's default order, as an nvarchar's where national, unless exact.
func compareCS(a, b any, exact, national bool) (int, bool) {
	if a == nil || b == nil {
		return 0, false
	}
	if c, ok, handled := cmpBinary(a, b); handled {
		return c, ok
	}
	if x, y, ok := bitBesideNumber(a, b); ok {
		return compareCS(x, y, exact, national)
	}
	if _, ok := a.(bool); ok || isBoolType(b) { // bit compared to a string coerces both to bit
		ab, aok := boolish(a)
		bb, bok := boolish(b)
		if aok && bok {
			return cmpBool(ab, bb), true
		}
	}
	if c, ok := cmpDecimal(a, b); ok {
		return c, true
	}
	switch av := a.(type) {
	case int64:
		switch bv := b.(type) {
		case int64:
			return cmpInt(av, bv), true
		case float64:
			return cmpFloat(float64(av), bv), true
		}
	case float64:
		switch bv := b.(type) {
		case int64:
			return cmpFloat(av, float64(bv)), true
		case float64:
			return cmpFloat(av, bv), true
		}
	case string:
		if bv, ok := b.(string); ok {
			if exact {
				return strings.Compare(fold.Pad(av), fold.Pad(bv)), true
			}
			return fold.CompareKind(av, bv, kindOf(national)), true
		}
	case bool:
		if bv, ok := b.(bool); ok {
			switch {
			case av == bv:
				return 0, true
			case !av:
				return -1, true
			default:
				return 1, true
			}
		}
	case time.Time:
		if bv, ok := b.(time.Time); ok {
			switch {
			case av.Before(bv):
				return -1, true
			case av.After(bv):
				return 1, true
			default:
				return 0, true
			}
		}
	}
	// SQL Server converts the lower-precedence operand; it does not compare the two as text.
	// Formatting both with %v and comparing the strings returned a CONFIDENT wrong answer:
	// "99.50" sorts after "100", so `amount > 100` matched a row holding 99.50.
	if c, ok := compareCoerced(a, b, exact); ok {
		return c, true
	}
	// Unorderable. The WHERE path reads this as UNKNOWN and drops the row, and ORDER BY treats it
	// as a tie - the same handling NULL already gets, and far better than inventing an order.
	return 0, false
}

// compareCoerced applies the implicit conversions SQL Server would, and reports whether the pair
// could be ordered at all.
func compareCoerced(a, b any, exact bool) (int, bool) {
	// number vs text: the text converts to the number, and fails the comparison if it cannot.
	if af, ok := toFloatOk(a); ok {
		if s, ok := b.(string); ok {
			if bf, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
				return cmpFloat(af, bf), true
			}
			return 0, false
		}
	}
	if bf, ok := toFloatOk(b); ok {
		if s, ok := a.(string); ok {
			if af, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
				return cmpFloat(af, bf), true
			}
			return 0, false
		}
	}
	// datetime vs text: same direction, the text converts.
	if at, ok := a.(time.Time); ok {
		if s, ok := b.(string); ok {
			if bt, ok := parseCompareTime(s); ok {
				return cmpTime(at, bt), true
			}
			return 0, false
		}
	}
	if bt, ok := b.(time.Time); ok {
		if s, ok := a.(string); ok {
			if at, ok := parseCompareTime(s); ok {
				return cmpTime(at, bt), true
			}
			return 0, false
		}
	}
	return 0, false
}

func cmpTime(a, b time.Time) int {
	switch {
	case a.Before(b):
		return -1
	case a.After(b):
		return 1
	default:
		return 0
	}
}

// parseCompareTime reads text as SQL Server's implicit conversion does (mdy), so '01/01/2025' compares as a date.
func parseCompareTime(s string) (time.Time, bool) { return sqlvalue.ParseDate(s, sqlvalue.NoStyle) }

func isBoolType(v any) bool { _, ok := v.(bool); return ok }

// bitBesideNumber reads the bit of a bit beside a number as 0 or 1: SQL Server converts the bit to the number's type, which has the higher precedence.
func bitBesideNumber(a, b any) (any, any, bool) {
	if x, ok := a.(bool); ok && isWholeOrFractional(b) {
		return bitValue(x), b, true
	}
	if y, ok := b.(bool); ok && isWholeOrFractional(a) {
		return a, bitValue(y), true
	}
	return a, b, false
}

func isWholeOrFractional(v any) bool {
	switch v.(type) {
	case int64, float64, sqlvalue.Decimal:
		return true
	}
	return false
}

func bitValue(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func boolish(v any) (bool, bool) {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return x.Sign() != 0, true
	case bool:
		return x, true
	case int64:
		return x != 0, true
	case float64:
		return x != 0, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true":
			return true, true
		case "0", "false":
			return false, true
		}
	}
	return false, false
}

func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	default:
		return 1
	}
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// PageRows applies the TOP and the OFFSET ... FETCH of q to rows a backend answered without them.
func PageRows(rows tds.Rows, q *tds.Query) (tds.Rows, error) {
	if !q.LimitTop && q.Limit == 0 && q.Offset == 0 {
		return rows, nil
	}
	defer rows.Close()
	var data [][]any
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			return nil, err
		}
		data = append(data, append([]any(nil), v...))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &memRows{cols: rows.Columns(), data: paginate(data, q.Offset, effLimit(q, len(data)))}, nil
}

type memRows struct {
	cols []catalog.Column
	data [][]any
	pos  int
}

func (r *memRows) Columns() []catalog.Column { return r.cols }

func (r *memRows) Next() bool {
	if r.pos >= len(r.data) {
		return false
	}
	r.pos++
	return true
}

func (r *memRows) Len() int               { return len(r.data) }
func (r *memRows) Values() ([]any, error) { return r.data[r.pos-1], nil }
func (r *memRows) Err() error             { return nil }
func (r *memRows) Close() error           { return nil }

// unknownColumn is the error for a column the rows do not carry: Msg 4104 for a qualifier no column of a join carries, else Msg 207 for the name.
func unknownColumn(idx map[string]int, name string) error {
	if qual := bareName(qualifierOf(name)); qual != "" {
		qualified, known := false, false
		for k := range idx {
			if q := bareName(qualifierOf(k)); q != "" {
				qualified = true
				known = known || strings.EqualFold(q, qual)
			}
		}
		if qualified && !known {
			return &sqlError{4104, "The multi-part identifier \"" + name + "\" could not be bound."}
		}
	}
	return nameError(name)
}

// nameError is Msg 207 for a column no source has, and Msg 137 for a variable the batch never declared.
func nameError(name string) error {
	if strings.HasPrefix(name, "@") {
		return &sqlError{137, "Must declare the scalar variable \"" + name + "\"."}
	}
	return &sqlError{207, "Invalid column name '" + bareName(name) + "'."}
}

// setOrderByOutput names each ORDER BY term of a set operation that reads a source column of the first SELECT by the output column that carries it.
func setOrderByOutput(q *tds.Query, env *Env, cols []catalog.Column) *tds.Query {
	idx := indexCols(cols)
	var order []tds.OrderItem
	for i, o := range q.OrderBy {
		if o.Expr != nil || o.Ordinal > 0 || o.Column == "" {
			continue
		}
		if _, ok := resolveCol(idx, o.Column); ok {
			continue
		}
		if at := env.setFromFirst(o.Column); at >= 0 && at < len(cols) {
			if order == nil {
				order = append([]tds.OrderItem(nil), q.OrderBy...)
			}
			order[i].Column = cols[at].Name
		}
	}
	if order == nil {
		return q
	}
	out := *q
	out.OrderBy = order
	return &out
}

// evaluateOnce replaces an ORDER BY expression that reads no column by its value, which SQL Server reads once for the statement and not for each row (RAND()).
func evaluateOnce(order []tds.OrderItem, idx map[string]int, env *Env) []tds.OrderItem {
	var out []tds.OrderItem
	for k, o := range order {
		if o.Expr == nil || containsAggOrSubquery(o.Expr) || walkCols(o.Expr, func(string) bool { return true }) {
			continue
		}
		v, err := evalValue(idx, nil, o.Expr, env)
		if err != nil {
			continue
		}
		if out == nil {
			out = append([]tds.OrderItem(nil), order...)
		}
		out[k].Expr = &tds.ValueExpr{Kind: tds.ValLit, Lit: v, Bound: true}
	}
	if out == nil {
		return order
	}
	return out
}

// RowsLen is the number of rows a result holds, false for one that does not know it before it is read.
func RowsLen(r tds.Rows) (int, bool) {
	l, ok := r.(interface{ Len() int })
	if !ok {
		return 0, false
	}
	return l.Len(), true
}
