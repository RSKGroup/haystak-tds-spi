// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/collate"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/infoschema"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Query runs a T-SQL batch (one or more ';'-separated statements) and returns the last
// result set. This is the entry point the wire calls.
func Query(ctx context.Context, b tds.Backend, sql string) (tds.Rows, error) {
	rows, _, err := Exec(ctx, b, sql)
	return rows, err
}

// Exec runs a batch and returns the last result set, or rows-affected (>=0) for a write/DDL.
func Exec(ctx context.Context, b tds.Backend, sql string) (tds.Rows, int64, error) {
	return execMode(ctx, b, sql, false)
}

// execMode is Exec, answering the rows before the one that fails when stream is set.
func execMode(ctx context.Context, b tds.Backend, sql string, stream bool) (tds.Rows, int64, error) {
	s := NewSession(b, currentDB(ctx))
	s.stream = stream
	s.ansiWarnOff, _ = ctx.Value(arithKey{}).(bool) // a statement run for another carries its session's setting
	rs, aff, _, err := s.Exec(ctx, sql)
	return rs, aff, err
}

// undeclaredVariable is the table variable a statement writes to that no DECLARE made: SQL Server says so before it looks for a table of that name.
func undeclaredVariable(stmt *tds.WriteStmt) string {
	switch {
	case stmt.Insert != nil && strings.HasPrefix(stmt.Insert.Table, "@"):
		return stmt.Insert.Table
	case stmt.Update != nil && strings.HasPrefix(stmt.Update.Table, "@"):
		return stmt.Update.Table
	case stmt.Delete != nil && strings.HasPrefix(stmt.Delete.Table, "@"):
		return stmt.Delete.Table
	}
	return ""
}

// dropEach is DROP TABLE a, b, c: each name goes in order through the one-table DROP, and a name that is not there does not stop the ones after it; the first error is the statement's.
func dropEach(ctx context.Context, b tds.Backend, names []string) (int64, bool, error) {
	var first error
	for _, n := range names {
		if _, _, err := execWrite(ctx, b, "DROP TABLE "+n); err != nil && first == nil {
			first = err
		}
	}
	return ddlDone, true, first
}

func execWrite(ctx context.Context, b tds.Backend, sql string) (int64, bool, error) {
	return execWriteSets(ctx, b, sql, nil)
}

// execWriteSets is execWrite that also hands back through sets the result sets a write sends: the messages of a backend that has something to say, and the rows of an OUTPUT clause.
func execWriteSets(ctx context.Context, b tds.Backend, sql string, sets *tds.Rows) (int64, bool, error) {
	if names, ok := tsql.DropTableList(sql); ok && len(names) > 1 {
		return dropEach(ctx, b, names)
	}
	keyed, _ := b.(tds.KeyedWriter)
	parse := tsql.ParseWrite
	if keyed != nil {
		parse = tsql.ParseWriteKeyed
	}
	stmt, isWrite, err := parse(sql)
	if !isWrite {
		return 0, false, nil
	}
	if err != nil {
		return 0, true, err
	}
	if name := undeclaredVariable(stmt); name != "" {
		return 0, true, exec.UndeclaredVariableError(name)
	}
	if s := tempStoreFrom(ctx); s != nil {
		switch {
		case stmt.CreateTable != nil && isTempName(stmt.CreateTable.Name):
			t := stmt.CreateTable
			name := strings.Trim(t.Name, "[]\"")
			if s.exists(name) {
				if strings.HasPrefix(name, "#@") {
					return -1, true, nil // a table variable declared in a loop is the one table
				}
				return 0, true, nameTaken(name, false)
			}
			def, ok := tempColumns(sql)
			if ok {
				if err := def.refusal(ctx, b, s, strings.HasPrefix(normTemp(t.Name), "#@")); err != nil {
					return 0, true, err
				}
				t = &catalog.Table{Name: t.Name, Columns: def.cols}
			}
			s.create(t, def)
			if strings.HasPrefix(name, "#@") {
				return -1, true, nil // a DECLARE of a table variable leaves @@ROWCOUNT as it was
			}
			return ddlDone, true, nil
		case stmt.DropTable != "" && isTempName(stmt.DropTable):
			if !s.drop(stmt.DropTable) {
				name := strings.Trim(stmt.DropTable, "[]\"")
				return 0, true, &numberedError{3701, "Cannot drop the table '" + name + "', because it does not exist or you do not have permission."}
			}
			return ddlDone, true, nil
		case stmt.Insert != nil && isTempName(stmt.Insert.Table):
			n, err := s.insertRows(ctx, b, stmt.Insert.Table, stmt.Insert.Columns, stmt.Insert.Rows)
			return n, true, err
		}
	}
	if keyed != nil {
		nameDatabase(ctx, stmt)
	}
	switch {
	case stmt.Insert != nil:
		w, ok := b.(tds.Writer)
		if !ok {
			return 0, true, tds.ErrUnsupported
		}
		if len(stmt.Insert.Output) > 0 && keyed == nil {
			return 0, true, fmt.Errorf("OUTPUT is not supported by this backend: %w", tds.ErrUnsupported)
		}
		wctx, end := whileWriting(ctx)
		res, err := w.Insert(wctx, stmt.Insert)
		end()
		return answerWrite(ctx, b, sql, res, err, sets)
	case stmt.Update != nil && keyed != nil:
		res, err := keyedWrite(ctx, b, keyed, sql, stmt.Update.Database, stmt.Update.Schema, stmt.Update.Table, func(keys tds.Rows) (tds.Result, error) {
			wctx, end := whileWriting(ctx)
			defer end()
			return keyed.UpdateKeys(wctx, stmt.Update, keys)
		})
		return answerWrite(ctx, b, sql, res, err, sets)
	case stmt.Delete != nil && keyed != nil:
		res, err := keyedWrite(ctx, b, keyed, sql, stmt.Delete.Database, stmt.Delete.Schema, stmt.Delete.Table, func(keys tds.Rows) (tds.Result, error) {
			wctx, end := whileWriting(ctx)
			defer end()
			return keyed.DeleteKeys(wctx, stmt.Delete, keys)
		})
		return answerWrite(ctx, b, sql, res, err, sets)
	case stmt.Update != nil:
		w, ok := b.(tds.Writer)
		if !ok {
			return 0, true, tds.ErrUnsupported
		}
		wctx, end := whileWriting(ctx)
		res, err := w.Update(wctx, stmt.Update)
		end()
		return answerWrite(ctx, b, sql, res, err, sets)
	case stmt.Delete != nil:
		w, ok := b.(tds.Writer)
		if !ok {
			return 0, true, tds.ErrUnsupported
		}
		wctx, end := whileWriting(ctx)
		res, err := w.Delete(wctx, stmt.Delete)
		end()
		return answerWrite(ctx, b, sql, res, err, sets)
	case stmt.CreateTable != nil:
		d, ok := b.(tds.DDL)
		if !ok {
			return 0, true, tds.ErrUnsupported
		}
		return ddlDone, true, d.CreateTable(ctx, stmt.CreateTable)
	case stmt.Alter != nil:
		d, ok := b.(tds.DDL)
		if !ok {
			return 0, true, tds.ErrUnsupported
		}
		return ddlDone, true, d.AlterTable(ctx, stmt.Alter)
	case stmt.DropTable != "":
		d, ok := b.(tds.DDL)
		if !ok {
			return 0, true, tds.ErrUnsupported
		}
		return ddlDone, true, d.DropTable(ctx, stmt.DropTable)
	case stmt.CreateDB != "":
		d, ok := b.(tds.DatabaseDDL)
		if !ok {
			return 0, true, tds.ErrUnsupported
		}
		return ddlDone, true, d.CreateDatabase(ctx, stmt.CreateDB)
	case stmt.DropDB != "":
		d, ok := b.(tds.DatabaseDDL)
		if !ok {
			return 0, true, tds.ErrUnsupported
		}
		return ddlDone, true, d.DropDatabase(ctx, stmt.DropDB)
	}
	return 0, false, nil
}

// nameDatabase gives a write that names no database the one the session is in, for a backend that takes writes by key and has no session of its own to ask.
func nameDatabase(ctx context.Context, stmt *tds.WriteStmt) {
	db := currentDB(ctx)
	switch {
	case stmt.Insert != nil && stmt.Insert.Database == "":
		stmt.Insert.Database = db
	case stmt.Update != nil && stmt.Update.Database == "":
		stmt.Update.Database = db
	case stmt.Delete != nil && stmt.Delete.Database == "":
		stmt.Delete.Database = db
	}
}

func queryOne(ctx context.Context, b tds.Backend, sql string) (tds.Rows, int64, error) {
	if describing(ctx) && writesUnderDescribe(sql) {
		return nil, -1, nil
	}
	if handled, err := execTempDDL(ctx, b, sql); handled {
		return nil, -1, err
	}
	if handled, err := dropIfExists(ctx, b, sql); handled {
		return nil, ddlDone, err
	}
	if handled, err := dropPlain(ctx, b, sql); handled {
		return nil, ddlDone, err
	}
	if handled, affected, err := execSelectInto(ctx, b, sql); handled {
		return nil, affected, err
	}
	db := currentDB(ctx)
	if rs, handled, err := probe(sql, db, currentSPID(ctx), probeReaders{rowCountReader(ctx), lastErrorReader(ctx), tranCountReader(ctx)}); handled {
		return rs, -1, err
	}
	if rs, handled, err := execProc(ctx, b, sql); handled {
		return rs, -1, err
	}
	if handled, err := handleRoutineDDL(ctx, b, sql); handled {
		return nil, ddlDone, err
	}
	if handled, affected, rs, err := execTempInsertSource(ctx, b, sql); handled {
		if rs != nil {
			return rs, -1, err
		}
		return nil, affected, err
	}
	if handled, affected, rs, err := execTempModify(ctx, b, sql); handled {
		if rs != nil {
			return rs, -1, err
		}
		return nil, affected, err
	}
	var sets tds.Rows
	if affected, isWrite, err := execWriteSets(ctx, b, sql, &sets); isWrite {
		return sets, affected, err
	}
	rs, err := selectQuery(ctx, b, sql)
	return rs, -1, err
}

// selectQuery runs a SELECT as the parser reads it: the part of a statement that is a query and nothing else.
func selectQuery(ctx context.Context, b tds.Backend, sql string) (tds.Rows, error) {
	q, err := tsql.Parse(sql)
	if err != nil {
		return nil, err
	}
	return runMatch(ctx, b, q, func() *tds.Query {
		again, perr := tsql.Parse(sql)
		if perr != nil {
			return nil
		}
		return again
	})
}

// runMatch runs a parsed query as the session's SELECT; again parses the same text afresh for the errors that name every name a statement lacks.
func runMatch(ctx context.Context, b tds.Backend, q *tds.Query, again func() *tds.Query) (tds.Rows, error) {
	db := currentDB(ctx)
	named := databaseSlot(ctx, b)
	prepareQuery(q, db, named)
	if describing(ctx) {
		ctx = context.WithValue(ctx, probeKey{}, true)
	}
	ctx = context.WithValue(ctx, statementQueryKey{}, q)
	ctx = withRecursion(ctx, q.MaxRecursion)
	if on, _ := ctx.Value(streamKey{}).(bool); on {
		ctx = context.WithValue(ctx, topKey{}, q)
	}
	ctx = withSchemaCache(ctx) // per-statement memo: repeated catalog introspection (APPLY/correlated subqueries over sys.*) derives the schema once
	fresh := func() *tds.Query {
		next := again()
		if next == nil {
			return nil
		}
		prepareQuery(next, db, named)
		return next
	}
	if len(unreachable(q)) > 0 {
		if err := allNameErrors(ctx, b, fresh); err != nil {
			return nil, err
		}
	}
	if col := unboundOuterName(q); col != "" {
		return nil, exec.UnboundNameError(col)
	}
	rs, err := runTop(ctx, b, q)
	if err != nil && exec.IsNameError(err) {
		if all := allNameErrors(ctx, b, fresh); all != nil {
			err = all
		}
	}
	if st := recursionFrom(ctx); err == nil && st.pending != nil {
		rs, err = afterRows(rs, st.pending)
	}
	return rs, err
}

// prepareQuery puts the session's database in the query and the WITH names in scope of every query nested in it.
func prepareQuery(q *tds.Query, db string, named func(string) (string, bool)) {
	applyDatabases(q, db, named)
	for name, body := range q.CTEs {
		scope := q.CTEs
		// A recursive CTE's own name must reach its recursive arm as the working table, not the definition.
		if isRecursiveCTE(body, name) {
			scope = make(map[string]*tds.Query, len(q.CTEs))
			for k, v := range q.CTEs {
				if k != name {
					scope[k] = v
				}
			}
		}
		inheritCTEs(body, scope)
	}
	inheritCTEs(q, nil)
}

func unionRun(ctx context.Context, b tds.Backend, head *tds.Query) (tds.Rows, error) {
	var arms []*tds.Query
	var ops []tds.SetOp
	for a := head; a != nil; a = a.Union {
		arms = append(arms, a)
		if a.Union != nil {
			ops = append(ops, a.SetOp)
		}
	}
	// ORDER BY and OFFSET ... FETCH after the last SELECT order and page the whole result; a TOP stays
	// with the SELECT it was written in.
	last := arms[len(arms)-1]
	order, offset := last.OrderBy, last.Offset
	limit, percent := 0, false
	if !last.LimitTop {
		limit, percent = last.Limit, last.LimitPercent
	}

	armCols := make([][]catalog.Column, len(arms))
	armSel := make([][]tds.SelectItem, len(arms))
	armCarry := make([][]tds.SelectItem, len(arms)) // the select items with the COLLATE each takes from a derived table it reads, which the set operation reads the COLLATE of its columns from
	armRows := make([][][]any, len(arms))
	for i, a := range arms {
		arm := *a
		// The parser hangs WITH on the first arm only, so a later arm naming a CTE must inherit them.
		if arm.CTEs == nil {
			arm.CTEs = head.CTEs
		}
		arm.Union = nil
		arm.OrderBy = nil
		arm.Offset = 0
		if !arm.LimitTop {
			arm.Limit, arm.LimitPercent = 0, false
		}
		rs, err := runParsed(ctx, b, &arm)
		if err != nil {
			return nil, err
		}
		cols, data, err := materialize(rs)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			if err := exec.CheckArmCount(len(armCols[0]), len(cols)); err != nil {
				return nil, err
			}
		}
		armCols[i], armSel[i], armRows[i] = cols, arm.Select, data
		armCarry[i] = collate.Carrying(&arm)
		if st := recursionFrom(ctx); st != nil && st.pending != nil && !probing(ctx) {
			if !concatenation(ops, order, offset, limit, percent) {
				return nil, st.pending
			}
			// UNION ALL sends the rows of each arm as it reads them: an arm that ran into the limit ends the answer.
			arms, ops = arms[:i+1], ops[:i]
			armCols, armSel, armRows, armCarry = armCols[:i+1], armSel[:i+1], armRows[:i+1], armCarry[:i+1]
			break
		}
	}
	if err := exec.UnionConflict(armCols, armCarry, ops); err != nil {
		return nil, err
	}
	armCols, err := exec.UnionGUIDs(armCols, armSel, armRows)
	if err != nil {
		return nil, err
	}
	outCols, err := exec.UnionDecimals(armCols, armSel, armRows)
	if err != nil {
		return nil, err
	}
	if outCols, err = exec.UnionTimes(outCols, armCols, armSel, armRows); err != nil {
		return nil, err
	}
	for j := range outCols {
		outCols[j].Type.NonNull = setNonNull(armCols, ops, j)
		for _, ac := range armCols {
			if j < len(ac) && ac[j].Type.Nullable {
				outCols[j].Type.Nullable = true
			}
		}
	}
	labels := exec.UnionLabels(armCols, armCarry)
	result := combineSetOps(armRows, ops, exec.LabelsExact(labels), nationalArms(armCols))
	var sources []catalog.Column
	if len(order) > 0 {
		sources = firstArmSources(ctx, b, arms[0], head)
	}
	return exec.ApplySetFrom(outCols, result, &tds.Query{OrderBy: order, Limit: limit, LimitPercent: percent, Offset: offset}, arms[0], sources, labels)
}

// firstArmSources are the columns the first SELECT of a set operation reads from its source, or nil where they cannot be told.
func firstArmSources(ctx context.Context, b tds.Backend, first, head *tds.Query) []catalog.Column {
	src := *first
	src.Union, src.OrderBy, src.Offset = nil, nil, 0
	src.Select, src.Distinct, src.GroupBy, src.GroupExprs, src.GroupingSets, src.Having = nil, false, nil, nil, nil, nil
	src.LimitTop, src.Limit, src.LimitPercent = true, 0, false
	if src.CTEs == nil {
		src.CTEs = head.CTEs
	}
	rs, err := runParsed(context.WithValue(ctx, probeKey{}, true), b, &src)
	if err != nil {
		return nil
	}
	defer rs.Close()
	return append([]catalog.Column{}, rs.Columns()...)
}

func concatenation(ops []tds.SetOp, order []tds.OrderItem, offset, limit int, percent bool) bool {
	for _, op := range ops {
		if op != tds.SetUnionAll {
			return false
		}
	}
	return len(order) == 0 && offset == 0 && limit == 0 && !percent
}

// setNonNull is whether column j of a set operation is described NOT NULL: an INTERSECT is when either side is, an EXCEPT when its left side is, and a UNION or a UNION ALL when both are; INTERSECT binds first.
func setNonNull(armCols [][]catalog.Column, ops []tds.SetOp, j int) bool {
	nn := func(i int) bool { return armCols[i][j].Type.NonNull }
	terms := []bool{nn(0)}
	var outer []tds.SetOp
	for i, op := range ops {
		if op == tds.SetIntersect {
			terms[len(terms)-1] = terms[len(terms)-1] || nn(i+1)
			continue
		}
		terms = append(terms, nn(i+1))
		outer = append(outer, op)
	}
	result := terms[0]
	for i, op := range outer {
		if op != tds.SetExcept {
			result = result && terms[i+1]
		}
	}
	return result
}

// combineSetOps applies SQL Server's precedence: INTERSECT binds first, then UNION, UNION ALL and EXCEPT
// left to right. Each operator removes duplicates from its own result only, so the rows a UNION ALL
// appends to a UNION keep their duplicates.
func combineSetOps(armRows [][][]any, ops []tds.SetOp, exact, national []bool) [][]any {
	terms := [][][]any{armRows[0]}
	var outer []tds.SetOp
	for i, op := range ops {
		if op == tds.SetIntersect {
			terms[len(terms)-1] = intersectRows(terms[len(terms)-1], armRows[i+1], exact, national)
			continue
		}
		terms = append(terms, armRows[i+1])
		outer = append(outer, op)
	}
	result := terms[0]
	for i, op := range outer {
		switch op {
		case tds.SetExcept:
			result = exceptRows(result, terms[i+1], exact, national)
		case tds.SetUnion:
			result = distinctRows(append(append([][]any{}, result...), terms[i+1]...), exact, national)
		default:
			result = append(append([][]any{}, result...), terms[i+1]...)
		}
	}
	return result
}

func distinctRows(rows [][]any, exact, national []bool) [][]any {
	seen := make(map[string]bool, len(rows))
	out := rows[:0:0]
	for _, r := range rows {
		k := rowKey(r, exact, national)
		if !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}

func intersectRows(a, b [][]any, exact, national []bool) [][]any {
	in := map[string]bool{}
	for _, r := range b {
		in[rowKey(r, exact, national)] = true
	}
	seen := map[string]bool{}
	var out [][]any
	for _, r := range a {
		k := rowKey(r, exact, national)
		if in[k] && !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}

func exceptRows(a, b [][]any, exact, national []bool) [][]any {
	in := map[string]bool{}
	for _, r := range b {
		in[rowKey(r, exact, national)] = true
	}
	seen := map[string]bool{}
	var out [][]any
	for _, r := range a {
		k := rowKey(r, exact, national)
		if !in[k] && !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}

func rowKey(r []any, exact, national []bool) string { return fold.RowKeyKinds(r, exact, national) }

// nationalArms is for each column whether any arm of a set operation reads it as an nvarchar, the type SQL Server gives the column of the answer.
func nationalArms(armCols [][]catalog.Column) []bool {
	var out []bool
	for _, cols := range armCols {
		for j, n := range exec.NationalCols(cols) {
			if !n {
				continue
			}
			if out == nil {
				out = make([]bool, len(cols))
			}
			if j < len(out) {
				out[j] = true
			}
		}
	}
	return out
}

func runBlock(ctx context.Context, b tds.Backend, q *tds.Query) (tds.Rows, error) {
	if q.For != nil {
		return runFor(ctx, b, q)
	}
	// A set operation nested in a CTE body or derived table reaches here, not Query; without this every
	// arm after the first was silently dropped.
	if q.Union != nil {
		return unionRun(ctx, b, q)
	}
	if err := exec.StarSourceError(q, &exec.Env{CurrentDB: currentDB(ctx)}); err != nil {
		return nil, err
	}
	readLegacyViews(ctx, b, q)
	if q.LimitExpr != nil {
		from := q
		var err error
		if q, err = resolveLimit(ctx, b, q); err != nil {
			return nil, err
		}
		if ctx.Value(topKey{}) == from {
			ctx = context.WithValue(ctx, topKey{}, q)
		}
	}
	if probing(ctx) && (!q.LimitTop || q.Limit != 0) {
		c := *q
		c.Limit, c.LimitTop, c.LimitPercent, c.Offset = 0, true, false, 0
		q = &c
	}
	q = withSubAggregate(q)
	if err := resolveStatementSubqueries(ctx, b, q); err != nil {
		return nil, err
	}
	if isTempName(q.Table) && q.FromSub == nil && len(q.Joins) == 0 {
		if s := tempStoreFrom(ctx); s != nil {
			return runTempQuery(ctx, b, s, q)
		}
	}
	if q.CTEs != nil && q.Table != "" && !qualified(q.Schema, q.Written, q.Table) {
		if key, cte, ok := cteNamed(q.CTEs, q.Table); ok {
			noteCTERead(ctx, q.Table)
			if isRecursiveCTE(cte, q.Table) {
				cols, data, err := runRecursiveCTE(ctx, b, q.Table, cte)
				if err != nil {
					return nil, err
				}
				if len(q.Joins) > 0 {
					rest := *q
					rest.CTEs = make(map[string]*tds.Query, len(q.CTEs))
					for k, v := range q.CTEs {
						if k != key {
							rest.CTEs[k] = v
						}
					}
					return runParsed(ctx, &cteOverlay{real: b, name: q.Table, cols: cols, rows: data}, &rest)
				}
				return exec.ApplyWith(cols, data, q, subEnv(ctx, b, q, false))
			}
			sub := *cte
			sub.CTEs = q.CTEs
			q2 := *q
			q2.FromSub = &sub
			if q2.FromAlias == "" {
				q2.FromAlias = q.Table
			}
			q2.Table = ""
			return runParsed(ctx, b, &q2)
		}
	}
	if strings.EqualFold(q.Schema, "INFORMATION_SCHEMA") && len(q.Joins) == 0 {
		if q.Database == "" {
			q.Database = currentDB(ctx)
		}
		schema, dbs, err := introspectSchema(ctx, b, q)
		if err != nil {
			return nil, err
		}
		rows, handled, err := infoschema.ResolveInCatalog(schema, listRoutines(ctx, b, q.Database), q, subEnv(ctx, b, q, false), sessionCatalog(dbs, q.Database), viewColumnReader(ctx, b, q.Database))
		if err != nil {
			return nil, err
		}
		if handled {
			return rows, nil
		}
	}

	if strings.EqualFold(q.Schema, "sys") && len(q.Joins) == 0 {
		if q.Database == "" && !isDatabaseList(q.Table) {
			q.Database = currentDB(ctx)
		}
		var schema catalog.Schema
		var dbs []string
		var ro map[string]bool
		var rts []*tds.Routine
		switch {
		case isDatabaseList(q.Table): // needs only db names, never per-db structure
			var err error
			if dbs, err = databaseNames(ctx, b); err != nil {
				return nil, err
			}
			if ro, err = readOnlyDatabases(ctx, b); err != nil {
				return nil, err
			}
		case !isRuntimeDMV(q.Table): // runtime DMVs don't depend on the db schema; skip the costly introspection
			var err error
			if schema, dbs, err = introspectSchema(ctx, b, q); err != nil {
				return nil, err
			}
			rts = listRoutines(ctx, b, q.Database)
		}
		rows, handled, err := sysviews.ResolveModes(schema, rts, dbs, ro, principalOf(ctx), sessionOf(ctx), currentSPID(ctx), q, subEnv(ctx, b, q, false), viewColumnReader(ctx, b, q.Database))
		if err != nil {
			return nil, err
		}
		if handled {
			return rows, nil
		}
	}

	if err := unknownSchemas(ctx, b, q); err != nil {
		return nil, err
	}

	if q.Pivot != nil || q.Unpivot != nil {
		return runPivot(ctx, b, q)
	}

	if len(q.Joins) > 0 {
		var err error
		if q, err = expandJoinedViews(ctx, b, q); err != nil {
			return nil, err
		}
	}

	if q.Table != "" && len(q.Joins) == 0 && q.FromSub == nil && !isSystemSchema(q.Schema) {
		if rs, handled, err := expandViewIfAny(ctx, b, q); handled {
			return rs, err
		}
	}

	if q.FromSub != nil && len(q.Joins) == 0 {
		cols, data, err := sourceRows(ctx, b, q, q.FromSub, func() sourceFilter { return whereFilter(q) })
		if err != nil {
			return nil, err
		}
		env := subEnv(ctx, b, q, false)
		env.SrcLabels = derivedLabels(q.FromSub, cols)
		return exec.ApplyWith(cols, data, q, env)
	}

	if q.FromFunc != nil && len(q.Joins) == 0 {
		cols, data, err := exec.EvalTableFunc(q.FromFunc.Name, q.FromFunc.Args)
		if err != nil {
			return nil, err
		}
		return exec.ApplyWith(cols, data, q, subEnv(ctx, b, q, false))
	}

	if q.Table == "" && len(q.Joins) == 0 {
		return exec.ApplyWith(nil, [][]any{{}}, q, subEnv(ctx, b, q, false))
	}

	caps := b.Capabilities()
	if caps.FullQuery {
		if qe, ok := b.(tds.QueryExecutor); ok {
			rs, err := qe.ExecuteQuery(ctx, q)
			return rs, noTable(err, q)
		}
	}
	pushAgg := caps.Aggregate && !q.WithTies && !probing(ctx) && len(q.Joins) == 0 && q.FromSub == nil && len(q.GroupingSets) == 0 && len(q.GroupExprs) == 0 && !exec.HasDistinctAgg(q) && exec.IsAggregate(q)
	if pushAgg {
		var err error
		if pushAgg, err = exec.PushableOrderBy(q); err != nil {
			return nil, err
		}
	}
	if pushAgg {
		if agg, ok := b.(tds.Aggregator); ok {
			rows, err := agg.Aggregate(ctx, q)
			if err == nil {
				return exec.PageRows(rows, q)
			}
			if !errors.Is(err, tds.ErrAggregateUnsupported) {
				return nil, noTable(err, q)
			}
		}
	}
	if caps.Pushdown {
		if sc, ok := b.(tds.Scanner); ok {
			if len(q.Joins) > 0 {
				return joinQuery(ctx, b, q)
			}
			raw, err := sc.Scan(ctx, q)
			if err != nil {
				return nil, noTable(err, q)
			}
			var cols []catalog.Column
			var data [][]any
			if q.LimitTop && q.Limit == 0 {
				cols = raw.Columns()
				raw.Close()
			} else if cols, data, err = materialize(raw); err != nil {
				return nil, err
			}
			return exec.ApplyWith(cols, data, q, subEnv(ctx, b, q, false))
		}
	}
	return nil, fmt.Errorf("engine: backend cannot answer query for %q", q.Table)
}

// resolveStatementSubqueries runs the sub-selects of q that read nothing of q's own sources, once, and leaves the correlated ones to exec's per-row runner.
func resolveStatementSubqueries(ctx context.Context, b tds.Backend, q *tds.Query) error {
	// Every source of q, joined ones included, can be read by a correlated subquery.
	quals := sourceQuals(q, false)
	ctx = context.WithValue(ctx, enclosingKey{}, q)
	if err := resolveSubqueries(ctx, b, q.Where, quals); err != nil {
		return err
	}
	if err := resolveSubqueries(ctx, b, q.Having, quals); err != nil {
		return err
	}
	for _, j := range q.Joins {
		if err := resolveSubqueries(ctx, b, j.On, quals); err != nil {
			return err
		}
	}
	foldLikePatterns(q.Where)
	for _, it := range q.Select {
		if it.Expr != nil {
			if err := resolveValueSubqueries(ctx, b, it.Expr, quals); err != nil {
				return err
			}
		}
		if it.Window != nil {
			if err := resolveWindowSubqueries(ctx, b, it.Window, quals); err != nil {
				return err
			}
		}
	}
	return nil
}

// resolveWindowSubqueries runs the uncorrelated sub-selects among the arguments of a window function once, where LAG and LEAD would run them for every row.
func resolveWindowSubqueries(ctx context.Context, b tds.Backend, w *tds.WindowSpec, quals map[string]bool) error {
	for _, a := range w.Args {
		if err := resolveValueSubqueries(ctx, b, a, quals); err != nil {
			return err
		}
	}
	return nil
}

// resolveLimit is q with the count of its TOP (expression) read into Limit.
func resolveLimit(ctx context.Context, b tds.Backend, q *tds.Query) (*tds.Query, error) {
	c := *q
	c.LimitExpr = nil
	quals := sourceQuals(q, false)
	if err := resolveValueSubqueries(ctx, b, q.LimitExpr, quals); err != nil {
		return nil, err
	}
	outer := func(sub *tds.Query) string {
		first := ""
		bindOuter(sub, func(col string) (any, bool) {
			if first == "" && quals[strings.ToLower(qualifierOf(col))] {
				first = col
			}
			return nil, false
		}, nil)
		return first
	}
	rows, pct, err := exec.TopCount(q.LimitExpr, q.LimitPercent, outer)
	if err != nil {
		return nil, err
	}
	c.Limit, c.LimitPct = rows, pct
	return &c, nil
}

// resolveSubqueries evaluates NON-correlated subqueries once (IN→list, EXISTS→const, scalar→
// literal); correlated ones (referencing the outer alias/table) are left for exec's per-row SubFn.
func resolveSubqueries(ctx context.Context, b tds.Backend, e *tds.Expr, quals map[string]bool) error {
	return resolveSubqueriesIn(ctx, b, e, quals, false)
}

// resolveSubqueriesIn is resolveSubqueries for a predicate tree that is read under a NOT when negated.
func resolveSubqueriesIn(ctx context.Context, b tds.Backend, e *tds.Expr, quals map[string]bool, negated bool) error {
	if e == nil {
		return nil
	}
	if p := e.Pred; p != nil {
		switch {
		case p.Op == tds.OpExists && p.Sub != nil:
			if isCorrelated(p.Sub, quals) {
				break
			}
			before := pendingOf(ctx)
			data, err := existsSubRows(ctx, b, p.Sub)
			if err != nil {
				if readsEnclosing(ctx, b, err) {
					break
				}
				return err
			}
			if err := settleSub(ctx, before, len(data) > 0); err != nil {
				return err
			}
			v := len(data) > 0
			e.Const = &v
			e.Pred = nil
		case p.Sub != nil: // IN, ANY, SOME or ALL (subquery)
			if isCorrelated(p.Sub, quals) {
				if err := checkStarColumns(ctx, b, p.Sub, quals); err != nil {
					return err
				}
				break
			}
			before := pendingOf(ctx)
			cols, data, err := runSubMaterialize(ctx, b, p.Sub)
			if err != nil {
				if readsEnclosing(ctx, b, err) {
					break
				}
				return err
			}
			if len(cols) != 1 {
				return exec.OneColumnError()
			}
			if err := settleSub(ctx, before, !negated && p.Op != tds.OpAll); err != nil {
				return err
			}
			var vals []any
			for _, row := range data {
				vals = append(vals, row[0])
			}
			subType := exec.SubSelectType(p.Sub, cols[0].Type)
			p.Value = vals
			p.Sub = nil
			p.SubType = &subType
		default:
			if err := resolveValueSubqueries(ctx, b, p.LeftExpr, quals); err != nil {
				return err
			}
			if ve, ok := p.Value.(*tds.ValueExpr); ok {
				if err := resolveValueSubqueries(ctx, b, ve, quals); err != nil {
					return err
				}
			}
		}
	}
	for _, c := range e.And {
		if err := resolveSubqueriesIn(ctx, b, c, quals, negated); err != nil {
			return err
		}
	}
	for _, c := range e.Or {
		if err := resolveSubqueriesIn(ctx, b, c, quals, negated); err != nil {
			return err
		}
	}
	return resolveSubqueriesIn(ctx, b, e.Not, quals, !negated)
}

// catalogEnv builds the exec env for a query: the current db (so DB_NAME() resolves) plus, only when
// the query actually calls OBJECT_NAME/DB_NAME(id), the id→name resolvers from the live catalog.
func currentSPID(ctx context.Context) int {
	if s, ok := tds.CurrentSessionFromContext(ctx); ok {
		return s.SessionID
	}
	return 0
}

func catalogEnv(ctx context.Context, b tds.Backend, q *tds.Query, sub exec.SubFn) *exec.Env {
	env := &exec.Env{Sub: sub, CurrentDB: currentDB(ctx), SPID: currentSPID(ctx), Error: tds.ErrorFromContext(ctx), OuterFrom: outerSourceOf(ctx)}
	env.ArithNull, _ = ctx.Value(arithKey{}).(bool)
	env.RowCount = rowCountReader(ctx)
	env.LastError = lastErrorReader(ctx)
	env.TranCount, env.XactState = tranCountReader(ctx), xactStateReader(ctx)
	env.DBUserID = func(name string) (int64, bool) { return sysviews.PrincipalID(principalOf(ctx), name) }
	if queryCalls(q, isDatabasePropertyCall) {
		env.DBReadOnly = databaseModes(ctx, b)
	}
	if queryCalls(q, isCatalogCall) {
		if schema, dbs, err := introspectSchema(ctx, b, q); err == nil {
			rts := listRoutines(ctx, b, currentDB(ctx))
			env.ObjectName, env.DBName = exec.CatalogResolvers(schema, rts, dbs)
			env.Table, env.ObjectProp = exec.CatalogObjects(schema), exec.CatalogObjectProps(schema, rts)
			env.RoutineDef = exec.RoutineDefs(rts)
			env.ObjectID = exec.CatalogObjectID(exec.ObjectScope{DB: currentDB(ctx), System: isSystemView, Temp: sessionTemp(ctx), Schema: schema, Routine: rts})
		}
	}
	return env
}

func subEnv(ctx context.Context, b tds.Backend, q *tds.Query, joined bool) *exec.Env {
	env := catalogEnv(ctx, b, q, makeSubFn(ctx, b, q, joined))
	env.Stream = ctx.Value(topKey{}) == q
	env.Exists = makeExistsFn(ctx, b, q, joined)
	env.SubType = makeSubTypeFn(ctx, b, q, joined)
	env.GroupSub = makeGroupSubFn(ctx, b, q, joined)
	env.OuterRefs = makeOuterRefsFn(ctx, b, q, joined)
	env.SubAgg = outerAggregate(q)
	return env
}

// queryCalls reports whether the query calls a scalar match accepts anywhere the evaluator threads *Env: SELECT, ORDER BY, WHERE, HAVING, JOIN-ON, and searched-CASE WHEN conditions.
func queryCalls(q *tds.Query, match func(*tds.ValueExpr) bool) bool {
	for a := q; a != nil; a = a.Union {
		for _, it := range a.Select {
			if valueExprCalls(it.Expr, match) || valueExprCalls(it.ArgExpr, match) {
				return true
			}
		}
		for _, oi := range a.OrderBy {
			if valueExprCalls(oi.Expr, match) {
				return true
			}
		}
		if exprCalls(a.Where, match) || exprCalls(a.Having, match) {
			return true
		}
		for _, j := range a.Joins {
			if exprCalls(j.On, match) {
				return true
			}
		}
	}
	return false
}

// exprCalls walks a predicate tree for calls match accepts in its value expressions.
func exprCalls(e *tds.Expr, match func(*tds.ValueExpr) bool) bool {
	if e == nil {
		return false
	}
	if p := e.Pred; p != nil {
		if valueExprCalls(p.LeftExpr, match) {
			return true
		}
		if ve, ok := p.Value.(*tds.ValueExpr); ok && valueExprCalls(ve, match) {
			return true
		}
	}
	for _, c := range e.And {
		if exprCalls(c, match) {
			return true
		}
	}
	for _, c := range e.Or {
		if exprCalls(c, match) {
			return true
		}
	}
	return exprCalls(e.Not, match)
}

func valueExprCalls(ve *tds.ValueExpr, match func(*tds.ValueExpr) bool) bool {
	if ve == nil {
		return false
	}
	if match(ve) {
		return true
	}
	for _, a := range ve.Args {
		if valueExprCalls(a, match) {
			return true
		}
	}
	for i := range ve.Whens {
		if valueExprCalls(ve.Whens[i].Match, match) || valueExprCalls(ve.Whens[i].Result, match) {
			return true
		}
		if exprCalls(ve.Whens[i].Cond, match) {
			return true
		}
	}
	return valueExprCalls(ve.Left, match) || valueExprCalls(ve.Right, match) ||
		valueExprCalls(ve.Operand, match) || valueExprCalls(ve.Else, match)
}

// isCatalogCall is a call of a catalog scalar (OBJECT_NAME / COL_* / *PROPERTY, or DB_NAME with an argument).
func isCatalogCall(ve *tds.ValueExpr) bool {
	if ve.Kind != tds.ValFunc {
		return false
	}
	switch ve.Func {
	case "OBJECT_ID", "OBJECT_NAME", "COL_NAME", "COL_LENGTH", "COLUMNPROPERTY", "OBJECTPROPERTY", "OBJECTPROPERTYEX", "OBJECT_DEFINITION", "INDEXPROPERTY", "INDEXKEY_PROPERTY":
		return true
	case "DB_NAME":
		return len(ve.Args) > 0
	}
	return false
}

// isDatabasePropertyCall is a call of DATABASEPROPERTYEX.
func isDatabasePropertyCall(ve *tds.ValueExpr) bool {
	return ve.Kind == tds.ValFunc && ve.Func == "DATABASEPROPERTYEX"
}

// makeSubFn runs a correlated subquery for one row of q; joined says q's rows name columns alias.col.
func makeSubFn(ctx context.Context, b tds.Backend, q *tds.Query, joined bool) exec.SubFn {
	return subRunner(ctx, b, q, joined, false)
}

// makeExistsFn is makeSubFn for an EXISTS sub-select, which a row error in its select list does not stop.
func makeExistsFn(ctx context.Context, b tds.Backend, q *tds.Query, joined bool) exec.SubFn {
	return subRunner(ctx, b, q, joined, true)
}

func subRunner(ctx context.Context, b tds.Backend, q *tds.Query, joined bool, exists bool) exec.SubFn {
	quals := sourceQuals(q, false)
	own := newOwnedColumns(ctx, b).of
	return func(outerRow []any, idx map[string]int, cols []catalog.Column, sub *tds.Query) ([][]any, error) {
		runCtx, note := noteOuterColumns(ctx, q, cols, idx)
		bound := binder{resolve: rowResolver(outerRow, idx, quals, joined), typeOf: rowTyper(cols, idx, joined), note: note, own: own}.query(sub, nil)
		before := pendingOf(ctx)
		var data [][]any
		var err error
		if exists {
			data, err = existsRows(runCtx(), b, bound)
		} else {
			_, data, err = runMaterialize(runCtx(), b, bound)
		}
		if err == nil {
			err = settleSub(ctx, before, false)
		}
		return data, err
	}
}

type probeKey struct{}

// streamKey marks the statements whose rows are answered up to the row that fails; topKey holds the SELECT of the statement the client sent, the one of them that is.
type streamKey struct{}
type topKey struct{}

// probing reports a run that only names the columns and types of a sub-query: every query in it is a TOP 0 and no backend aggregate or join side is read.
func probing(ctx context.Context) bool {
	p, _ := ctx.Value(probeKey{}).(bool)
	return p
}

// checkStarColumns is Msg 116 for a correlated sub-select of a lone * or t.* over several columns, raised before an outer row is read.
func checkStarColumns(ctx context.Context, b tds.Backend, sub *tds.Query, quals map[string]bool) error {
	if len(sub.Select) > 1 || (len(sub.Select) == 1 && !strings.HasSuffix(sub.Select[0].Column, "*")) {
		return nil
	}
	probe := bindOuter(sub, func(col string) (any, bool) { return nil, quals[strings.ToLower(qualifierOf(col))] }, nil)
	for arm := probe; arm != nil; arm = arm.Union {
		arm.Limit, arm.LimitTop, arm.LimitPercent, arm.Offset = 0, true, false, 0
	}
	cols, _, err := runMaterialize(context.WithValue(ctx, probeKey{}, true), b, probe)
	if err == nil && len(cols) != 1 {
		return exec.OneColumnError()
	}
	return nil
}

// makeOuterRefsFn lists the columns of the statement a sub-select reads outside an aggregate of them, and those it reads inside one (1521, 1567).
func makeOuterRefsFn(ctx context.Context, b tds.Backend, q *tds.Query, joined bool) exec.OuterRefsFn {
	quals := sourceQuals(q, false)
	own := newOwnedColumns(ctx, b).of
	return func(sub *tds.Query, idx map[string]int) (outside, inside []string) {
		width := 0
		for _, i := range idx {
			width = max(width, i+1)
		}
		binder{resolve: rowResolver(make([]any, width), idx, quals, joined), own: own, group: func(call *tds.ValueExpr) *tds.ValueExpr {
			cols, _ := callColumns(call)
			inside = append(inside, cols...)
			return call
		}, seen: func(col string) { outside = append(outside, col) }}.query(sub, nil)
		return outside, inside
	}
}

// makeGroupSubFn binds, in a sub-select of a grouped statement's HAVING or select list, the aggregates over the statement's own columns to the group (1521).
func makeGroupSubFn(ctx context.Context, b tds.Backend, q *tds.Query, joined bool) exec.GroupSubFn {
	quals := sourceQuals(q, false)
	own := newOwnedColumns(ctx, b).of
	return func(sub *tds.Query, idx map[string]int, value func(*tds.ValueExpr) (*tds.ValueExpr, error)) (*tds.Query, error) {
		width := 0
		for _, i := range idx {
			width = max(width, i+1)
		}
		var first error
		bound := binder{resolve: rowResolver(make([]any, width), idx, quals, joined), own: own, group: func(call *tds.ValueExpr) *tds.ValueExpr {
			v, err := value(call)
			if err != nil {
				if first == nil {
					first = err
				}
				return call
			}
			return v
		}}.query(sub, nil)
		return bound, first
	}
}

// makeSubTypeFn types a correlated sub-select by running it for no row, each outer column a NULL of its own type.
func makeSubTypeFn(ctx context.Context, b tds.Backend, q *tds.Query, joined bool) exec.SubTypeFn {
	quals := sourceQuals(q, false)
	own := newOwnedColumns(ctx, b).of
	return func(cols []catalog.Column, idx map[string]int, sub *tds.Query) (types.Type, bool) {
		probe := binder{resolve: rowResolver(make([]any, len(cols)), idx, quals, joined), typeOf: rowTyper(cols, idx, joined), own: own}.query(sub, nil)
		for arm := probe; arm != nil; arm = arm.Union {
			arm.Limit, arm.LimitTop, arm.LimitPercent, arm.Offset = 0, true, false, 0
		}
		out, _, err := runMaterialize(context.WithValue(ctx, probeKey{}, true), b, probe)
		if err != nil || len(out) == 0 {
			return types.Type{}, false
		}
		t := out[0].Type
		if t.Kind == types.Unknown {
			t = types.Type{Kind: types.Int32}
		}
		return t, true
	}
}

func leftColIndex(cols []catalog.Column) map[string]int {
	m := make(map[string]int, len(cols))
	for i, c := range cols {
		m[c.Name] = i
	}
	return m
}

func resolveValueSubqueries(ctx context.Context, b tds.Backend, ve *tds.ValueExpr, quals map[string]bool) error {
	if ve == nil {
		return nil
	}
	if ve.Kind == tds.ValSubquery && ve.Sub != nil {
		if isCorrelated(ve.Sub, quals) {
			return checkStarColumns(ctx, b, ve.Sub, quals) // correlated: the rest is left for exec's per-row SubFn
		}
		before := pendingOf(ctx)
		cols, data, err := runSubMaterialize(ctx, b, ve.Sub)
		if err != nil {
			if readsEnclosing(ctx, b, err) {
				return nil
			}
			return err
		}
		if len(cols) != 1 {
			return exec.OneColumnError()
		}
		if err := settleSub(ctx, before, false); err != nil {
			return err
		}
		if len(data) > 1 {
			return nil
		}
		var val any
		if len(data) > 0 && len(data[0]) > 0 {
			val = data[0][0]
		}
		ve.Kind = tds.ValLit
		ve.Lit = val
		ve.Sub = nil
		if len(cols) > 0 {
			t := cols[0].Type
			if t.Kind == types.Unknown {
				t = types.Type{Kind: types.Int32}
			}
			t.Nullable = true
			ve.LitType = &t
		}
		return nil
	}
	if ve.Kind == tds.ValWindow && ve.Window != nil {
		if err := resolveWindowSubqueries(ctx, b, ve.Window, quals); err != nil {
			return err
		}
	}
	for _, sub := range []*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else} {
		if err := resolveValueSubqueries(ctx, b, sub, quals); err != nil {
			return err
		}
	}
	for _, a := range ve.Args {
		if err := resolveValueSubqueries(ctx, b, a, quals); err != nil {
			return err
		}
	}
	for i := range ve.Whens {
		if err := resolveValueSubqueries(ctx, b, ve.Whens[i].Match, quals); err != nil {
			return err
		}
		if err := resolveValueSubqueries(ctx, b, ve.Whens[i].Result, quals); err != nil {
			return err
		}
		if err := resolveSubqueries(ctx, b, ve.Whens[i].Cond, quals); err != nil {
			return err
		}
	}
	return nil
}

// joinedCTE is the WITH query a join names, when it names one and not a table of a database.
func joinedCTE(q *tds.Query, j tds.Join) *tds.Query {
	if j.Table == "" || j.FromSub != nil || j.FromFunc != nil || j.FromValues != nil || qualified(j.Schema, j.Written, j.Table) || q.CTEs == nil {
		return nil
	}
	return cteBody(q.CTEs, j.Table)
}

// cteBody is the WITH query a table name stands for, in any case; nil where it stands for none.
func cteBody(ctes map[string]*tds.Query, name string) *tds.Query {
	_, cte, _ := cteNamed(ctes, name)
	return cte
}

// cteNamed is the WITH query a table name stands for and the name as the WITH clause wrote it: SQL Server reads the name in any case (the collation of the default database is not case sensitive), so a WITH name written C is read as c; a name written exactly is found first.
func cteNamed(ctes map[string]*tds.Query, name string) (string, *tds.Query, bool) {
	if cte, ok := ctes[name]; ok {
		return name, cte, true
	}
	for key, cte := range ctes {
		if strings.EqualFold(key, name) {
			return key, cte, true
		}
	}
	return "", nil, false
}

// cteRows reads a WITH query where a join names it, the rows of its own recursion for a recursive one.
func cteRows(ctx context.Context, b tds.Backend, outer *tds.Query, name string, cte *tds.Query, f func() sourceFilter) ([]catalog.Column, [][]any, error) {
	if isRecursiveCTE(cte, name) {
		return runRecursiveCTE(ctx, b, name, cte)
	}
	sub := *cte
	sub.CTEs = outer.CTEs
	return sourceRows(ctx, b, outer, &sub, f)
}

// armRefsCTE reports whether an arm self-references the CTE, in its main FROM or in a JOIN.
func armRefsCTE(q *tds.Query, name string) bool {
	if strings.EqualFold(q.Table, name) {
		return true
	}
	for _, j := range q.Joins {
		if strings.EqualFold(j.Table, name) {
			return true
		}
	}
	return false
}

func isRecursiveCTE(cte *tds.Query, name string) bool {
	for a := cte; a != nil; a = a.Union {
		if armRefsCTE(a, name) {
			return true
		}
	}
	return false
}

func runRecursiveCTE(ctx context.Context, b tds.Backend, name string, body *tds.Query) ([]catalog.Column, [][]any, error) {
	var anchors, recs []*tds.Query
	for a := body; a != nil; a = a.Union {
		arm := *a
		arm.Union = nil
		if armRefsCTE(&arm, name) {
			recs = append(recs, &arm)
		} else {
			anchors = append(anchors, &arm)
		}
	}
	var cols []catalog.Column
	var acc [][]any
	for i, a := range anchors {
		c, d, err := runMaterialize(ctx, b, a)
		if err != nil {
			return nil, nil, err
		}
		if i == 0 {
			cols = c
		}
		acc = append(acc, d...)
	}
	if len(recs) > 0 {
		probe := context.WithValue(ctx, probeKey{}, true)
		for _, r := range recs {
			// A sub-select in the arm is replaced by its value where it runs, so the probe reads a copy.
			copyOfArm := bindOuter(r, func(string) (any, bool) { return nil, false }, nil)
			rc, _, err := runMaterialize(probe, &cteOverlay{real: b, name: name, cols: cols}, copyOfArm)
			if part := exec.RecursivePartError(name, r, err); part != nil {
				return nil, nil, part
			}
			if err != nil {
				return nil, nil, err
			}
			if err := exec.CheckArmCount(len(cols), len(rc)); err != nil {
				return nil, nil, err
			}
			if err := exec.RecursiveTypeErrors(name, anchors[0], cols, copyOfArm, rc); err != nil {
				return nil, nil, err
			}
		}
	}
	working := acc
	limit := recursionLimit(ctx)
	for depth := 0; len(working) > 0; depth++ {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		overlay := &cteOverlay{real: b, name: name, cols: cols, rows: working}
		var next [][]any
		for _, r := range recs {
			// Run the recursive arm through the full engine so it can scan real tables joined against the
			// CTE; the overlay presents the prior iteration's rows as the CTE table.
			rc, d, err := runMaterialize(ctx, overlay, r)
			if err != nil {
				return nil, nil, err
			}
			if err := exec.CheckArmCount(len(cols), len(rc)); err != nil {
				return nil, nil, err
			}
			next = append(next, d...)
		}
		if len(next) == 0 {
			break
		}
		if limit >= 0 && depth >= limit {
			err := exec.RecursionLimitError(limit)
			if st := recursionFrom(ctx); st != nil && !probing(ctx) {
				st.pending = err
				break
			}
			return nil, nil, err
		}
		acc = append(acc, next...)
		working = next
	}
	return cols, acc, nil
}

// cteOverlay presents a recursive CTE's working rows as a scannable table, delegating every other table
// to the real backend, so a recursive arm can JOIN the CTE against real tables through the engine.
type cteOverlay struct {
	real tds.Backend
	name string
	cols []catalog.Column
	rows [][]any
}

func (o *cteOverlay) Describe(ctx context.Context) (catalog.Schema, error) {
	return o.real.Describe(ctx)
}
func (o *cteOverlay) Capabilities() tds.Caps { return tds.Caps{Pushdown: true} }

func (o *cteOverlay) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	if strings.EqualFold(q.Table, o.name) {
		return exec.Apply(o.cols, o.rows, &tds.Query{})
	}
	if sc, ok := o.real.(tds.Scanner); ok {
		return sc.Scan(ctx, q)
	}
	if qe, ok := o.real.(tds.QueryExecutor); ok {
		return qe.ExecuteQuery(ctx, q)
	}
	return nil, fmt.Errorf("engine: recursive CTE arm cannot scan %q", q.Table)
}

func runMaterialize(ctx context.Context, b tds.Backend, q *tds.Query) ([]catalog.Column, [][]any, error) {
	rs, err := runParsed(ctx, b, q)
	if err != nil {
		return nil, nil, err
	}
	cols, data, err := materialize(rs)
	if err != nil || q.AsName == "" {
		return cols, data, err
	}
	named, err := exec.NameSource(cols, q.ColNames, q.AsName)
	if err != nil {
		if c := collectorFrom(ctx); c != nil {
			c.add(q, err)
			return cols, data, nil
		}
		return nil, nil, err
	}
	return named, data, nil
}

// runSubMaterialize reads a sub-select, whose sources a collector of names keeps after those of the FROM clause.
func runSubMaterialize(ctx context.Context, b tds.Backend, q *tds.Query) ([]catalog.Column, [][]any, error) {
	if c := collectorFrom(ctx); c != nil {
		c.nested++
		defer func() { c.nested-- }()
	}
	return runMaterialize(ctx, b, q)
}

func materialize(rows tds.Rows) ([]catalog.Column, [][]any, error) {
	defer rows.Close()
	cols := rows.Columns()
	var data [][]any
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			return nil, nil, err
		}
		data = append(data, v)
	}
	exec.DecimalCells(cols, data)
	data = exec.RealCells(cols, data)
	return cols, data, rows.Err()
}

// cancelled reports the caller's cancellation as a query error. Nothing in exec, engine or tsql
// consulted the context before this, so a dropped connection left the scan running to completion.
func cancelled(ctx context.Context, where string) error {
	if ctx == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("query cancelled at %s: %w", where, err)
	}
	return nil
}

func joinQuery(ctx context.Context, b tds.Backend, q *tds.Query) (tds.Rows, error) {
	env := subEnv(ctx, b, q, true)
	qualifyBareWhere(ctx, b, q)
	fromAlias := effAlias(q.FromAlias, q.Table)
	joins := withCrossOn(q)
	var cols []catalog.Column
	var rows [][]any
	var err error
	switch {
	case q.FromSub != nil:
		cols, rows, err = sourceRows(ctx, b, q, q.FromSub, func() sourceFilter {
			return joinFilter(q, joins, -1, []string{fromAlias}, nil, nil, env, func(own map[string]bool) []*tds.Expr { return laterKeys(ctx, b, q, joins, -1, own, env) })
		})
	case q.FromFunc != nil:
		cols, rows, err = exec.EvalTableFunc(q.FromFunc.Name, q.FromFunc.Args)
	default:
		where := singleTableWhere(q.Where, fromAlias, q.Table)
		if suppliesNulls(q.Joins, -1) {
			where = nullRejecting(where)
		}
		cols, rows, err = scanJoinSide(ctx, b, &tds.Query{
			Database: q.Database, Schema: q.Schema, Table: q.Table, Written: q.Written, FromAlias: fromAlias, Where: where,
		})
	}
	if err != nil {
		return nil, err
	}
	var labels []string // for each column joined so far the COLLATE it carries
	if q.FromSub != nil {
		labels = derivedLabels(q.FromSub, cols)
	}
	cols = qualify(cols, fromAlias)
	for ji, j := range joins {
		// Each join may scan a whole table, so this is the loop an abandoned query burns in:
		// 25m24s on one statement with the client long gone, because nothing ever asked.
		if err := cancelled(ctx, "join "+j.Table); err != nil {
			return nil, err
		}
		jAlias := effAlias(j.Alias, j.Table)
		if j.Type == tds.JoinCrossApply || j.Type == tds.JoinOuterApply {
			if err := fromClash(ctx, q, ji+2); err != nil {
				return nil, err
			}
			cols, rows, err = applyJoin(ctx, b, q, cols, rows, j, jAlias, ji)
			if err != nil {
				return nil, err
			}
			continue
		}
		var rcols []catalog.Column
		var rrows [][]any
		var rlabels []string
		switch cte := joinedCTE(q, j); {
		case cte != nil:
			noteCTERead(ctx, j.Table)
			rcols, rrows, err = cteRows(ctx, b, q, j.Table, cte, func() sourceFilter {
				return joinFilter(q, joins, ji, []string{jAlias}, cols, rows, env, func(own map[string]bool) []*tds.Expr { return laterKeys(ctx, b, q, joins, ji, own, env) })
			})
		case j.FromSub != nil:
			rcols, rrows, err = sourceRows(ctx, b, q, j.FromSub, func() sourceFilter {
				return joinFilter(q, joins, ji, []string{jAlias}, cols, rows, env, func(own map[string]bool) []*tds.Expr { return laterKeys(ctx, b, q, joins, ji, own, env) })
			})
		case j.FromFunc != nil:
			rcols, rrows, err = exec.EvalTableFunc(j.FromFunc.Name, j.FromFunc.Args)
		case j.FromValues != nil:
			rcols, rrows, err = exec.EvalValues(nil, nil, j.FromValues.Columns, j.FromValues.Rows)
		default:
			where := singleTableWhere(q.Where, jAlias, j.Table)
			if suppliesNulls(q.Joins, ji) {
				where = nullRejecting(where)
			}
			// Semi-join: scan the right side only for rows whose join key matches a left key. Safe for INNER/LEFT; unsafe for RIGHT/FULL.
			if j.Type == tds.JoinInner || j.Type == tds.JoinLeft {
				if lk, rk, ok := joinKeys(j.On, jAlias, j.Table); ok {
					if vals := distinctColValues(cols, rows, lk); len(vals) > 0 && len(vals) <= semiJoinCap {
						where = andExpr(where, &tds.Expr{Pred: &tds.Predicate{Column: rk, Op: tds.OpIn, Value: vals}})
					}
				}
			}
			rcols, rrows, err = scanJoinSide(ctx, b, &tds.Query{
				Database: j.Database, Schema: j.Schema, Table: j.Table, Written: j.Written, FromAlias: jAlias, Where: where,
			})
		}
		if err != nil {
			return nil, err
		}
		if err := fromClash(ctx, q, ji+2); err != nil {
			return nil, err
		}
		switch cte := joinedCTE(q, j); {
		case cte != nil:
			rlabels = derivedLabels(cte, rcols)
		case j.FromSub != nil:
			rlabels = derivedLabels(j.FromSub, rcols)
		}
		rcols = qualify(rcols, jAlias)
		labels = joinedLabels(labels, len(cols), rlabels, len(rcols))
		env.SrcLabels = labels
		cols, rows, err = exec.Join(cols, rows, j.Type, rcols, rrows, j.On, env)
		if err != nil {
			return nil, err
		}
	}
	env.SrcLabels = labels
	return exec.ApplyWith(cols, rows, q, env)
}

// fromClash is the error for the exposed names of the FROM clause once the first n sources are read.
func fromClash(ctx context.Context, q *tds.Query, n int) error {
	if q.FromClash == nil {
		return nil
	}
	if s, ok := q.FromClash.(interface{ Sources() int }); ok && s.Sources() > n {
		return nil
	}
	if c := collectorFrom(ctx); c != nil {
		if c.clash == nil {
			c.clash = q.FromClash
		}
		return nil
	}
	return q.FromClash
}

// withCrossOn reads a cross join as the inner join the WHERE makes of it: the equalities between a column of the joined source and a column of an earlier one become its ON, so the source is read by those keys and the product is never built. The WHERE keeps them, which changes nothing; a later RIGHT or FULL join keeps the cross join as written.
func withCrossOn(q *tds.Query) []tds.Join {
	joins := q.Joins
	for ji, j := range q.Joins {
		if j.Type != tds.JoinCross || j.On != nil || j.Table == "" && j.FromSub == nil && j.FromFunc == nil && j.FromValues == nil {
			continue
		}
		later := false
		for _, l := range q.Joins[ji+1:] {
			later = later || l.Type == tds.JoinRight || l.Type == tds.JoinFull
		}
		if later {
			continue
		}
		own := effAlias(j.Alias, j.Table)
		var keep []*tds.Expr
		for _, c := range flattenAnd(q.Where) {
			a, b, ok := columnEquality(c)
			if !ok {
				continue
			}
			if isQualified(a, own, own) == isQualified(b, own, own) {
				continue
			}
			if isQualified(b, own, own) {
				b = a
			}
			other := false
			prior := []string{effAlias(q.FromAlias, q.Table)}
			for _, p := range q.Joins[:ji] {
				prior = append(prior, effAlias(p.Alias, p.Table))
			}
			for _, alias := range prior {
				other = other || alias != "" && isQualified(b, alias, alias)
			}
			if other {
				keep = append(keep, c)
			}
		}
		if len(keep) == 0 {
			continue
		}
		if &joins[0] == &q.Joins[0] {
			joins = append([]tds.Join(nil), q.Joins...)
		}
		joins[ji].Type = tds.JoinInner
		joins[ji].On = &tds.Expr{And: keep}
		if len(keep) == 1 {
			joins[ji].On = keep[0]
		}
	}
	return joins
}

// columnEquality is the two columns of a `col = col` predicate.
func columnEquality(e *tds.Expr) (a, b string, ok bool) {
	if e == nil || e.Pred == nil || e.Pred.Op != tds.OpEq {
		return "", "", false
	}
	a = e.Pred.Column
	if a == "" && e.Pred.LeftExpr != nil && e.Pred.LeftExpr.Kind == tds.ValCol {
		a = e.Pred.LeftExpr.Col
	}
	switch v := e.Pred.Value.(type) {
	case *tds.ValueExpr:
		if v.Kind == tds.ValCol {
			b = v.Col
		}
	case tds.ColRef:
		b = v.Name
	}
	return a, b, a != "" && b != ""
}

// suppliesNulls reports whether the source joined at i (-1: the FROM) is NULL-extended by an outer join.
func suppliesNulls(joins []tds.Join, i int) bool {
	if i >= 0 && (joins[i].Type == tds.JoinLeft || joins[i].Type == tds.JoinFull) {
		return true
	}
	for _, j := range joins[i+1:] {
		if j.Type == tds.JoinRight || j.Type == tds.JoinFull {
			return true
		}
	}
	return false
}

// nullRejecting keeps the conjuncts no NULL-extended row satisfies; `e.id IS NULL` pushed to that side drops rows the join needs.
func nullRejecting(where *tds.Expr) *tds.Expr {
	var keep []*tds.Expr
	for _, c := range flattenAnd(where) {
		if exec.RejectsNulls(c, exprCols(c)) {
			keep = append(keep, c)
		}
	}
	switch len(keep) {
	case 0:
		return nil
	case 1:
		return keep[0]
	}
	return &tds.Expr{And: keep}
}

// qualified is whether a table was written with a schema or a database before its name, which a WITH name is never read through.
func qualified(schema, written, table string) bool {
	return schema != "" || written != "" && written != table
}

// noTable is Msg 208 for the error of a backend that has no such table, with the name as the statement wrote it.
func noTable(err error, q *tds.Query) error {
	if !errors.Is(err, tds.ErrNoTable) {
		return err
	}
	name := q.Written
	if name == "" {
		name = q.Table
	}
	return exec.InvalidObjectError(name)
}

func scanJoinSide(ctx context.Context, b tds.Backend, q *tds.Query) ([]catalog.Column, [][]any, error) {
	if isTempName(q.Table) || isSystemSchema(q.Schema) {
		return runMaterialize(ctx, b, q)
	}
	sc, ok := b.(tds.Scanner)
	if !ok {
		return nil, nil, fmt.Errorf("engine: backend cannot scan %q for join", q.Table)
	}
	if probing(ctx) {
		raw, err := sc.Scan(ctx, q)
		if err != nil {
			return nil, nil, noTable(err, q)
		}
		defer raw.Close()
		return raw.Columns(), nil, nil
	}
	return scanTable(ctx, sc, q)
}

// applyJoin evaluates CROSS/OUTER APPLY: the right side is materialized once per left row, bound to that
// row's columns. CROSS APPLY drops a left row with no right rows; OUTER APPLY keeps it with right NULLs.
func applyJoin(ctx context.Context, b tds.Backend, q *tds.Query, lcols []catalog.Column, lrows [][]any, j tds.Join, jAlias string, ji int) ([]catalog.Column, [][]any, error) {
	leftIdx := leftColIndex(lcols)
	own := newOwnedColumns(ctx, b).of
	var rcols []catalog.Column
	var out [][]any
	var lean *lateralLean
	for _, lr := range lrows {
		// APPLY re-runs its right side once per OUTER row, so an abandoned correlated query keeps
		// issuing work long after the client is gone.
		if err := cancelled(ctx, "apply "+j.Table); err != nil {
			return nil, nil, err
		}
		brcols, brrows, err := applyRight(ctx, b, q, j, lr, lcols, leftIdx, own, nil)
		if err != nil && isRowError(err) {
			if lean == nil {
				lean = lateralFor(ctx, b, q, ji, []string{jAlias})
			}
			if lean.rejects(lcols, lr) {
				continue
			}
			brcols, brrows, err = applyRight(ctx, b, q, j, lr, lcols, leftIdx, own, lean)
			if err != nil && isRowError(err) {
				if pc, pr, ok := applyPlaceholder(ctx, b, q, j, lr, lcols, leftIdx, own, lean, jAlias); ok {
					brcols, brrows, err = pc, pr, nil
				}
			}
		}
		if err != nil {
			return nil, nil, err
		}
		if rcols == nil {
			rcols = qualify(brcols, jAlias)
		}
		for _, rr := range brrows {
			out = append(out, concatRow(lr, rr))
		}
		if len(brrows) == 0 && j.Type == tds.JoinOuterApply {
			out = append(out, concatRow(lr, make([]any, len(brcols))))
		}
	}
	if rcols == nil {
		if brcols, _, err := applyRight(ctx, b, q, j, nil, lcols, leftIdx, own, nil); err == nil {
			rcols = qualify(brcols, jAlias)
		}
	}
	if j.Type == tds.JoinOuterApply {
		rcols = exec.NullSupplied(rcols)
	}
	return append(append([]catalog.Column{}, lcols...), rcols...), out, nil
}

func applyRight(ctx context.Context, b tds.Backend, q *tds.Query, j tds.Join, lr []any, lcols []catalog.Column, leftIdx map[string]int, own func(*tds.Query) (map[string]bool, bool), lean *lateralLean) ([]catalog.Column, [][]any, error) {
	resolve := leftRowResolver(lr, leftIdx)
	switch {
	case j.FromValues != nil:
		return exec.EvalValues(lcols, lr, j.FromValues.Columns, j.FromValues.Rows)
	case j.FromSub != nil:
		runCtx, note := noteOuterColumns(ctx, q, lcols, leftIdx)
		bound := binder{resolve: resolve, typeOf: leftTyper(lcols, leftIdx), note: note, own: own}.query(j.FromSub, nil)
		if lean != nil {
			if l := leanSource(runCtx(), b, lean.outer, bound, lean.filter); l != nil {
				return runMaterialize(runCtx(), b, l)
			}
		}
		return runMaterialize(runCtx(), b, bound)
	case j.FromFunc != nil:
		return exec.EvalTableFunc(j.FromFunc.Name, binder{resolve: resolve}.vals(j.FromFunc.Args, nil))
	}
	return nil, nil, fmt.Errorf("engine: APPLY requires a subquery or table-valued function")
}

// applyPlaceholder is the right side of an APPLY for the left row lr as lateralLean.placeholder reads it.
func applyPlaceholder(ctx context.Context, b tds.Backend, q *tds.Query, j tds.Join, lr []any, lcols []catalog.Column, leftIdx map[string]int, own func(*tds.Query) (map[string]bool, bool), lean *lateralLean, alias string) ([]catalog.Column, [][]any, bool) {
	if j.FromSub == nil {
		return nil, nil, false
	}
	runCtx, _ := noteOuterColumns(ctx, q, lcols, leftIdx)
	bound := binder{resolve: leftRowResolver(lr, leftIdx), typeOf: leftTyper(lcols, leftIdx), own: own}.query(j.FromSub, nil)
	return lean.placeholder(runCtx, b, bound, lcols, lr, alias)
}

func concatRow(a, b []any) []any {
	out := make([]any, 0, len(a)+len(b))
	out = append(out, a...)
	return append(out, b...)
}

// runPivot materializes the FROM source in full, rotates it (PIVOT/UNPIVOT), then applies the outer
// SELECT/WHERE/ORDER to the rotated rowset.
func runPivot(ctx context.Context, b tds.Backend, q *tds.Query) (tds.Rows, error) {
	srcCols, srcData, err := materializeFromSource(ctx, b, q)
	if err != nil {
		return nil, err
	}
	var cols []catalog.Column
	var data [][]any
	if q.Pivot != nil {
		cols, data, err = exec.Pivot(srcCols, srcData, q.Pivot)
	} else {
		cols, data, err = exec.Unpivot(srcCols, srcData, q.Unpivot)
	}
	if err != nil {
		return nil, err
	}
	if len(q.Joins) > 0 {
		// The joins read the rotated rows as the table the PIVOT or UNPIVOT is named.
		rest := *q
		alias := ""
		if q.Pivot != nil {
			alias = q.Pivot.Alias
		} else {
			alias = q.Unpivot.Alias
		}
		rest.Pivot, rest.Unpivot, rest.FromSub = nil, nil, nil
		rest.Database, rest.Schema, rest.Written, rest.FromAlias, rest.Table = "", "", alias, "", alias
		return runParsed(ctx, &cteOverlay{real: b, name: alias, cols: cols, rows: data}, &rest)
	}
	return exec.ApplyWith(cols, data, q, subEnv(ctx, b, q, false))
}

func materializeFromSource(ctx context.Context, b tds.Backend, q *tds.Query) ([]catalog.Column, [][]any, error) {
	if q.FromSub != nil {
		return runMaterialize(ctx, b, q.FromSub)
	}
	return scanJoinSide(ctx, b, &tds.Query{Database: q.Database, Schema: q.Schema, Table: q.Table, Written: q.Written})
}

func scanTable(ctx context.Context, sc tds.Scanner, q *tds.Query) ([]catalog.Column, [][]any, error) {
	raw, err := sc.Scan(ctx, q)
	if err != nil {
		return nil, nil, noTable(err, q)
	}
	return materialize(raw)
}

// singleTableWhere returns the top-level AND conjuncts of `where` whose every column is qualified
// with the given alias or table — a safe pushdown hint for that table's scan.
// qualifyBareWhere rewrites an unqualified WHERE column to "alias.Column" when exactly one table in
// scope owns that name.
//
// singleTableWhere keeps a conjunct only when every column carries an alias. or table. prefix, so a
// bare column - which is legal T-SQL, and what a hand-written correlated subquery usually contains -
// was DROPPED from the pushdown and each join side was scanned whole: 69,026 rows per outer row in
// the case that found this.
//
// Ambiguous and unknown names are left exactly as they were. Qualifying a column to the wrong side
// would filter rows that belong in the answer, and a slow correct result beats a fast wrong one.
func qualifyBareWhere(ctx context.Context, b tds.Backend, q *tds.Query) {
	if q.Where == nil || len(q.Joins) == 0 {
		return
	}
	bare := false
	for _, c := range exprCols(q.Where) {
		if !strings.Contains(c, ".") {
			bare = true
			break
		}
	}
	if !bare {
		return
	}
	schema, _, err := introspectSchema(ctx, b, q)
	if err != nil || !allStoredTables(schema, q) {
		return
	}
	owner := columnOwners(schema, q)
	walkPredicates(q.Where, func(pr *tds.Predicate) {
		if pr.Column == "" || strings.Contains(pr.Column, ".") {
			return
		}
		if a, ok := owner[strings.ToLower(pr.Column)]; ok && a != "" {
			pr.Column = a + "." + pr.Column
		}
	})
}

// allStoredTables is whether every source of the FROM is a table the schema holds (a derived table, a function and a VALUES list have no table name): a WITH name or a view carries columns the schema does not list, so no name can be said to have one owner.
func allStoredTables(schema catalog.Schema, q *tds.Query) bool {
	held := func(name string) bool {
		for _, t := range schema.Tables {
			if strings.EqualFold(t.Name, name) {
				return true
			}
		}
		return false
	}
	if !held(q.Table) {
		return false
	}
	for _, j := range q.Joins {
		if !held(j.Table) {
			return false
		}
	}
	return true
}

// columnOwners maps a bare column name to the single alias that owns it, or "" when two tables in
// scope both have it. Only tables named by this query's FROM and JOINs are considered.
func columnOwners(schema catalog.Schema, q *tds.Query) map[string]string {
	inScope := map[string]string{strings.ToLower(q.Table): effAlias(q.FromAlias, q.Table)}
	for _, j := range q.Joins {
		if j.Table != "" {
			inScope[strings.ToLower(j.Table)] = effAlias(j.Alias, j.Table)
		}
	}
	owner := map[string]string{}
	for _, t := range schema.Tables {
		alias, ok := inScope[strings.ToLower(t.Name)]
		if !ok {
			continue
		}
		for _, c := range t.Columns {
			k := strings.ToLower(c.Name)
			if prev, seen := owner[k]; seen && prev != alias {
				owner[k] = "" // ambiguous: two tables in scope carry it
				continue
			}
			owner[k] = alias
		}
	}
	return owner
}

func walkPredicates(e *tds.Expr, fn func(*tds.Predicate)) {
	if e == nil {
		return
	}
	if e.Pred != nil {
		fn(e.Pred)
	}
	for _, c := range e.And {
		walkPredicates(c, fn)
	}
	for _, c := range e.Or {
		walkPredicates(c, fn)
	}
	walkPredicates(e.Not, fn)
}

// foldLikePatterns turns a constant LIKE pattern ('Smi' + '%', or a bound outer value) into the string a backend may push.
func foldLikePatterns(e *tds.Expr) {
	walkPredicates(e, func(p *tds.Predicate) {
		if ve, ok := p.Value.(*tds.ValueExpr); ok && p.Op == tds.OpLike && p.Escape == 0 {
			if v, ok := exec.FoldConst(ve); ok {
				if s, ok := v.(string); ok {
					p.Value = s
				}
			}
		}
	})
}

func singleTableWhere(where *tds.Expr, alias, table string) *tds.Expr {
	var keep []*tds.Expr
	for _, c := range flattenAnd(where) {
		cols := exprCols(c)
		if len(cols) == 0 {
			continue
		}
		ok := true
		for _, col := range cols {
			if !strings.HasPrefix(col, alias+".") && !strings.HasPrefix(col, table+".") {
				ok = false
				break
			}
		}
		if ok {
			keep = append(keep, c)
		}
	}
	switch len(keep) {
	case 0:
		return nil
	case 1:
		return keep[0]
	default:
		return &tds.Expr{And: keep}
	}
}

func flattenAnd(e *tds.Expr) []*tds.Expr {
	if e == nil {
		return nil
	}
	if len(e.And) > 0 {
		var out []*tds.Expr
		for _, c := range e.And {
			out = append(out, flattenAnd(c)...)
		}
		return out
	}
	return []*tds.Expr{e}
}

func exprCols(e *tds.Expr) []string {
	var out []string
	var walkE func(*tds.Expr)
	var walkV func(*tds.ValueExpr)
	walkE = func(e *tds.Expr) {
		if e == nil {
			return
		}
		if e.Pred != nil {
			if e.Pred.Column != "" {
				out = append(out, e.Pred.Column)
			}
			walkV(e.Pred.LeftExpr)
			switch v := e.Pred.Value.(type) {
			case *tds.ValueExpr:
				walkV(v)
			case tds.ColRef:
				out = append(out, v.Name)
			}
		}
		for _, c := range e.And {
			walkE(c)
		}
		for _, c := range e.Or {
			walkE(c)
		}
		walkE(e.Not)
	}
	walkV = func(v *tds.ValueExpr) {
		if v == nil {
			return
		}
		if v.Col != "" {
			out = append(out, v.Col)
		}
		walkV(v.Left)
		walkV(v.Right)
		for _, a := range v.Args {
			walkV(a)
		}
		walkV(v.Operand)
		for _, c := range v.Whens {
			walkE(c.Cond)
			walkV(c.Match)
			walkV(c.Result)
		}
		walkV(v.Else)
	}
	walkE(e)
	return out
}

const semiJoinCap = 10000 // max distinct left keys pushed as a right-side IN-filter

// joinKeys extracts a simple equi-join key pair from ON: the left-side column (qualified, to read
// from the accumulated left rows) and the right-side column (bare, for the right table's scan).
// Returns ok only for a single `a = b` where exactly one side belongs to the right table.
func joinKeys(on *tds.Expr, rightAlias, rightTable string) (leftKey, rightKey string, ok bool) {
	if on == nil || on.Pred == nil || on.Pred.Op != tds.OpEq {
		return "", "", false
	}
	a := on.Pred.Column
	if a == "" && on.Pred.LeftExpr != nil && on.Pred.LeftExpr.Kind == tds.ValCol {
		a = on.Pred.LeftExpr.Col
	}
	var b string
	switch v := on.Pred.Value.(type) {
	case *tds.ValueExpr:
		if v.Kind == tds.ValCol {
			b = v.Col
		}
	case tds.ColRef:
		b = v.Name
	}
	if a == "" || b == "" {
		return "", "", false
	}
	aRight := isQualified(a, rightAlias, rightTable)
	bRight := isQualified(b, rightAlias, rightTable)
	switch {
	case aRight && !bRight:
		return b, bareCol(a), true
	case bRight && !aRight:
		return a, bareCol(b), true
	}
	return "", "", false
}

func isQualified(col, alias, table string) bool {
	return strings.HasPrefix(col, alias+".") || strings.HasPrefix(col, table+".")
}

func bareCol(col string) string {
	if i := strings.LastIndex(col, "."); i >= 0 {
		return col[i+1:]
	}
	return col
}

func distinctColValues(cols []catalog.Column, rows [][]any, key string) []any {
	idx := -1
	for i, c := range cols {
		if c.Name == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		for i, c := range cols {
			if bareCol(c.Name) == bareCol(key) {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		return nil
	}
	seen := make(map[string]bool)
	var out []any
	for _, r := range rows {
		if idx >= len(r) || r[idx] == nil {
			continue
		}
		k := fmt.Sprintf("%v", r[idx])
		if !seen[k] {
			seen[k] = true
			out = append(out, r[idx])
		}
	}
	return out
}

func andExpr(a, b *tds.Expr) *tds.Expr {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return &tds.Expr{And: []*tds.Expr{a, b}}
}

func qualify(cols []catalog.Column, alias string) []catalog.Column {
	out := make([]catalog.Column, len(cols))
	for i, c := range cols {
		c.Name = alias + "." + c.Name
		out[i] = c
	}
	return out
}

func effAlias(alias, table string) string {
	if alias != "" {
		return alias
	}
	return table
}

// introspectSchema is the catalog (all databases, each table catalog-tagged; q.Database narrows) + db list the catalog views report.
func introspectSchema(ctx context.Context, b tds.Backend, q *tds.Query) (catalog.Schema, []string, error) {
	if c := schemaCacheFrom(ctx); c != nil {
		if s, dbs, ok := c.getSchema(q.Database); ok {
			return s, dbs, nil
		}
		s, dbs, err := introspectSchemaUncached(ctx, b, q)
		if err == nil {
			c.putSchema(q.Database, s, dbs)
		}
		return s, dbs, err
	}
	return introspectSchemaUncached(ctx, b, q)
}

// databaseNames returns the database list only (no per-db structure), for catalog views needing names.
func databaseNames(ctx context.Context, b tds.Backend) ([]string, error) {
	if d, ok := b.(tds.Databaser); ok {
		return d.Databases(ctx)
	}
	return nil, nil
}

// isDatabaseList is whether the sys view of the name lists the databases, which needs their names and modes and no structure.
func isDatabaseList(table string) bool {
	return strings.EqualFold(table, "databases") || strings.EqualFold(table, "sysdatabases")
}

// readOnlyDatabases is the databases a backend keeps read-only, by lower-cased name; nil for a backend that names none.
func readOnlyDatabases(ctx context.Context, b tds.Backend) (map[string]bool, error) {
	r, ok := b.(tds.ReadOnlyDatabaser)
	if !ok {
		return nil, nil
	}
	names, err := r.ReadOnlyDatabases(ctx)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[strings.ToLower(n)] = true
	}
	return set, nil
}

// databaseModes answers whether a database is read-only and whether the backend has it, for DATABASEPROPERTYEX; nil for a backend that does not say which of its databases are read-only, which leaves the answer to the function's own table.
func databaseModes(ctx context.Context, b tds.Backend) func(string) (bool, bool) {
	if _, ok := b.(tds.ReadOnlyDatabaser); !ok {
		return nil
	}
	dbs, err := databaseNames(ctx, b)
	if err != nil {
		return func(string) (bool, bool) { return false, false }
	}
	ro, err := readOnlyDatabases(ctx, b)
	if err != nil {
		return func(string) (bool, bool) { return false, false }
	}
	return func(name string) (bool, bool) {
		if isSystemDB(name) {
			return false, true
		}
		for _, d := range dbs {
			if strings.EqualFold(d, name) {
				return ro[strings.ToLower(d)], true
			}
		}
		return false, false
	}
}

func introspectSchemaUncached(ctx context.Context, b tds.Backend, q *tds.Query) (catalog.Schema, []string, error) {
	d, ok := b.(tds.Databaser)
	if !ok {
		s, err := b.Describe(ctx)
		return s, nil, err
	}
	dbs, err := d.Databases(ctx)
	if err != nil {
		return catalog.Schema{}, nil, err
	}
	want := dbs
	if q.Database != "" {
		want = nil
		for _, db := range dbs {
			if strings.EqualFold(db, q.Database) {
				want = []string{db}
				break
			}
		}
	}
	var agg catalog.Schema
	for _, db := range want {
		s, err := d.DescribeDatabase(ctx, db)
		if err != nil {
			continue
		}
		for i := range s.Tables {
			s.Tables[i].Catalog = db
			agg.Tables = append(agg.Tables, s.Tables[i])
		}
	}
	return agg, dbs, nil
}

// sessionCatalog is the name, as the backend spells it, of the database the session reads; "" when the backend lists no databases (one that keeps a single database).
func sessionCatalog(dbs []string, db string) string {
	for _, d := range dbs {
		if strings.EqualFold(d, db) {
			return d
		}
	}
	return ""
}

func isRuntimeDMV(table string) bool {
	switch strings.ToLower(table) {
	case "dm_exec_sessions", "dm_exec_connections", "dm_exec_requests",
		"dm_exec_query_stats", "dm_os_waiting_tasks", "dm_os_host_info":
		return true
	}
	return false
}

func hasTopLevelComma(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			for i++; i < len(s) && s[i] != '\''; i++ {
			}
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

// probeReaders are the session's counters a bare scalar can read: @@ROWCOUNT, @@ERROR and @@TRANCOUNT; each is nil where there is no session.
type probeReaders struct{ rowCount, lastErr, tranCount func() int64 }

func probe(sql, db string, spid int, rd probeReaders) (tds.Rows, bool, error) {
	text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	u := strings.ToUpper(text)
	if u == "" || strings.HasPrefix(u, "SET ") || strings.HasPrefix(u, "USE ") {
		return nil, true, nil
	}
	if !strings.HasPrefix(u, "SELECT ") {
		return nil, false, nil
	}
	e := strings.TrimSpace(u[len("SELECT "):])
	if hasTopLevelComma(e) {
		return nil, false, nil // multiple select items — not a bare scalar; let the parser handle it
	}
	name := ""
	if i := strings.Index(e, " AS "); i >= 0 {
		q, err := tsql.Parse(text)
		if err != nil || !bareSelectItem(q) {
			return nil, false, nil // a clause written after the alias, or a name the parser refuses: the parser answers
		}
		name = q.Select[0].Alias
		e = strings.TrimSpace(e[:i])
	}
	val, ok := probeValue(e, db, spid, rd)
	if !ok {
		return nil, false, nil
	}
	t := types.Type{Kind: types.String, MaxLen: 255}
	switch val.(type) {
	case int64:
		t = types.Type{Kind: types.Int32}
	case time.Time:
		t = types.Type{Kind: types.Time}
	}
	if e == "@@VERSION" {
		t = types.Type{Kind: types.String, MaxLen: 300, Name: "nvarchar"}
	}
	rs, err := scalarRows(name, t, val)
	return rs, true, err
}

// probeValue answers a bare-SELECT scalar (e.g. `SELECT @@VERSION`). The current-database ones resolve
// here; every other recognized scalar sources its value from the funcs registry (its family file).
func probeValue(e, db string, spid int, rd probeReaders) (any, bool) {
	if db == "" {
		db = "master"
	}
	switch e {
	case "DB_NAME()", "ORIGINAL_DB_NAME()":
		return db, true
	case "@@SPID":
		if spid != 0 {
			return int64(spid), true
		}
	case "@@ROWCOUNT":
		if rd.rowCount != nil {
			return rd.rowCount(), true
		}
	case "@@ERROR":
		if rd.lastErr != nil {
			return rd.lastErr(), true
		}
	case "@@TRANCOUNT":
		if rd.tranCount != nil {
			return rd.tranCount(), true
		}
	}
	name, args := probeCall(e)
	if !isProbeScalar(name) {
		return nil, false
	}
	if name == "SERVERPROPERTY" && !plainTextArg(e) {
		return nil, false // the name is N'...', a text joined from two, a number or NULL: the parser reads it
	}
	if strings.Contains(e, "(") && !tsql.CallCount(name, probeArgCount(e)) {
		return nil, false // a wrong count of arguments is the parser's error
	}
	return functions.Eval(name, args)
}

// probeArgCount is how many arguments the bare call e passes.
func probeArgCount(e string) int {
	i := strings.IndexByte(e, '(')
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(e[i+1:]), ")"))
	switch {
	case inner == "":
		return 0
	case hasTopLevelComma(inner):
		return 1 + strings.Count(inner, ",")
	}
	return 1
}

// probeCall splits a bare scalar into a function name + optional single string argument:
// `@@VERSION` → (@@VERSION, nil); `USER_NAME()` → (USER_NAME, nil); `SERVERPROPERTY('X')` → (SERVERPROPERTY, [X]).
func probeCall(e string) (string, []any) {
	i := strings.IndexByte(e, '(')
	if i < 0 {
		return e, nil
	}
	name := strings.TrimSpace(e[:i])
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(e[i+1:]), ")"))
	if inner == "" {
		return name, nil
	}
	return name, []any{strings.Trim(inner, "'")}
}

// isProbeScalar gates probe to the connection-ping scalars it owns, so other registry functions still
// flow through the normal parser/evaluator (which type their arguments).
func isProbeScalar(name string) bool {
	if strings.HasPrefix(name, "@@") {
		return true
	}
	switch name {
	case "SYSTEM_USER", "CURRENT_USER", "SESSION_USER", "USER", "USER_NAME", "SUSER_NAME", "SUSER_SNAME",
		"HOST_NAME", "APP_NAME", "SCHEMA_NAME", "SERVERPROPERTY":
		return true
	}
	return false
}

func scalarRows(name string, t types.Type, val any) (tds.Rows, error) {
	return exec.Apply([]catalog.Column{{Name: name, Type: t}}, [][]any{{val}}, &tds.Query{})
}
