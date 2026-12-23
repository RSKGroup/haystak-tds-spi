// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// materializeExprs computes each ValueExpr select item into a synthetic appended column.
func materializeExprs(cols []catalog.Column, idx map[string]int, rows [][]any, sel []tds.SelectItem, env *Env) ([]catalog.Column, [][]any, []tds.SelectItem, error) {
	has := false
	for _, it := range sel {
		if it.Expr != nil {
			has = true
			break
		}
	}
	if !has {
		return cols, rows, sel, nil
	}
	newCols := append([]catalog.Column{}, cols...)
	newSel := make([]tds.SelectItem, len(sel))
	type comp struct {
		at int
		ve *tds.ValueExpr
	}
	var comps []comp
	for k, it := range sel {
		if it.Expr == nil {
			newSel[k] = it
			continue
		}
		name := fmt.Sprintf("__expr%d", k)
		newCols = append(newCols, catalog.Column{Name: name, Type: withNonNull(exprType(it.Expr, cols, idx), it.Expr, cols, idx)})
		comps = append(comps, comp{len(newCols) - 1, it.Expr})
		newSel[k] = tds.SelectItem{Column: name, Alias: it.Alias}
		env.markKind(name, env.operandKind(it.Expr))
	}
	out := make([][]any, len(rows))
	for r, row := range rows {
		nr := make([]any, len(newCols))
		copy(nr, row)
		for _, c := range comps {
			v, err := evalValue(idx, row, c.ve, env)
			if err != nil {
				return nil, nil, nil, err
			}
			nr[c.at] = v
		}
		out[r] = nr
	}
	return newCols, out, newSel, nil
}

// materializeAggArgs evaluates each aggregate's expression argument (e.g. MAX(CASE …)) into a synthetic
// appended column and rewrites the item to aggregate that column, so the column-based fold can run.
func materializeAggArgs(cols []catalog.Column, idx map[string]int, rows [][]any, sel []tds.SelectItem, env *Env) ([]catalog.Column, [][]any, []tds.SelectItem, error) {
	has := false
	for _, it := range sel {
		if it.Agg != tds.AggNone && it.ArgExpr != nil {
			has = true
			break
		}
	}
	if !has {
		return cols, rows, sel, nil
	}
	newCols := append([]catalog.Column{}, cols...)
	newSel := make([]tds.SelectItem, len(sel))
	type comp struct {
		at int
		ve *tds.ValueExpr
	}
	var comps []comp
	for k, it := range sel {
		newSel[k] = it
		if it.Agg == tds.AggNone || it.ArgExpr == nil {
			continue
		}
		name := fmt.Sprintf("__agg%d", k)
		newCols = append(newCols, catalog.Column{Name: name, Type: exprType(it.ArgExpr, cols, idx)})
		comps = append(comps, comp{len(newCols) - 1, it.ArgExpr})
		newSel[k].Arg = name
		newSel[k].ArgExpr = nil
		env.markKind(name, env.operandKind(it.ArgExpr))
	}
	out := make([][]any, len(rows))
	for r, row := range rows {
		nr := make([]any, len(newCols))
		copy(nr, row)
		for _, c := range comps {
			v, err := evalValue(idx, row, c.ve, env)
			if err != nil {
				return nil, nil, nil, err
			}
			nr[c.at] = v
		}
		out[r] = nr
	}
	return newCols, out, newSel, nil
}

func hasOrderExpr(order []tds.OrderItem) bool {
	for _, o := range order {
		if o.Expr != nil {
			return true
		}
	}
	return false
}

// materializeOrderExprs computes each expression ORDER BY term into a synthetic appended column and
// rewrites the term to reference it, so the column-indexed sorter can order by it.
func materializeOrderExprs(cols []catalog.Column, idx map[string]int, rows [][]any, order []tds.OrderItem, env *Env) ([]catalog.Column, [][]any, map[string]int, []tds.OrderItem, error) {
	newCols := append([]catalog.Column{}, cols...)
	newOrder := append([]tds.OrderItem{}, order...)
	type comp struct {
		at int
		ve *tds.ValueExpr
	}
	var comps []comp
	for k := range newOrder {
		if newOrder[k].Expr == nil {
			continue
		}
		name := fmt.Sprintf("__ord%d", k)
		newCols = append(newCols, catalog.Column{Name: name, Type: exprType(newOrder[k].Expr, cols, idx)})
		comps = append(comps, comp{len(newCols) - 1, newOrder[k].Expr})
		env.markKind(name, env.operandKind(newOrder[k].Expr))
		newOrder[k] = tds.OrderItem{Column: name, Desc: newOrder[k].Desc, CaseSensitive: newOrder[k].CaseSensitive}
	}
	out := make([][]any, len(rows))
	for r, row := range rows {
		nr := make([]any, len(newCols))
		copy(nr, row)
		for _, c := range comps {
			v, err := evalValue(idx, row, c.ve, env)
			if err != nil {
				return nil, nil, nil, nil, err
			}
			nr[c.at] = v
		}
		out[r] = nr
	}
	return newCols, out, indexCols(newCols), newOrder, nil
}

// materializeGroupExprs computes each GROUP BY expression into an appended column named by its GroupExpr, which GroupBy already lists.
func materializeGroupExprs(cols []catalog.Column, idx map[string]int, rows [][]any, groups []tds.GroupExpr, env *Env) ([]catalog.Column, [][]any, error) {
	if len(groups) == 0 {
		return cols, rows, nil
	}
	newCols := append([]catalog.Column{}, cols...)
	for _, g := range groups {
		newCols = append(newCols, catalog.Column{Name: g.Name, Type: exprType(g.Expr, cols, idx)})
	}
	out := make([][]any, len(rows))
	for r, row := range rows {
		nr := make([]any, len(newCols))
		copy(nr, row)
		for k, g := range groups {
			v, err := evalValue(idx, row, g.Expr, env)
			if err != nil {
				return nil, nil, err
			}
			nr[len(cols)+k] = v
		}
		out[r] = nr
	}
	return newCols, out, nil
}

// FoldConst evaluates an expression that reads no column, subquery, aggregate or env scalar; ok is false otherwise.
func FoldConst(ve *tds.ValueExpr) (any, bool) {
	if !isConst(ve) {
		return nil, false
	}
	v, err := evalValue(nil, nil, ve, nil)
	return v, err == nil
}

func isConst(ve *tds.ValueExpr) bool {
	if ve == nil {
		return true
	}
	switch ve.Kind {
	case tds.ValCol, tds.ValSubquery, tds.ValWindow:
		return false
	case tds.ValFunc:
		if aggFuncFromName(ve.Func) != tds.AggNone || slices.Contains(envScalars, ve.Func) || strings.HasPrefix(ve.Func, "@@") {
			return false
		}
	case tds.ValCase:
		for _, w := range ve.Whens {
			if w.Cond != nil || !isConst(w.Match) || !isConst(w.Result) {
				return false
			}
		}
	}
	if !isConst(ve.Left) || !isConst(ve.Right) || !isConst(ve.Operand) || !isConst(ve.Else) {
		return false
	}
	for _, a := range ve.Args {
		if !isConst(a) {
			return false
		}
	}
	return true
}

func evalValue(idx map[string]int, row []any, ve *tds.ValueExpr, env *Env) (any, error) {
	v, err := evalValueOf(idx, row, ve, env)
	if err != nil {
		return env.arithNull(v, err)
	}
	return v, err
}

func evalValueOf(idx map[string]int, row []any, ve *tds.ValueExpr, env *Env) (any, error) {
	switch ve.Kind {
	case tds.ValLit:
		return litOf(ve), nil
	case tds.ValCol:
		i, ok := resolveCol(idx, ve.Col)
		if !ok {
			return nil, &sqlError{207, "Invalid column name '" + bareName(ve.Col) + "'."}
		}
		return row[i], nil
	case tds.ValBinary:
		if ve.Op == "~" {
			r, err := evalValue(idx, row, ve.Right, env)
			if err != nil {
				return nil, err
			}
			return bitNotValue(r, env.classOf(ve.Right)), nil
		}
		ve = arithCast(ve, env)
		l, err := evalValue(idx, row, ve.Left, env)
		if err != nil {
			return nil, err
		}
		r, err := evalValue(idx, row, ve.Right, env)
		if err != nil {
			return nil, err
		}
		if out, ok, err := moneyArithmetic(ve, l, r, env); ok {
			return out, err
		}
		if out, ok, err := negateValue(ve, r, env); ok {
			return out, err
		}
		if ve.Op == "%" {
			var err error
			if l, r, err = moduloConvert(ve, l, r, env); err != nil {
				return nil, err
			}
		}
		if out, ok, err := binaryArithmetic(ve, l, r, env); ok {
			return out, err
		}
		if out, ok, err := decimalBinary(ve.Op, l, r, ve.Left, ve.Right, env); ok {
			return out, err
		}
		if out, ok, err := dateArithmetic(ve, l, r, env); ok {
			return out, err
		}
		if out, ok, err := wholeArithmetic(ve, l, r, env); ok {
			return out, err
		}
		if out, ok, err := floatArithmetic(ve, l, r, env); ok {
			return out, err
		}
		return evalBinary(ve.Op, l, r), nil
	case tds.ValFunc:
		args := make([]any, len(ve.Args))
		for i, a := range ve.Args {
			v, err := evalValue(idx, row, a, env)
			if err != nil {
				return nil, err
			}
			args[i] = v
		}
		if err := tzoffsetOfAColumn(ve, env); err != nil {
			return nil, err
		}
		if ve.Func == "ABS" {
			if err := absOverflow(ve, args, env); err != nil {
				return nil, err
			}
		}
		if ve.Func == "CHOOSE" && len(args) > 0 {
			var err error
			if args[0], err = chooseIndex(ve.Args[0], args[0], env); err != nil {
				return nil, err
			}
		}
		if ve.Func == "FORMAT" {
			return formatCall(ve, args, env)
		}
		if ve.Func == "CHECKSUM" || ve.Func == "BINARY_CHECKSUM" {
			if out, handled, err := checksumCall(ve, args, env); handled {
				return out, err
			}
		}
		if ve.Func == "DATEADD" && len(args) == 3 {
			var err error
			if args[1], err = moneyAmount(ve.Args[1], args[1], env); err != nil {
				return nil, err
			}
			if err = dateAddText(ve, args, env); err != nil {
				return nil, err
			}
		}
		if err := datePartError(ve, args, env); err != nil {
			return nil, err
		}
		if err := dateTextArgs(ve, args, env); err != nil {
			return nil, err
		}
		if err := fromPartsArgError(ve, args); err != nil {
			return nil, err
		}
		if pos := functions.TextParams(ve.Func); pos != nil {
			if err := textArgs(ve.Func, ve.Args, args, pos, env); err != nil {
				return nil, err
			}
		}
		if err := lengthArgError(ve, args, env); err != nil {
			return nil, err
		}
		if out, ok, err := binaryFunc(ve, args, env); ok {
			return out, err
		}
		if out, ok, err := guidNullif(ve, args, env); ok {
			return out, err
		}
		if out, ok, err := timeNullif(ve, args, env); ok {
			return out, err
		}
		if out, ok, err := moneyFunc(ve, args, env); ok {
			return out, err
		}
		if out, ok, err := mathFunc(ve, args, env); ok {
			return out, err
		}
		if err := floatArgs(ve, args, env); err != nil {
			return nil, err
		}
		if out, ok := nationalTextFunc(ve, args, env); ok {
			return out, nil
		}
		out := evalFunc(ve.Func, args, env)
		if err, raised := out.(error); raised {
			return nil, err
		}
		if ve.Func == "DATEADD" {
			var err error
			if out, err = dateAddResult(ve, args, out, env); err != nil {
				return nil, err
			}
		}
		if err := floatFuncError(ve.Func, args, out); err != nil {
			return nil, err
		}
		if n, whole := out.(int64); whole && ve.Func == "DATEDIFF" && (n < math.MinInt32 || n > math.MaxInt32) {
			return nil, errDatediffOverflow
		}
		if ve.Func == "ISNULL" || ve.Func == "COALESCE" || ve.Func == "CHOOSE" {
			return env.chosen(idx, row, ve, out, chosenArg(ve, args))
		}
		return out, nil
	case tds.ValCase:
		for _, w := range ve.Whens {
			matched := false
			if w.Cond != nil {
				ok, err := evalExpr(idx, row, w.Cond, env)
				if err != nil {
					return nil, err
				}
				matched = ok
			} else {
				ov, err := evalValue(idx, row, ve.Operand, env)
				if err != nil {
					return nil, err
				}
				mv, err := evalValue(idx, row, w.Match, env)
				if err != nil {
					return nil, err
				}
				if ov, mv, err = timeNumberValues(env, ve.Operand, w.Match, ov, mv); err != nil {
					return nil, err
				}
				opNational, matchNational := isNationalType(env.typeOf(ve.Operand)), isNationalType(env.typeOf(w.Match))
				ov, mv = binaryNationalValues(ov, mv, opNational, matchNational)
				if c, ok := compareCS(ov, mv, false, opNational || matchNational); ok && c == 0 {
					matched = true
				}
			}
			if matched {
				v, err := evalValue(idx, row, w.Result, env)
				if err != nil {
					return nil, err
				}
				return env.chosen(idx, row, ve, v, w.Result)
			}
		}
		if ve.Else != nil {
			v, err := evalValue(idx, row, ve.Else, env)
			if err != nil {
				return nil, err
			}
			return env.chosen(idx, row, ve, v, ve.Else)
		}
		return nil, nil
	case tds.ValCast:
		return convertCall(idx, row, ve, env)
	case tds.ValSubquery:
		if ve.Sub == nil {
			return nil, nil
		}
		if env == nil || env.Sub == nil {
			return nil, errNoSubRunner
		}
		rows, err := env.Sub(row, idx, env.srcCols, ve.Sub)
		if err != nil {
			return nil, err
		}
		if len(rows) > 1 {
			return nil, errSubqueryMany
		}
		if len(rows) > 0 && len(rows[0]) > 0 {
			return rows[0][0], nil
		}
		return nil, nil
	case tds.ValWindow:
		return nil, errWindowPlacement
	}
	return nil, nil
}

func evalBinary(op string, l, r any) any {
	if op == "+" {
		if ls, ok := l.(string); ok {
			if rs, ok := r.(string); ok {
				return ls + rs
			}
		}
	}
	if li, ok := l.(int64); ok {
		if ri, ok := r.(int64); ok {
			switch op {
			case "+":
				return li + ri
			case "-":
				return li - ri
			case "*":
				return li * ri
			case "/":
				if ri == 0 {
					return nil
				}
				return li / ri
			case "%":
				if ri == 0 {
					return nil
				}
				return li % ri
			case "&":
				return li & ri
			case "|":
				return li | ri
			case "^":
				return li ^ ri
			}
		}
	}
	lf, lok := toFloatOk(l)
	rf, rok := toFloatOk(r)
	if lok && rok {
		switch op {
		case "+":
			return lf + rf
		case "-":
			return lf - rf
		case "*":
			return lf * rf
		case "/":
			if rf == 0 {
				return nil
			}
			return lf / rf
		}
	}
	return nil
}

// dateArithmetic is a time beside a number under + or - (n + time and time - n too, not n - time), typed as SQL Server types the time: a datetime moves by the days, a fraction counted in ticks, a smalldatetime stays on its minute and reads the number as a smalldatetime first (error 8115 for one below 1900-01-01), and a date, time, datetime2 or datetimeoffset is the type clash of error 206; a result outside the type is error 8115. ok is false when the operands are not a time and a number.
func dateArithmetic(ve *tds.ValueExpr, l, r any, env *Env) (out any, ok bool, err error) {
	if ve.Op != "+" && ve.Op != "-" {
		return nil, false, nil
	}
	if out, ok, err := timeDifference(ve, l, r, env); ok {
		return out, true, err
	}
	t, tok := l.(time.Time)
	timeSide, numSide, n := ve.Left, ve.Right, r
	if !tok {
		if ve.Op != "+" {
			return nil, false, nil
		}
		t, tok = r.(time.Time)
		timeSide, numSide, n = ve.Right, ve.Left, l
	}
	f, nok := dayCount(n)
	if !tok || !nok {
		return nil, false, nil
	}
	name, _ := temporalType(timeSide, env)
	switch name {
	case "date", "time", "datetime2", "datetimeoffset":
		return nil, true, &sqlError{206, "Operand type clash: " + name + " is incompatible with " + numberTypeName(numSide, n, env)}
	}
	small := name == "smalldatetime"
	if small {
		if own, ok := daysTicks(f); !ok {
			return nil, true, overflowTo("smalldatetime")
		} else if _, err := ticksTime(own, true); err != nil {
			return nil, true, overflowTo("smalldatetime")
		}
	}
	if ve.Op == "-" {
		f = -f
	}
	ticks, ok := daysTicks(f)
	if !ok {
		return nil, true, overflowTo(datetimeKind(small))
	}
	res, err := ticksTime(datetimeTicks(t)+ticks, small)
	if err != nil {
		return nil, true, overflowTo(datetimeKind(small))
	}
	return res, true, nil
}

func datetimeKind(small bool) string {
	if small {
		return "smalldatetime"
	}
	return "datetime"
}

// typeName is the SQL name of a number type, "" for any other.
func typeName(t types.Type) string {
	switch {
	case t.Name != "" && isNumberType(t.Kind):
		return strings.ToLower(t.Name)
	case t.Kind == types.Int8:
		return "tinyint"
	case t.Kind == types.Int16:
		return "smallint"
	case t.Kind == types.Int32:
		return "int"
	case t.Kind == types.Int64:
		return "bigint"
	case t.Kind == types.Decimal:
		return "decimal"
	case t.Kind == types.Float64:
		return "float"
	}
	return ""
}

// numberTypeName is the SQL type of a number operand as error 206 names it: the type a cast or a column declares, else the one SQL Server gives the literal or the value (int, bigint, numeric or float).
func numberTypeName(ve *tds.ValueExpr, v any, env *Env) string {
	switch ve.Kind {
	case tds.ValCast:
		switch c := strings.ToLower(ve.Cast); c {
		case "tinyint", "smallint", "int", "bigint", "real", "float", "money", "smallmoney", "decimal", "numeric":
			return c
		}
	case tds.ValLit:
		if ve.LitType != nil {
			if name := typeName(*ve.LitType); name != "" {
				return name
			}
		}
	case tds.ValSubquery:
		if ve.SubType != nil {
			if name := typeName(*ve.SubType); name != "" {
				return name
			}
		}
	case tds.ValCol:
		if env != nil && env.colType != nil {
			if t, ok := env.colType(ve.Col); ok {
				switch {
				case t.Name != "":
					return strings.ToLower(t.Name)
				case t.Kind == types.Int8:
					return "tinyint"
				case t.Kind == types.Int16:
					return "smallint"
				case t.Kind == types.Int32:
					return "int"
				case t.Kind == types.Int64:
					return "bigint"
				case t.Kind == types.Decimal:
					return "decimal"
				}
			}
		}
	}
	if v == nil && env != nil && env.plans != nil {
		switch t := env.typeOf(ve); t.Kind {
		case types.Int8:
			return "tinyint"
		case types.Int16:
			return "smallint"
		case types.Int32:
			return "int"
		case types.Int64:
			return "bigint"
		case types.Decimal:
			return "numeric"
		}
	}
	switch x := v.(type) {
	case int64:
		if ve.Kind == tds.ValLit && (x < -2147483648 || x > 2147483647) {
			return "numeric"
		}
		if x < -2147483648 || x > 2147483647 {
			return "bigint"
		}
		return "int"
	case sqlvalue.Decimal:
		return "numeric"
	}
	return "float"
}

// envScalars are the catalog scalars resolved against *Env below, not via the registry; keep in lockstep with evalFunc.
var envScalars = []string{
	"OBJECT_NAME", "DB_NAME", "COL_NAME", "COL_LENGTH",
	"COLUMNPROPERTY", "OBJECTPROPERTY", "OBJECTPROPERTYEX", "OBJECT_DEFINITION",
	"INDEXPROPERTY", "INDEXKEY_PROPERTY", "DATABASE_PRINCIPAL_ID", "USER_ID",
	"ERROR_MESSAGE", "ERROR_NUMBER", "ERROR_SEVERITY", "ERROR_STATE", "ERROR_LINE", "ERROR_PROCEDURE",
}

// EnvScalarNames returns the env-resolved scalar functions, sorted.
func EnvScalarNames() []string {
	out := append([]string(nil), envScalars...)
	sort.Strings(out)
	return out
}

func evalFunc(name string, a []any, env *Env) any {
	switch name {
	case "OBJECT_NAME":
		if env != nil && env.ObjectName != nil && len(a) >= 1 {
			if id, ok := toInt(a[0]); ok {
				if n, ok := env.ObjectName(id); ok {
					return n
				}
			}
		}
		return nil
	case "DB_NAME":
		if len(a) == 0 || a[0] == nil {
			if env != nil {
				return env.CurrentDB
			}
			return nil
		}
		if env != nil && env.DBName != nil {
			if id, ok := toInt(a[0]); ok {
				if n, ok := env.DBName(id); ok {
					return n
				}
			}
		}
		return nil
	case "COL_NAME":
		if env != nil && env.Table != nil && len(a) >= 2 {
			oid, ok1 := toInt(a[0])
			cid, ok2 := toInt(a[1])
			if ok1 && ok2 {
				if t, ok := env.Table(oid); ok && cid >= 1 && int(cid) <= len(t.Columns) {
					return t.Columns[cid-1].Name
				}
			}
		}
		return nil
	case "COL_LENGTH":
		if env != nil && env.Table != nil && len(a) >= 2 {
			tbl, _ := a[0].(string)
			col, _ := a[1].(string)
			if t, ok := env.Table(functions.ObjectID(tbl)); ok {
				for _, c := range t.Columns {
					if strings.EqualFold(c.Name, col) {
						return colByteLen(c.Type)
					}
				}
			}
		}
		return nil
	case "COLUMNPROPERTY":
		if env != nil && env.Table != nil && len(a) >= 3 {
			if oid, ok := toInt(a[0]); ok {
				col, _ := a[1].(string)
				prop, _ := a[2].(string)
				if t, ok := env.Table(oid); ok {
					for i, c := range t.Columns {
						if strings.EqualFold(c.Name, col) {
							c.Type.Nullable = ColumnNullable(c, t.Columns)
							return columnProperty(c, i+1, prop)
						}
					}
				}
			}
		}
		return nil
	case "OBJECTPROPERTY", "OBJECTPROPERTYEX":
		if env != nil && env.ObjectProp != nil && len(a) >= 2 {
			if oid, ok := toInt(a[0]); ok {
				prop, _ := a[1].(string)
				if v, ok := env.ObjectProp(oid, prop); ok {
					return v
				}
			}
		}
		return nil
	case "OBJECT_DEFINITION":
		if env != nil && env.RoutineDef != nil && len(a) >= 1 {
			if oid, ok := toInt(a[0]); ok {
				if def, ok := env.RoutineDef(oid); ok {
					return def
				}
			}
		}
		return nil
	case "DATABASE_PRINCIPAL_ID", "USER_ID":
		if env == nil || env.DBUserID == nil {
			v, _ := functions.Eval(name, a) // with no session, USER_ID answers dbo and the other is not known
			return v
		}
		if len(a) > 0 && a[0] == nil {
			return nil
		}
		name := ""
		if len(a) > 0 {
			name = toStr(a[0])
		}
		if id, ok := env.DBUserID(name); ok {
			return id
		}
		return nil
	case "INDEXPROPERTY":
		if env != nil && env.Table != nil && len(a) >= 3 {
			if oid, ok := toInt(a[0]); ok {
				name, _ := a[1].(string)
				prop, _ := a[2].(string)
				if t, ok := env.Table(oid); ok {
					ixs := TableIndexes(t)
					ids := IndexIDs(ixs)
					if a[1] == nil {
						// no name is the heap, which a table with no clustered index is
						if !anyIndex(ixs, func(ix catalog.Index) bool { return ix.Clustered }) {
							return indexProperty(catalog.Index{}, 0, prop)
						}
						return nil
					}
					name = strings.TrimRight(name, " ")
					for i, ix := range ixs {
						if strings.EqualFold(ix.Name, name) {
							return indexProperty(ix, ids[i], prop)
						}
					}
				}
			}
		}
		return nil
	case "ERROR_MESSAGE":
		if env != nil && env.Error != nil {
			return env.Error.Message
		}
		return nil
	case "ERROR_NUMBER":
		if env != nil && env.Error != nil {
			return env.Error.Number
		}
		return nil
	case "ERROR_SEVERITY":
		if env != nil && env.Error != nil {
			return env.Error.Severity
		}
		return nil
	case "ERROR_STATE":
		if env != nil && env.Error != nil {
			return env.Error.State
		}
		return nil
	case "ERROR_LINE":
		if env != nil && env.Error != nil {
			return env.Error.Line
		}
		return nil
	case "ERROR_PROCEDURE":
		if env != nil && env.Error != nil && env.Error.Procedure != "" {
			return env.Error.Procedure
		}
		return nil
	case "INDEXKEY_PROPERTY":
		if env != nil && env.Table != nil && len(a) >= 4 {
			oid, ok1 := toInt(a[0])
			iid, ok2 := toInt(a[1])
			ord, ok3 := toInt(a[2])
			prop, _ := a[3].(string)
			if ok1 && ok2 && ok3 {
				if t, ok := env.Table(oid); ok && iid >= 1 && int(iid) <= len(t.Indexes) {
					return indexKeyProperty(t.Indexes[iid-1], t, int(ord), prop)
				}
			}
		}
		return nil
	}
	if name == "@@SPID" && env != nil && env.SPID != 0 {
		return int64(env.SPID)
	}
	if name == "@@ROWCOUNT" && env != nil && env.RowCount != nil {
		return env.RowCount()
	}
	if name == "@@ERROR" && env != nil && env.LastError != nil {
		return env.LastError()
	}
	if name == "@@TRANCOUNT" && env != nil && env.TranCount != nil {
		return env.TranCount()
	}
	if name == "XACT_STATE" && env != nil && env.XactState != nil {
		return env.XactState()
	}
	if name == "OBJECT_ID" && env != nil && env.ObjectID != nil {
		return objectIDOf(a, env.ObjectID)
	}
	if name == "DATABASEPROPERTYEX" && env != nil && env.DBReadOnly != nil && len(a) >= 2 {
		return databasePropertyOf(a, env.DBReadOnly)
	}
	// Everything else (string / numeric / date / logical / catalog scalars) lives in its family file
	// under catalog/funcs and resolves through the registry — see that package's *.go.
	if v, ok := functions.Eval(name, a); ok {
		return v
	}
	return nil
}

// databasePropertyOf is DATABASEPROPERTYEX(database, property) for a backend that says which of its databases are read-only: NULL for a NULL database and for a database the backend does not have, the Updateability of a database that is there, and the function's own answer for any other property.
func databasePropertyOf(a []any, mode func(string) (bool, bool)) any {
	name, _ := a[0].(string)
	readOnly, ok := mode(strings.TrimRight(name, " "))
	if !ok {
		return nil
	}
	if prop, _ := a[1].(string); strings.EqualFold(strings.TrimRight(prop, " "), "Updateability") {
		if readOnly {
			return "READ_ONLY"
		}
		return "READ_WRITE"
	}
	v, _ := functions.Eval("DATABASEPROPERTYEX", a)
	return v
}

// objectIDOf is OBJECT_ID(name [, type]): NULL for a NULL argument, a name that names no object and a type the object is not.
func objectIDOf(a []any, resolve ObjectIDFunc) any {
	if len(a) == 0 || a[0] == nil {
		return nil
	}
	name, _ := a[0].(string)
	typ, hasType := "", false
	if len(a) > 1 {
		if a[1] == nil {
			return nil
		}
		typ, _ = a[1].(string)
		hasType = true
	}
	if id, ok := resolve(name, typ, hasType); ok {
		return id
	}
	return nil
}

// CatalogResolvers builds the OBJECT_NAME/DB_NAME reverse maps from a backend's tables, routines, and
// database list, so id→name lookups match the ids OBJECT_ID/DB_ID emit.
func CatalogResolvers(schema catalog.Schema, routines []*tds.Routine, dbs []string) (object, db func(int64) (string, bool)) {
	objs := map[int64]string{}
	for _, t := range schema.Tables {
		objs[functions.ObjectID(t.Name)] = t.Name
	}
	for _, r := range routines {
		objs[functions.ObjectID(r.Name)] = r.Name
	}
	for _, c := range Constraints(schema) {
		objs[functions.ObjectID(c.Name)] = c.Name
	}
	dbm := map[int64]string{1: "master", 2: "tempdb", 3: "model", 4: "msdb"}
	for _, d := range dbs {
		dbm[functions.DBIDForList(d, dbs)] = d
	}
	object = func(id int64) (string, bool) { n, ok := objs[id]; return n, ok }
	db = func(id int64) (string, bool) { n, ok := dbm[id]; return n, ok }
	return object, db
}

// CatalogObjects builds the COL_* resolver: a table-by-object-id lookup keyed by the ids OBJECT_ID emits.
func CatalogObjects(schema catalog.Schema) func(int64) (catalog.Table, bool) {
	tbls := map[int64]catalog.Table{}
	for _, t := range schema.Tables {
		tbls[functions.ObjectID(t.Name)] = t
	}
	return func(id int64) (catalog.Table, bool) { t, ok := tbls[id]; return t, ok }
}

// RoutineDefs builds the OBJECT_DEFINITION resolver: object_id -> reconstructed CREATE text.
func RoutineDefs(rts []*tds.Routine) func(int64) (string, bool) {
	defs := map[int64]string{}
	for _, r := range rts {
		defs[functions.ObjectID(r.Name)] = routines.ScriptDefinition(r)
	}
	return func(id int64) (string, bool) { d, ok := defs[id]; return d, ok }
}

func routineKindCode(k tds.RoutineKind) string {
	switch k {
	case tds.RoutineView:
		return "V"
	case tds.RoutineProc:
		return "P"
	case tds.RoutineFunc:
		return "FN"
	case tds.RoutineTrigger:
		return "TR"
	}
	return ""
}

// colByteLen is COL_LENGTH's contract: the column's defined storage width in bytes, -1 for max.
func colByteLen(t types.Type) int64 { return systypes.Len(t) }

func indexProperty(ix catalog.Index, id int64, prop string) any {
	switch strings.ToLower(prop) {
	case "indexid":
		return id
	case "isclustered":
		return boolToInt(ix.Clustered)
	case "isunique":
		return boolToInt(ix.Unique)
	case "ispadindex", "isdisabled", "isautostatistics", "isfulltextkey", "isstatistics", "ishypothetical", "isrowlockdisallowed", "ispagelockdisallowed", "indexfillfactor":
		return int64(0)
	}
	return nil
}

func indexKeyProperty(ix catalog.Index, t catalog.Table, ordinal int, prop string) any {
	if ordinal < 1 || ordinal > len(ix.Columns) {
		return nil
	}
	switch strings.ToLower(prop) {
	case "columnid":
		for i, c := range t.Columns {
			if strings.EqualFold(c.Name, ix.Columns[ordinal-1]) {
				return int64(i + 1)
			}
		}
		return nil
	case "isdescending":
		return int64(0)
	}
	return nil
}

func columnProperty(c catalog.Column, ordinal int, prop string) any {
	switch strings.ToLower(prop) {
	case "allowsnull":
		return boolToInt(c.Type.Nullable)
	case "columnid":
		return int64(ordinal)
	case "precision":
		return int64(c.Type.Precision)
	case "scale":
		return int64(c.Type.Scale)
	case "charmaxlen":
		if (c.Type.Kind == types.String || c.Type.Kind == types.Bytes) && c.Type.MaxLen > 0 {
			return int64(c.Type.MaxLen)
		}
		return int64(-1)
	case "isidentity":
		return boolToInt(c.Identity)
	case "iscomputed":
		return boolToInt(c.Computed != "")
	}
	return nil
}

func boolToInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func castValue(v any, typ string) any {
	if v == nil {
		return nil
	}
	switch typ {
	case "INT", "BIGINT", "SMALLINT", "TINYINT":
		if i, ok := toInt(v); ok {
			return i
		}
		if s, ok := v.(string); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
				return n
			}
		}
		return nil
	case "FLOAT", "REAL", "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY":
		if f, ok := toFloatOk(v); ok {
			return f
		}
		if s, ok := v.(string); ok {
			if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
				return f
			}
		}
		return nil
	case "BIT":
		if i, ok := toInt(v); ok {
			return i != 0
		}
		if s, ok := v.(string); ok && s != "" {
			return !strings.EqualFold(s, "false") && s != "0"
		}
		return nil
	case "VARCHAR", "NVARCHAR", "CHAR", "NCHAR", "TEXT", "NTEXT":
		return toStr(v)
	}
	return v
}

// dayCountType says a type is one a datetime counts days in: a number or a bit.
func dayCountType(t types.Type) bool {
	switch t.Kind {
	case types.Int8, types.Int16, types.Int32, types.Int64, types.Float64, types.Decimal, types.Bool:
		return true
	}
	return false
}

// plusDaysType is the type of datetime + n, n + datetime and datetime - n: the date's own type.
func plusDaysType(op string, lt, rt types.Type) (types.Type, bool) {
	number := dayCountType
	switch {
	case lt.Kind == types.Time && number(rt) && (op == "+" || op == "-"):
		return lt, true
	case rt.Kind == types.Time && number(lt) && op == "+":
		return rt, true
	}
	return types.Type{}, false
}

// typeMemo holds the type of each operation exprType has read in one call, as a + b + c + ... reads its left side again at every step.
type typeMemo struct{ m map[*tds.ValueExpr]types.Type }

func exprType(ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int) types.Type {
	if ve.Kind == tds.ValLit || ve.Kind == tds.ValCol {
		return exprTypeOf(nil, ve, cols, idx)
	}
	return exprTypeIn(&typeMemo{}, ve, cols, idx)
}

func exprTypeIn(m *typeMemo, ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int) types.Type {
	if ve.Kind != tds.ValBinary {
		return exprTypeOf(m, ve, cols, idx)
	}
	if t, ok := m.m[ve]; ok {
		return t
	}
	t := exprTypeOf(m, ve, cols, idx)
	if m.m == nil {
		m.m = map[*tds.ValueExpr]types.Type{}
	}
	m.m[ve] = t
	return t
}

func exprTypeOf(m *typeMemo, ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int) types.Type {
	switch ve.Kind {
	case tds.ValLit:
		if ve.LitType != nil {
			return *ve.LitType
		}
		if ve.National {
			return nationalText255
		}
		switch n := ve.Lit.(type) {
		case nil:
			return types.Type{Kind: types.Unknown, Nullable: true} // untyped NULL — ISNULL/COALESCE takes the other arg's type
		case int64:
			if ve.Dec != nil {
				return decimalType(ve.Dec.Precision(), ve.Dec.Scale())
			}
			if n >= -2147483648 && n <= 2147483647 {
				return types.Type{Kind: types.Int32}
			}
			return types.Type{Kind: types.Int64}
		case float64:
			if ve.Dec != nil {
				return decimalType(ve.Dec.Precision(), ve.Dec.Scale())
			}
			return types.Type{Kind: types.Float64}
		case []byte:
			return binaryLiteralType(n)
		}
		return types.Type{Kind: types.String, MaxLen: 255}
	case tds.ValCol:
		if i, ok := resolveCol(idx, ve.Col); ok {
			return cols[i].Type
		}
		return types.Type{Kind: types.String, MaxLen: 255}
	case tds.ValSubquery:
		if ve.SubType != nil {
			return *ve.SubType
		}
		return types.Type{Kind: types.String, MaxLen: 255}
	case tds.ValBinary:
		lt := exprTypeIn(m, ve.Left, cols, idx)
		rt := exprTypeIn(m, ve.Right, cols, idx)
		if ve.Op == "~" {
			return bitNotType(rt)
		}
		if arithOp(ve.Op) && (lt.Kind == types.Bool || lt.Kind == types.String || rt.Kind == types.Bool || rt.Kind == types.String) {
			env := typingEnv(cols, idx)
			env.memo = m
			if c := arithCast(ve, env); c != ve {
				return exprTypeIn(m, c, cols, idx)
			}
		}
		if t, ok := moneyBinaryType(ve.Op, moneySide(ve.Left, lt), moneySide(ve.Right, rt)); ok {
			return t
		}
		if ve.Unary {
			if t, ok := negateType(rt); ok {
				return t
			}
		}
		if t, ok := binaryBinaryType(ve.Op, ve.Left, ve.Right, lt, rt); ok {
			return t
		}
		if p, s, dec, ok := decimalDigits(ve, func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok && dec && (lt.Kind == types.String || rt.Kind == types.String) {
			return decimalType(p, s)
		}
		if ve.Op == "+" && lt.Kind == types.String {
			if isNationalType(lt) || rt.Kind == types.String && isNationalType(rt) {
				return nationalText255
			}
			return types.Type{Kind: types.String, MaxLen: 255}
		}
		if t, ok := nullTimeType(ve, lt, rt); ok {
			return t
		}
		if t, ok := plusDaysType(ve.Op, lt, rt); ok {
			return t
		}
		if t, ok := timeDifferenceType(ve.Op, lt, rt); ok {
			return t
		}
		if p, s, dec, ok := decimalDigits(ve, func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok && dec {
			return decimalType(p, s)
		}
		if lt.Kind == types.Float64 || rt.Kind == types.Float64 {
			if realArithmetic(lt, rt) {
				return types.Type{Kind: types.Float64, Name: "real"}
			}
			return types.Type{Kind: types.Float64}
		}
		if lc, ok := wholeClassOf(ve.Op, lt.Kind); ok {
			if rc, ok := wholeClassOf(ve.Op, rt.Kind); ok {
				return types.Type{Kind: kindOfClass(max(lc, rc))}
			}
		}
		return types.Type{Kind: types.Int64}
	case tds.ValWindow:
		return windowColType(ve.Window, cols, idx)
	case tds.ValFunc:
		switch ve.Func {
		case "ABS", "ROUND", "FLOOR", "CEILING", "SIGN", "POWER", "DEGREES", "RADIANS":
			if len(ve.Args) > 0 {
				if roundNullLength(ve) {
					return types.Type{Kind: types.Float64}
				}
				at := exprTypeIn(m, ve.Args[0], cols, idx)
				if t, ok := moneyFunctionType(ve.Func, at); ok {
					return t
				}
				if t, ok := mathFuncType(ve.Func, at); ok {
					return t
				}
			}
		}
		if isFloatFunc(ve.Func) {
			return types.Type{Kind: types.Float64}
		}
		switch ve.Func {
		case "SUBSTRING":
			if len(ve.Args) == 3 {
				if at := exprTypeIn(m, ve.Args[0], cols, idx); isBytes(at) {
					return binarySubstringType(at, ve.Args[2])
				}
			}
			if len(ve.Args) > 0 && isNationalType(exprTypeIn(m, ve.Args[0], cols, idx)) {
				return nationalText255
			}
		case "HASHBYTES":
			return binaryOf("varbinary", maxBinary)
		case "COMPRESS", "DECOMPRESS":
			return binaryOf("varbinary", binaryMax)
		case "DATALENGTH", "LEN":
			if len(ve.Args) == 1 && isMaxValue(ve.Args[0], exprTypeIn(m, ve.Args[0], cols, idx)) {
				return types.Type{Kind: types.Int64}
			}
			return types.Type{Kind: types.Int32}
		case "CHARINDEX", "PATINDEX":
			if len(ve.Args) > 1 && isMaxValue(ve.Args[1], exprTypeIn(m, ve.Args[1], cols, idx)) {
				return types.Type{Kind: types.Int64}
			}
			return types.Type{Kind: types.Int32}
		case "ASCII", "UNICODE", "DIFFERENCE", "CHECKSUM", "BINARY_CHECKSUM", "ISDATE", "ISNUMERIC", "YEAR", "MONTH", "DAY",
			"OBJECT_ID", "OBJECTPROPERTY", "TYPE_ID", "SCHEMA_ID", "HAS_PERMS_BY_NAME", "DATABASE_PRINCIPAL_ID":
			return types.Type{Kind: types.Int32}
		case "DB_ID", "USER_ID":
			return types.Type{Kind: types.Int16}
		case "UPPER", "LOWER", "LEFT", "RIGHT", "REPLACE", "REVERSE", "STUFF", "REPLICATE":
			if len(ve.Args) > 0 && isNationalType(exprTypeIn(m, ve.Args[0], cols, idx)) {
				return nationalText255
			}
		case "CONCAT", "CONCAT_WS", "LTRIM", "RTRIM", "TRIM":
			for _, a := range ve.Args {
				if isNationalType(exprTypeIn(m, a, cols, idx)) {
					return nationalText255
				}
			}
		case "NCHAR", "FORMAT":
			return nationalText255
		case "DATALEN":
			return types.Type{Kind: types.Int64}
		case "@@VERSION":
			return types.Type{Kind: types.String, MaxLen: 300, Name: "nvarchar"}
		case "@@MICROSOFTVERSION", "@@SPID", "@@ERROR", "@@ROWCOUNT", "@@TRANCOUNT", "@@FETCH_STATUS", "@@MAX_PRECISION", "COLLATIONPROPERTY":
			return types.Type{Kind: types.Int32}
		case "ASSEMBLYPROPERTY":
			return assemblyPropertyType(ve.Args)
		case "SERVERPROPERTY":
			if serverPropertyArg(ve.Args) == "ISFULLTEXTINSTALLED" {
				return types.Type{Kind: types.Bool} // SMO reads Database.IsFullTextEnabled as bit
			}
			if serverPropertyInt(ve.Args) {
				return types.Type{Kind: types.Int32}
			}
			if serverPropertyArg(ve.Args) == "RESOURCELASTUPDATEDATETIME" {
				return types.Type{Kind: types.Time}
			}
		case "MAX", "MIN":
			if len(ve.Args) == 1 && ve.Args[0].Kind != tds.ValLit {
				if t := exprTypeIn(m, ve.Args[0], cols, idx); t.Kind == types.Time {
					return t
				}
			}
		case "NEWID", "NEWSEQUENTIALID":
			return types.Type{Kind: types.UUID}
		case "GETDATE", "GETUTCDATE":
			return types.Type{Kind: types.Time, Name: "datetime"}
		case "SYSDATETIME", "SYSUTCDATETIME":
			return types.Type{Kind: types.Time, Name: "datetime2", Scale: 7}
		case "DATEADD", "DATETRUNC":
			if len(ve.Args) > 1 {
				if t := exprTypeIn(m, ve.Args[len(ve.Args)-1], cols, idx); t.Kind == types.Time {
					return t
				}
			}
			if ve.Func == "DATETRUNC" {
				return types.Type{Kind: types.Time, Name: "datetime2", Scale: 7}
			}
			return types.Type{Kind: types.Time, Name: "datetime"}
		case "EOMONTH":
			return types.Type{Kind: types.Time, Name: "date"}
		case "DATEFROMPARTS", "DATETIMEFROMPARTS", "SMALLDATETIMEFROMPARTS", "TIMEFROMPARTS", "DATETIME2FROMPARTS", "DATETIMEOFFSETFROMPARTS":
			if name, scale, ok := fromPartsType(ve, nil); ok {
				return types.Type{Kind: types.Time, Name: name, Scale: scale}
			}
		case "SYSDATETIMEOFFSET":
			return types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 7}
		case "TODATETIMEOFFSET", "SWITCHOFFSET":
			scale := 7 // a text is read as a datetime2(7)
			if len(ve.Args) > 0 {
				if t := exprTypeIn(m, ve.Args[0], cols, idx); t.Kind == types.Time {
					scale = timeScale(t)
				}
			}
			return types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: scale}
		case "DATEPART":
			return types.Type{Kind: types.Int32}
		case "DATEDIFF":
			return types.Type{Kind: types.Int32}
		case "DATEDIFF_BIG":
			return types.Type{Kind: types.Int64}
		case "ISNULL", "COALESCE", "CHOOSE":
			if ve.Func != "ISNULL" {
				if t, ok := guidBranchType(branchesOf(ve), func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok {
					return t
				}
			}
			if t, ok := numericResult(ve, func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok {
				return t
			}
			if t, ok := timeResult(ve, func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok {
				return t
			}
			if ve.Func == "ISNULL" && len(ve.Args) == 2 && !isNullLit(ve.Args[0]) {
				if t := exprTypeIn(m, ve.Args[0], cols, idx); isBytes(t) {
					return t
				}
			}
			if branches := branchesOf(ve); len(branches) > 0 {
				t := exprTypeIn(m, branches[0], cols, idx)
				for _, a := range branches[1:] {
					t = widerType(t, exprTypeIn(m, a, cols, idx))
				}
				if ve.Func != "ISNULL" && (t.Kind == types.String || binaryBesideText(branches, func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) })) {
					if tt, ok := textBranchType(branches, func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok {
						return tt
					}
					if nationalBranch(branches, cols, idx) {
						return nationalText255
					}
				}
				return t
			}
		case "NULLIF":
			if len(ve.Args) > 0 {
				return exprTypeIn(m, ve.Args[0], cols, idx)
			}
		}
		return types.Type{Kind: types.String, MaxLen: 255}
	case tds.ValCase:
		if t, ok := guidBranchType(branchesOf(ve), func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok {
			return t
		}
		if t, ok := numericResult(ve, func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok {
			return t
		}
		if t, ok := timeResult(ve, func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok {
			return t
		}
		if len(ve.Whens) > 0 {
			t := exprTypeIn(m, ve.Whens[0].Result, cols, idx)
			if t.Kind == types.String || binaryBesideText(branchesOf(ve), func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }) {
				if tt, ok := textBranchType(branchesOf(ve), func(x *tds.ValueExpr) types.Type { return exprTypeIn(m, x, cols, idx) }); ok {
					return tt
				}
				if nationalBranch(branchesOf(ve), cols, idx) {
					return nationalText255
				}
			}
			return t
		}
		if ve.Else != nil {
			return exprTypeIn(m, ve.Else, cols, idx)
		}
		return types.Type{Kind: types.String, MaxLen: 255}
	case tds.ValCast:
		switch ve.Cast {
		case "INT":
			return types.Type{Kind: types.Int32}
		case "SMALLINT":
			return types.Type{Kind: types.Int16}
		case "TINYINT":
			return types.Type{Kind: types.Int8}
		case "BIT":
			return types.Type{Kind: types.Bool}
		case "BIGINT":
			return types.Type{Kind: types.Int64}
		case "DECIMAL", "NUMERIC":
			return decimalType(ve.CastPrec, ve.CastScale)
		case "REAL":
			return types.Type{Kind: types.Float64, Name: "real"}
		case "FLOAT":
			return types.Type{Kind: types.Float64}
		case "MONEY", "SMALLMONEY":
			return moneyType(strings.ToLower(ve.Cast))
		case "DATE":
			return types.Type{Kind: types.Time, Name: "date"}
		case "DATETIME", "SMALLDATETIME":
			return types.Type{Kind: types.Time, Name: strings.ToLower(ve.Cast)}
		case "DATETIME2", "TIME", "DATETIMEOFFSET":
			return types.Type{Kind: types.Time, Name: strings.ToLower(ve.Cast), Scale: ve.CastLen}
		case "VARBINARY", "BINARY":
			return binaryCastType(ve)
		case "UNIQUEIDENTIFIER":
			return types.Type{Kind: types.UUID}
		}
		name := ""
		switch ve.Cast {
		case "NVARCHAR", "NCHAR", "NTEXT":
			name = strings.ToLower(ve.Cast)
		}
		if ve.CastLen > 0 {
			return types.Type{Kind: types.String, MaxLen: ve.CastLen, Name: name}
		}
		if ve.Cast == "VARCHAR" || ve.Cast == "NVARCHAR" {
			return types.Type{Kind: types.String, MaxLen: -1, Name: name}
		}
		return types.Type{Kind: types.String, MaxLen: 255, Name: name}
	}
	return types.Type{Kind: types.String, MaxLen: 255}
}

// EvalValues materializes a VALUES constructor, resolving refs against the outer row (nil → NULLs).
func EvalValues(outerCols []catalog.Column, outerRow []any, names []string, rows [][]*tds.ValueExpr) ([]catalog.Column, [][]any, error) {
	var idx map[string]int
	if outerRow != nil {
		idx = indexCols(outerCols)
	}
	data := make([][]any, 0, len(rows))
	for _, r := range rows {
		vals := make([]any, len(r))
		for i, e := range r {
			v, err := evalValue(idx, outerRow, e, nil)
			if err != nil {
				return nil, nil, err
			}
			vals[i] = v
		}
		data = append(data, vals)
	}
	width := len(names)
	if width == 0 && len(rows) > 0 {
		width = len(rows[0])
	}
	cols := make([]catalog.Column, width)
	for i := 0; i < width; i++ {
		name := fmt.Sprintf("col%d", i+1)
		if i < len(names) {
			name = names[i]
		}
		cols[i] = catalog.Column{Name: name, Type: valuesColType(data, i)}
	}
	if err := valuesMoney(outerCols, idx, cols, data, rows); err != nil {
		return nil, nil, err
	}
	return cols, data, nil
}

// valuesMoney types a column of a VALUES constructor that has a money in it as SQL Server types the column of a UNION of its rows, so a money beside a whole number is a money; the other columns keep the type their values give.
func valuesMoney(outerCols []catalog.Column, idx map[string]int, cols []catalog.Column, data [][]any, rows [][]*tds.ValueExpr) error {
	for i := range cols {
		isMoney := false
		for _, r := range rows {
			if i < len(r) && moneyName(exprType(r[i], outerCols, idx)) != "" {
				isMoney = true
			}
		}
		if !isMoney {
			continue
		}
		armCols := make([][]catalog.Column, len(rows))
		armSel := make([][]tds.SelectItem, len(rows))
		armRows := make([][][]any, len(rows))
		for ri, r := range rows {
			armCols[ri] = []catalog.Column{{Name: cols[i].Name, Type: exprType(r[i], outerCols, idx)}}
			armSel[ri] = []tds.SelectItem{{Expr: r[i]}}
			armRows[ri] = [][]any{{data[ri][i]}}
		}
		out, err := UnionDecimals(armCols, armSel, armRows)
		if err != nil {
			return err
		}
		cols[i].Type = out[0].Type
		for ri := range data {
			if v := armRows[ri][0][0]; v != data[ri][i] {
				cp := append([]any(nil), data[ri]...)
				cp[i] = v
				data[ri] = cp
			}
		}
	}
	return nil
}

func valuesColType(data [][]any, i int) types.Type {
	for _, r := range data {
		if i >= len(r) || r[i] == nil {
			continue
		}
		switch n := r[i].(type) {
		case int64:
			if n >= -2147483648 && n <= 2147483647 {
				return types.Type{Kind: types.Int32}
			}
			return types.Type{Kind: types.Int64}
		case int:
			return types.Type{Kind: types.Int32}
		case float64:
			return types.Type{Kind: types.Float64}
		case sqlvalue.Decimal:
			return decimalType(n.Precision(), n.Scale())
		case bool:
			return types.Type{Kind: types.Bool}
		case []byte:
			return binaryValuesType(data, i)
		}
		return types.Type{Kind: types.String, MaxLen: 4000}
	}
	return types.Type{Kind: types.String, MaxLen: 4000}
}

// timeScale is the digits of a fraction of a second a time type holds: 3 for a datetime, none for a date and a smalldatetime, the declared scale of a time, datetime2 or datetimeoffset, and for a time with no name its scale or 7.
func timeScale(t types.Type) int {
	switch strings.ToLower(t.Name) {
	case "datetime":
		return 3
	case "date", "smalldatetime":
		return 0
	case "time", "datetime2", "datetimeoffset":
		return t.Scale
	}
	if t.Scale > 0 || t.ScaleDeclared {
		return t.Scale
	}
	return 7
}

// nationalBranch says a branch of a CASE, COALESCE or CHOOSE is an nvarchar, an nchar or an ntext, which outranks a varchar branch.
func nationalBranch(branches []*tds.ValueExpr, cols []catalog.Column, idx map[string]int) bool {
	for _, b := range branches {
		if t := exprType(b, cols, idx); t.Kind == types.String && isNationalType(t) {
			return true
		}
	}
	return false
}

// widerType returns the higher-precedence type for ISNULL/COALESCE, following SQL numeric promotion
// (tinyint < smallint < int < bigint < float < decimal); non-numeric mixes keep the first arg.
func widerType(a, b types.Type) types.Type {
	if a.Kind == types.Unknown {
		return b
	}
	if b.Kind == types.Unknown {
		return a
	}
	if isBytes(a) && isBytes(b) {
		return binaryUnionType(a, b)
	}
	rank := func(k types.Kind) int {
		switch k {
		case types.Bool:
			return 1
		case types.Int8:
			return 2
		case types.Int16:
			return 3
		case types.Int32:
			return 4
		case types.Int64:
			return 5
		case types.Float64:
			return 6
		case types.Decimal:
			return 7
		}
		return 0
	}
	ra, rb := rank(a.Kind), rank(b.Kind)
	if ra == 0 || rb == 0 {
		return a
	}
	if rb > ra {
		return b
	}
	return a
}

func serverPropertyArg(args []*tds.ValueExpr) string {
	if len(args) != 1 || args[0].Kind != tds.ValLit {
		return ""
	}
	s, ok := args[0].Lit.(string)
	if !ok {
		return ""
	}
	return strings.ToUpper(strings.TrimRight(s, " "))
}

// assemblyPropertyType is the type of ASSEMBLYPROPERTY for the property a call names: the version parts are int, the key varbinary, the module version id a uniqueidentifier and the rest nvarchar; a property that is not a literal is read at run time and has no such type.
func assemblyPropertyType(args []*tds.ValueExpr) types.Type {
	if len(args) == 2 && args[1].Kind == tds.ValLit {
		s, _ := args[1].Lit.(string)
		switch strings.ToUpper(strings.TrimRight(s, " ")) {
		case "VERSIONMAJOR", "VERSIONMINOR", "VERSIONBUILD", "VERSIONREVISION":
			return types.Type{Kind: types.Int32}
		case "PUBLICKEY":
			return binaryOf("varbinary", maxBinary)
		case "MVID":
			return types.Type{Kind: types.UUID}
		}
	}
	return nationalText255
}

// serverPropertyInt says whether the property a call names is one the registry answers as a number, so the column is an int where SQL Server's sql_variant holds one; a name that is not a literal is read at run time and has no such type.
func serverPropertyInt(args []*tds.ValueExpr) bool {
	v, _ := functions.Eval("SERVERPROPERTY", []any{serverPropertyArg(args)})
	_, ok := v.(int64)
	return ok
}

func toStr(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if b, ok := v.([]byte); ok {
		return binaryText(b, false)
	}
	return fmt.Sprintf("%v", v)
}

func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return wholeOfDecimal(x)
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func toFloatOk(v any) (float64, bool) {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return x.Float64(), true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case float64:
		return x, true
	case float32:
		return float64(x), true
	}
	return 0, false
}
