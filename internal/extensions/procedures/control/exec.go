// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package control is the T-SQL procedural interpreter: it runs a batch that uses control flow
// (IF/WHILE/BEGIN-END/TRY-CATCH/PRINT/RETURN). The engine routes here only when HasControlFlow detects a
// control statement; plain batches keep the flat path. All SQL and expression evaluation is delegated
// back through the routines.Runner seam, so the interpreter adds a layer without touching the query path.
package control

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

const maxWhileIterations = 1_000_000 // runaway guard for WHILE

type flowKind int

const (
	flowNone flowKind = iota
	flowReturn
	flowBreak
	flowContinue
)

type state struct {
	flow    flowKind
	results []tds.Rows
}

type tryKey struct{}

// InTry is whether ctx belongs to the body of a TRY block, whose errors the block catches whatever they would do to the batch outside it.
func InTry(ctx context.Context) bool {
	in, _ := ctx.Value(tryKey{}).(bool)
	return in
}

// failureRunner is a runner that says whether the batch goes on after a statement's error (one that ends only its statement), and answers the place the error takes among the result sets.
type failureRunner interface {
	StatementFailed(ctx context.Context, err error) (tds.Rows, bool)
}

// caughtRunner is a runner that is told of an error a TRY block caught, which can leave the transaction it ran in uncommittable.
type caughtRunner interface {
	Caught(ctx context.Context, err error)
}

// failed ends a statement that raised err: where the runner says the batch goes on, the error becomes the statement's result and the next statement runs, else the error ends the batch.
func (st *state) failed(ctx context.Context, run routines.Runner, err error) error {
	if err == nil {
		return nil
	}
	if f, ok := run.(failureRunner); ok {
		if rows, goOn := f.StatementFailed(ctx, err); goOn {
			st.results = append(st.results, rows)
			return nil
		}
	}
	return err
}

type scope struct {
	vars  map[string]string // @name -> SQL-literal value
	types map[string]string // @name -> declared type, so SET fits the value as DECLARE does
}

var controlLead = map[string]bool{
	"IF": true, "WHILE": true, "BEGIN": true, "RETURN": true, "PRINT": true,
	"THROW": true, "RAISERROR": true, "BREAK": true, "CONTINUE": true,
	"GOTO": true, "WAITFOR": true,
}

// HasControlFlow reports whether sql leads any statement with a control-flow keyword. Conservative:
// BEGIN TRAN(SACTION) is not control flow, and only a keyword at a statement boundary (depth 0) counts.
func HasControlFlow(sql string) bool {
	toks := lex(sql)
	depth := 0
	for i, t := range toks {
		switch t.kind {
		case tParenL:
			depth++
		case tParenR:
			if depth > 0 {
				depth--
			}
		case tWord:
			if depth == 0 {
				kw := strings.ToUpper(t.text)
				if (kw != "BEGIN" || !beginsTran(toks, i)) && controlLead[kw] && !dropIf(toks, i) {
					return true
				}
				// SELECT @v = … is a variable assignment (procedural), not a result-set query, wherever it starts a statement.
				if kw == "SELECT" && selectAssigns(toks, i) {
					return true
				}
				// UPDATE ... SET @v = column sets the variable from the rows it visits, in order.
				if kw == "UPDATE" && updatesVariable(toks, i) {
					return true
				}
				// A variable that takes @@ROWCOUNT takes it where it is set; a batch that is not run in order would read it at the variable's use.
				if (kw == "DECLARE" || kw == "SET" && i+1 < len(toks) && strings.HasPrefix(toks[i+1].text, "@")) && takesRowCount(toks, i) {
					return true
				}
			}
		}
	}
	return false
}

// assignOps are the operators that set a variable in a select list: = and the compound forms.
var assignOps = map[string]bool{"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true, "&=": true, "|=": true, "^=": true}

// selectAssigns is whether the SELECT at toks[i] sets a variable: SELECT [DISTINCT | ALL] [TOP n [PERCENT]] @v = e.
func selectAssigns(toks []tok, i int) bool {
	j := i + 1
	if j < len(toks) && (eqKw(toks[j], "DISTINCT") || eqKw(toks[j], "ALL")) {
		j++
	}
	if j < len(toks) && eqKw(toks[j], "TOP") {
		j++
		if j < len(toks) && toks[j].kind == tParenL {
			for depth := 0; j < len(toks); j++ {
				if toks[j].kind == tParenL {
					depth++
				} else if toks[j].kind == tParenR {
					if depth--; depth == 0 {
						break
					}
				}
			}
		}
		j++
		if j < len(toks) && eqKw(toks[j], "PERCENT") {
			j++
		}
	}
	return j+1 < len(toks) && strings.HasPrefix(toks[j].text, "@") && assignOps[toks[j+1].text]
}

// readDoneRunner is a runner that keeps @@ROWCOUNT: a condition and a PRINT leave it 0 once they have read their expression.
type readDoneRunner interface{ ReadDone(ctx context.Context) }

func readDone(ctx context.Context, run routines.Runner) {
	if r, ok := run.(readDoneRunner); ok {
		r.ReadDone(ctx)
	}
}

// beginsTran is whether the BEGIN at toks[i] opens a transaction (BEGIN TRAN, BEGIN TRANSACTION, BEGIN DISTRIBUTED TRAN), not a block.
func beginsTran(toks []tok, i int) bool {
	if i+1 >= len(toks) {
		return false
	}
	if eqKw(toks[i+1], "DISTRIBUTED") {
		i++
	}
	return i+1 < len(toks) && (eqKw(toks[i+1], "TRAN") || eqKw(toks[i+1], "TRANSACTION"))
}

// updatesVariable reports whether the UPDATE at toks[from] has an @name = item in its SET list.
func updatesVariable(toks []tok, from int) bool {
	depth, inSet, first := 0, false, false
	for j := from + 1; j < len(toks); j++ {
		t := toks[j]
		switch {
		case t.kind == tParenL:
			depth++
		case t.kind == tParenR && depth > 0:
			depth--
		case depth > 0:
		case t.kind == tSemi:
			return false
		case !inSet:
			inSet = eqKw(t, "SET")
			first = inSet
		case first && t.kind == tWord && strings.HasPrefix(t.text, "@") && j+1 < len(toks) && toks[j+1].text == "=":
			return true
		default:
			first = t.text == ","
		}
	}
	return false
}

// takesRowCount reports whether the statement that starts at toks[from] sets a variable from @@ROWCOUNT, @@ERROR, @@TRANCOUNT or XACT_STATE(), which the batch must read where the variable is set.
func takesRowCount(toks []tok, from int) bool {
	for j := from + 1; j+1 < len(toks) && toks[j].kind != tSemi; j++ {
		if toks[j].text == "=" {
			switch strings.ToUpper(toks[j+1].text) {
			case "@@ROWCOUNT", "@@ERROR", "@@TRANCOUNT", "XACT_STATE":
				return true
			}
		}
	}
	return false
}

func Run(ctx context.Context, sql string, run routines.Runner) (tds.Rows, error) {
	rows, err := RunAll(ctx, sql, run)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[len(rows)-1], nil
}

func RunAll(ctx context.Context, sql string, run routines.Runner) ([]tds.Rows, error) {
	blk, err := parse(sql)
	if err != nil {
		return nil, err
	}
	sc := &scope{vars: map[string]string{}, types: map[string]string{}}
	st := &state{}
	if err := execStmt(ctx, blk, sc, run, st); err != nil {
		return st.results, err
	}
	return st.results, nil
}

func execStmt(ctx context.Context, s Stmt, sc *scope, run routines.Runner, st *state) error {
	switch n := s.(type) {
	case *Block:
		for _, inner := range n.Stmts {
			if err := execStmt(ctx, inner, sc, run, st); err != nil {
				return err
			}
			if st.flow != flowNone {
				return nil
			}
		}
	case *Raw:
		if handled, err := trySelectAssign(ctx, n.SQL, sc, run); err != nil || handled {
			return st.failed(ctx, run, err)
		}
		if all, handled, err := tryUpdateAssign(ctx, n.SQL, sc, run); err != nil || handled {
			st.results = append(st.results, all...)
			return err
		}
		all, err := run.ExecAll(ctx, subst(n.SQL, sc))
		st.results = append(st.results, all...)
		return st.failed(ctx, run, err)
	case *Waitfor:
		return execWaitfor(ctx, n)
	case *Declare:
		var failed error
		for _, v := range n.Vars {
			if cols, ok := batch.TableColumns(v.typ); ok {
				sc.vars[v.name] = batch.TableName(v.name)
				if _, err := run.Exec(ctx, "CREATE TABLE "+sc.vars[v.name]+" "+cols); err != nil {
					return err
				}
				continue
			}
			sc.vars[v.name] = nullLiteralForType(v.typ) // typed NULL so columns built from the (unset) var keep their SQL type
			sc.types[v.name] = v.typ
			if v.init != "" && failed == nil { // after a failed value the rest of the statement is declared, with no value
				l, err := evalLit(ctx, run, declaredExpr(v.init, v.typ), sc)
				if err != nil { // the variable is declared all the same, NULL
					if failed == nil {
						failed = err
					}
					continue
				}
				sc.vars[v.name] = l
			}
		}
		if failed != nil {
			return st.failed(ctx, run, failed)
		}
	case *Set:
		lit, err := evalLit(ctx, run, declaredExpr(n.Expr, sc.types[n.Name]), sc)
		if err != nil {
			return st.failed(ctx, run, err)
		}
		sc.vars[n.Name] = lit
	case *Print:
		text, err := printText(ctx, run, n.Expr, sc)
		if err != nil {
			return st.failed(ctx, run, err)
		}
		st.message(ctx, run, routines.Message{State: 1, Text: text, Command: routines.CmdPrint})
		readDone(ctx, run)
	case *Return:
		st.flow = flowReturn
	case *Break:
		st.flow = flowBreak
	case *Continue:
		st.flow = flowContinue
	case *If:
		b, err := evalBool(ctx, run, n.Cond, sc)
		if err != nil { // a condition that raised an error is not true: the ELSE runs where the batch goes on
			if err = st.failed(ctx, run, err); err != nil {
				return err
			}
		}
		if b {
			return execStmt(ctx, n.Then, sc, run, st)
		}
		if n.Else != nil {
			return execStmt(ctx, n.Else, sc, run, st)
		}
	case *While:
		for iter := 0; ; iter++ {
			if iter >= maxWhileIterations {
				return fmt.Errorf("control: WHILE exceeded %d iterations", maxWhileIterations)
			}
			b, err := evalBool(ctx, run, n.Cond, sc)
			if err != nil {
				if err = st.failed(ctx, run, err); err != nil {
					return err
				}
			}
			if !b {
				break
			}
			if err := execStmt(ctx, n.Body, sc, run, st); err != nil {
				return err
			}
			switch st.flow {
			case flowBreak:
				st.flow = flowNone
				return nil
			case flowContinue:
				st.flow = flowNone
			case flowReturn:
				return nil
			}
		}
	case *Try:
		if err := execStmt(context.WithValue(ctx, tryKey{}, true), n.Body, sc, run, st); err != nil {
			st.flow = flowNone
			if c, ok := run.(caughtRunner); ok {
				c.Caught(ctx, err)
			}
			catchCtx := tds.WithError(ctx, errorInfoOf(err))
			return execStmt(catchCtx, n.Catch, sc, run, st)
		}
	case *Throw:
		args := strings.TrimSpace(n.Args)
		if args == "" { // bare THROW: re-raise the current error (valid only inside a CATCH)
			if cur := tds.ErrorFromContext(ctx); cur != nil {
				return &ctrlError{info: cur}
			}
			return fmt.Errorf("control: THROW with no arguments is only valid in a CATCH block")
		}
		info := &tds.ErrorInfo{Number: 50000, Severity: 16, State: 1}
		parts := splitTopCommas(args)
		if len(parts) >= 1 {
			n, err := evalIntArg(ctx, run, parts[0], sc)
			if err != nil {
				return err
			}
			info.Number = n
		}
		if len(parts) >= 2 {
			m, err := evalStrArg(ctx, run, parts[1], sc)
			if err != nil {
				return err
			}
			info.Message = m
		}
		if len(parts) >= 3 {
			if v, err := evalIntArg(ctx, run, parts[2], sc); err == nil {
				info.State = v
			}
		}
		return &ctrlError{info: info}
	case *Raiserror:
		return raiserror(ctx, n, sc, run, st)
	}
	return nil
}

type ctrlError struct {
	info   *tds.ErrorInfo
	raised bool // a RAISERROR: it ends its statement, and SET XACT_ABORT leaves it alone
}

func (e *ctrlError) Error() string { return e.info.Message }

func (e *ctrlError) SQLNumber() int  { return int(e.info.Number) }
func (e *ctrlError) SQLState() uint8 { return uint8(e.info.State) }
func (e *ctrlError) SQLClass() uint8 { return uint8(e.info.Severity) }
func (e *ctrlError) Raised() bool    { return e.raised }

// SQLFate is what the error does to its batch: a RAISERROR ends its statement, a THROW the batch.
func (e *ctrlError) SQLFate() sqlerr.Fate {
	if e.raised {
		return sqlerr.Statement
	}
	return sqlerr.Batch
}

func errorInfoOf(err error) *tds.ErrorInfo {
	if ce, ok := err.(*ctrlError); ok {
		return ce.info
	}
	info := &tds.ErrorInfo{Number: 50000, Message: err.Error(), Severity: 16, State: 1}
	var numbered interface{ SQLNumber() int }
	if errors.As(err, &numbered) && numbered.SQLNumber() > 0 { // an engine error is caught under the number, severity and state it is sent with
		class, state := sqlerr.ClassState(err, numbered.SQLNumber(), info.Message)
		info.Number, info.Severity, info.State = int64(numbered.SQLNumber()), int64(class), int64(state)
	}
	return info
}

func evalIntArg(ctx context.Context, run routines.Runner, expr string, sc *scope) (int64, error) {
	v, err := evalScalar(ctx, run, expr, sc)
	if err != nil {
		return 0, err
	}
	return toInt(v), nil
}

func evalStrArg(ctx context.Context, run routines.Runner, expr string, sc *scope) (string, error) {
	v, err := evalScalar(ctx, run, expr, sc)
	if err != nil || v == nil {
		return "", err
	}
	return fmt.Sprintf("%v", v), nil
}

func evalScalar(ctx context.Context, run routines.Runner, expr string, sc *scope) (any, error) {
	rows, err := run.Exec(ctx, "SELECT ("+subst(expr, sc)+")")
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, nil
	}
	defer rows.Close()
	if rows.Next() {
		v, err := rows.Values()
		if err != nil {
			return nil, err
		}
		if len(v) > 0 {
			return v[0], nil
		}
	}
	return nil, nil
}

func evalBool(ctx context.Context, run routines.Runner, cond string, sc *scope) (bool, error) {
	rows, err := run.Exec(ctx, "SELECT CASE WHEN ("+subst(cond, sc)+") THEN 1 ELSE 0 END")
	if err != nil {
		return false, err
	}
	readDone(ctx, run)
	if rows == nil {
		return false, nil
	}
	defer rows.Close()
	if rows.Next() {
		v, err := rows.Values()
		if err != nil {
			return false, err
		}
		if len(v) > 0 {
			return toInt(v[0]) == 1, nil
		}
	}
	return false, nil
}

// declaredExpr casts a value to its variable's declared text type, whose missing length is 1, not CAST's 30.
func declaredExpr(expr, typ string) string {
	if cast, ok := batch.DeclaredTextType(typ); ok {
		return "CAST((" + expr + ") AS " + cast + ")"
	}
	return expr
}

func evalLit(ctx context.Context, run routines.Runner, expr string, sc *scope) (string, error) {
	v, err := evalScalar(ctx, run, expr, sc)
	if err != nil {
		return "", err
	}
	return litOf(v), nil
}

// litOf renders a runtime value as the SQL literal that subst splices back into statement text.
func litOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		if x {
			return "1"
		}
		return "0"
	case time.Time:
		return "'" + x.Format("2006-01-02 15:04:05.000") + "'"
	case []byte:
		return "0x" + fmt.Sprintf("%x", x)
	}
	return "'" + fmt.Sprintf("%v", v) + "'"
}

func toInt(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case bool:
		if n {
			return 1
		}
	case string:
		i, _ := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i
	}
	return 0
}

// nullLiteralForType renders an uninitialized variable as a typed NULL so result columns keep its SQL type.
func nullLiteralForType(typ string) string {
	t := strings.TrimSpace(typ)
	if t == "" {
		return "NULL"
	}
	if strings.EqualFold(t, "sysname") {
		t = "nvarchar(128)"
	}
	return "CAST(NULL AS " + t + ")"
}

// subst replaces @vars with their bound literal, as a batch does.
func subst(s string, sc *scope) string { return batch.Substitute(s, sc.vars) }
