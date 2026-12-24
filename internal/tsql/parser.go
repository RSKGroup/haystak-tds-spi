// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// specialFuncs are the parser-only function-shaped constructs (conversion family + IIF), not in the registry.
var specialFuncs = []string{"CAST", "CONVERT", "TRY_CAST", "TRY_CONVERT", "PARSE", "TRY_PARSE", "IIF"}

// SpecialFuncs returns the parser-only special-cased function names.
func SpecialFuncs() []string { return append([]string(nil), specialFuncs...) }

// Parse turns a read-subset T-SQL SELECT into a tds.Query.
func Parse(sql string) (*tds.Query, error) {
	toks, tail := lex(sql)
	if err := nulName(toks); err != nil {
		return nil, err
	}
	p := &parser{toks: toks, tail: tail}
	q, err := p.query()
	if se, ok := err.(*syntaxError); ok && tail == nil {
		if rest := p.following(se.pos); len(rest) > 0 {
			err = &errorList{list: append([]error{se}, rest...)}
		}
	}
	err = withTail(err, tail)
	if empty := p.emptyNames(); len(empty) > 0 {
		return nil, p.withEmptyNames(empty, err)
	}
	if err != nil {
		return nil, err
	}
	return q, nil
}

// nulName is Msg 1055 for a quoted name that holds a NUL character, which SQL Server refuses in a name and shows as a point.
func nulName(toks []token) error {
	for _, t := range toks {
		if t.kind == tIdent && strings.ContainsRune(t.text, 0) {
			return &sqlError{1055, "'" + strings.ReplaceAll(t.text, "\x00", ".") + "' is an invalid name because it contains a NULL character or an invalid unicode character."}
		}
	}
	return nil
}

// emptyNames is the token position of each [] and "" SQL Server reads as a name, and of the first empty string used as an alias when no empty name comes before it: each is a Msg 1038.
func (p *parser) emptyNames() []int {
	var out []int
	for i, t := range p.toks {
		if t.quoted && t.text == "" && (t.kind == tIdent || t.kind == tOpenText) {
			out = append(out, i)
		}
	}
	if p.emptyStrAt > 0 && (len(out) == 0 || p.emptyStrAt-1 < out[0]) {
		out = append([]int{p.emptyStrAt - 1}, out...)
	}
	return out
}

// withEmptyNames puts each 1038 where the text puts it, among the other errors; an empty alias ends the parse, so no syntax error follows it.
func (p *parser) withEmptyNames(empty []int, err error) error {
	rest := flatten(err)
	if p.emptyAlias {
		rest = slices.DeleteFunc(rest, func(e error) bool { _, syntax := e.(*syntaxError); return syntax })
	}
	var list []error
	for _, e := range rest {
		at := 0
		switch se := e.(type) {
		case *syntaxError:
			at = se.pos
		default:
			at = p.tailAt()
		}
		for len(empty) > 0 && empty[0] <= at {
			list = append(list, errEmptyName())
			empty = empty[1:]
		}
		list = append(list, e)
	}
	for range empty {
		list = append(list, errEmptyName())
	}
	return &errorList{list: list}
}

// tailAt is the token position of the text the lexer could not read to the end.
func (p *parser) tailAt() int {
	for i, t := range p.toks {
		if t.kind == tOpenText {
			return i
		}
	}
	return len(p.toks)
}

func errEmptyName() error {
	return &sqlError{1038, "An object or column name is missing or empty. For SELECT INTO statements, verify each column has a name. For other statements, look for empty alias names. Aliases defined as \"\" or [] are not allowed. Change the alias to a valid name."}
}

func flatten(err error) []error {
	switch e := err.(type) {
	case nil:
		return nil
	case *errorList:
		return e.list
	}
	return []error{err}
}

func (p *parser) query() (*tds.Query, error) {
	q, err := p.queryBody()
	if p.aliasErr != nil {
		return nil, p.aliasErr
	}
	return q, err
}

func (p *parser) queryBody() (*tds.Query, error) {
	var err error
	var ctes map[string]*tds.Query
	if p.isKeyword("WITH") {
		ctes, err = p.cteList()
		if err != nil {
			return nil, err
		}
	}
	q, err := p.queryExpr()
	if err != nil {
		return nil, err
	}
	q.CTEs = ctes
	q.CTEOrder = p.cteOrder
	if err := p.optionClause(q); err != nil {
		return nil, err
	}
	if p.peek().kind != tEOF && (!p.more || !startsStatement(p.peek())) {
		return nil, p.syntaxNear()
	}
	if p.orderErr != nil {
		return nil, p.orderErr
	}
	if p.bindErr != nil {
		return nil, p.bindErr
	}
	if p.colErr != nil {
		return nil, p.colErr
	}
	if p.frameErr != nil {
		return nil, p.frameErr
	}
	if p.collateErr != nil {
		return nil, p.collateErr
	}
	if len(ctes) > 0 && !p.hasOption && bareSelect(q) {
		return nil, &sqlError{422, "Common table expression defined but not used."}
	}
	if p.dupCTE != "" {
		return nil, &sqlError{239, "Duplicate common table expression name '" + p.dupCTE + "' was specified."}
	}
	return q, nil
}

// bareSelect is a statement of nothing but a select list with no sub-select in it, which is where SQL Server finds a WITH clause that nothing reads (Msg 422); with any other clause it lets the names go unread.
func bareSelect(q *tds.Query) bool {
	if q.Union != nil || q.Table != "" || q.FromSub != nil || q.FromFunc != nil || len(q.Joins) > 0 || q.Pivot != nil || q.Unpivot != nil {
		return false
	}
	if q.Distinct || q.Where != nil || q.Having != nil || len(q.GroupBy) > 0 || len(q.GroupingSets) > 0 || len(q.OrderBy) > 0 || q.Limit != 0 || q.LimitTop || q.Offset != 0 {
		return false
	}
	for _, it := range q.Select {
		if hasSubquery(it.Expr) || hasSubquery(it.ArgExpr) {
			return false
		}
	}
	return true
}

func hasSubquery(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	if ve.Sub != nil {
		return true
	}
	for _, v := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		if hasSubquery(v) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if exprHasSubquery(w.Cond) || hasSubquery(w.Match) || hasSubquery(w.Result) {
			return true
		}
	}
	return false
}

func exprHasSubquery(e *tds.Expr) bool {
	if e == nil {
		return false
	}
	if p := e.Pred; p != nil {
		if p.Sub != nil || hasSubquery(p.LeftExpr) {
			return true
		}
		if ve, ok := p.Value.(*tds.ValueExpr); ok && hasSubquery(ve) {
			return true
		}
	}
	for _, c := range append(append([]*tds.Expr{}, e.And...), e.Or...) {
		if exprHasSubquery(c) {
			return true
		}
	}
	return exprHasSubquery(e.Not)
}

// queryExpr reads query primaries joined by UNION, INTERSECT and EXCEPT, then the ORDER BY and OFFSET that follow a parenthesized last primary.
func (p *parser) queryExpr() (*tds.Query, error) {
	q, err := p.queryPrimary(false)
	if err != nil {
		return nil, err
	}
	if err := p.unionArms(q, false); err != nil {
		return nil, err
	}
	q, err = p.trailingOrder(q)
	if err != nil {
		return nil, err
	}
	return q, p.forClause(q)
}

// queryPrimary is a SELECT or a parenthesized query; inside parentheses a SELECT of the statement itself takes no ORDER BY, which SQL Server answers at the ORDER (inside a sub-select, a derived table or a WITH query it may, with a TOP or an OFFSET).
func (p *parser) queryPrimary(inParen bool) (*tds.Query, error) {
	if p.peek().kind == tLParen {
		return p.parenQuery()
	}
	p.noOrder = inParen && p.nest == 0
	return p.selectStmt()
}

// parenQuery reads ( query ): a lone SELECT stands for itself, and a set operation inside the parentheses becomes one derived table so its arms combine before the arms outside do.
func (p *parser) parenQuery() (*tds.Query, error) {
	p.next()
	q, err := p.queryPrimary(true)
	if err != nil {
		return nil, err
	}
	if err := p.unionArms(q, true); err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	if q.Union != nil {
		return &tds.Query{FromSub: q}, nil
	}
	if p.nest > 0 && (len(q.OrderBy) > 0 || p.offsets[q]) && (p.isKeyword("UNION") || p.isKeyword("INTERSECT") || p.isKeyword("EXCEPT")) {
		p.holdOrder(q)
		return &tds.Query{FromSub: q}, nil
	}
	return q, nil
}

// trailingOrder reads the ORDER BY and OFFSET that follow a parenthesized last primary and gives them to the whole result.
func (p *parser) trailingOrder(q *tds.Query) (*tds.Query, error) {
	if !p.isKeyword("ORDER") && !p.isKeyword("OFFSET") {
		return q, nil
	}
	last := q
	for last.Union != nil {
		last = last.Union
	}
	if last == q && (q.LimitTop || q.Offset != 0 || q.Limit != 0) {
		q = &tds.Query{FromSub: q}
		last = q
	}
	if err := p.orderOffset(last); err != nil {
		return nil, err
	}
	return q, nil
}

func (p *parser) unionArms(q *tds.Query, inParen bool) error {
	for p.isKeyword("UNION") || p.isKeyword("INTERSECT") || p.isKeyword("EXCEPT") {
		tail := q
		for tail.Union != nil {
			tail = tail.Union
		}
		if len(tail.OrderBy) > 0 || p.offsets[tail] {
			return p.syntaxNear()
		}
		op := tds.SetUnion
		switch {
		case p.isKeyword("UNION"):
			p.next()
			if p.isKeyword("ALL") {
				p.next()
				op = tds.SetUnionAll
			}
		case p.isKeyword("INTERSECT"):
			p.next()
			op = tds.SetIntersect
		case p.isKeyword("EXCEPT"):
			p.next()
			op = tds.SetExcept
		}
		next, err := p.queryPrimary(inParen)
		if err != nil {
			return err
		}
		tail.Union = next
		tail.SetOp = op
	}
	return nil
}

// subquery parses a parenthesized query body: query primaries joined by set operations.
func (p *parser) subquery() (*tds.Query, error) {
	p.nest++
	defer func() { p.nest-- }()
	q, err := p.queryExpr()
	if err != nil {
		return nil, err
	}
	p.holdOrder(q)
	return q, nil
}

func (p *parser) cteList() (map[string]*tds.Query, error) {
	p.next() // WITH
	ctes := map[string]*tds.Query{}
	p.ctes = ctes
	for {
		name := p.peek()
		if name.kind != tIdent {
			return nil, p.syntaxNear()
		}
		p.next()
		for _, have := range p.cteOrder {
			if p.dupCTE == "" && strings.EqualFold(have, name.text) {
				p.dupCTE = name.text
			}
		}
		ctes[name.text] = nil
		p.cteOrder = append(p.cteOrder, name.text)
		var cols []string
		if p.peek().kind == tLParen {
			var err error
			if cols, err = p.columnList(); err != nil {
				return nil, err
			}
		}
		if err := p.expectKeyword("AS"); err != nil {
			return nil, err
		}
		if p.peek().kind != tLParen {
			return nil, p.syntaxNear()
		}
		p.next()
		sub, err := p.subquery()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
		sub.AsName, sub.ColNames = name.text, cols
		ctes[name.text] = sub
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	return ctes, nil
}

type parser struct {
	toks []token
	pos  int
	tail error // what the lexer could not read to the end, which SQL Server raises with the statement's own error

	dangling   bool  // the last qualifiedName ended in a '.' with no name after it
	aliasErr   error // the first AS with no name after it, which comes before any error the rest of the statement has
	emptyAlias bool  // an alias written as an empty name or an empty string, which SQL Server answers with Msg 1038 and no syntax error
	emptyStrAt int   // the position of the first empty string used as an alias, or 0 when there is none

	callName   string // the function name as the statement wrote it, set where a call is read
	windowName string // callName of the call whose OVER is read next, which the window's error messages repeat

	plainCall  bool   // the call being read is a name with no schema before it
	castFn     string // PARSE or TRY_PARSE while the type of one is read
	bindErr    error  // the first error SQL Server raises when it binds a window function (10752, 4112, 10758, 10756, 10759), held until the statement has parsed
	frameErr   error  // the first window frame that is not valid (4193, 4194), which SQL Server raises after the rest of the window's checks
	orderErr   error  // the first nested query with an ORDER BY and no TOP or OFFSET (1033), which SQL Server raises before any other bind error
	collateErr error  // the first collation conflict (468) of two COLLATE labels in one operation, held until the statement has parsed
	colErr     error  // the first sub-select that answers a value or a list with more or fewer than one column (116)

	offsets map[*tds.Query]bool // the SELECTs that wrote an OFFSET

	keyedWhere bool       // an UPDATE or DELETE reads its whole WHERE as an expression
	target     *tds.Query // the table an UPDATE or DELETE names, as the SELECT that finds its records starts

	ctes     map[string]*tds.Query // the names the WITH clause gives, which a FROM may read
	cteOrder []string              // the names in the order the WITH clause wrote them

	more bool // the text goes on after the statement with another one, which SQL Server reads where none is expected: the parser is reading what follows a syntax error

	hasOption bool   // the statement ends with an OPTION clause
	dupCTE    string // the first WITH name given twice
	nest      int    // how many sub-selects, derived tables and WITH queries the parser is inside
	written   string // the table name tableName read last, as the statement wrote it
	noOrder   bool   // the SELECT read next stands inside parentheses as a query primary, where an ORDER BY is a syntax error

	castPrec, castScale int // the precision and scale castType read for the last DECIMAL or NUMERIC

	collated   []*tds.ValueExpr // the operands of the SELECT being read that a COLLATE follows, which the SELECT keeps for the engine to check
	collatedAt []int            // the position of the COLLATE of each
	collateCS  bool             // a _CS_ COLLATE was read since the predicate, the ORDER BY term or the GROUP BY term being read began
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (t token) isWord(w string) bool {
	return (t.kind == tIdent || t.kind == tKeyword) && strings.EqualFold(t.text, w)
}

func (p *parser) peekN(n int) token {
	i := p.pos + n
	if i >= len(p.toks) {
		i = len(p.toks) - 1
	}
	return p.toks[i]
}

// identLike: current token usable as an identifier (plain ident or non-reserved keyword).
func (p *parser) identLike() bool {
	t := p.peek()
	return t.kind == tIdent || (t.kind == tKeyword && nonReserved[strings.ToUpper(t.text)])
}

func (p *parser) qualifiedName() (string, bool) {
	p.dangling = false
	if !p.identLike() {
		return "", false
	}
	name := p.peek().text
	p.next()
	for p.peek().kind == tDot {
		p.next()
		if !p.identLike() {
			p.dangling = p.peek().kind != tStar
			break
		}
		name += "." + p.peek().text
		p.next()
	}
	return name, true
}

func (p *parser) optTableAlias() string {
	as := p.isKeyword("AS")
	if as {
		p.next()
	}
	t := p.peek()
	// A bare PIVOT/UNPIVOT/TABLESAMPLE after a table opens that clause; after AS it is a name.
	if !as && (t.kind == tIdent && strings.EqualFold(t.text, "OPTION") || p.forAhead()) {
		return ""
	}
	if t.kind == tIdent || (p.identLike() && (as || !tableClauseWord(t.text))) {
		if t.quoted && t.text == "" {
			p.emptyAlias = true
		}
		p.next()
		return t.text
	}
	if as {
		p.holdAliasErr()
	}
	return ""
}

func (p *parser) holdAliasErr() {
	if p.aliasErr == nil {
		p.aliasErr = p.syntaxNear()
	}
}

// clauseWords are the keywords that start or join a clause, which are never a function name.
var clauseWords = map[string]bool{"FROM": true, "WHERE": true, "GROUP": true, "HAVING": true, "ORDER": true, "UNION": true, "INTERSECT": true, "EXCEPT": true, "JOIN": true, "ON": true, "AS": true, "AND": true, "OR": true, "INNER": true, "FULL": true, "CROSS": true, "OUTER": true, "WHEN": true, "THEN": true, "ELSE": true, "END": true, "ALL": true, "ANY": true, "SOME": true}

func tableClauseWord(s string) bool {
	switch strings.ToUpper(s) {
	case "PIVOT", "UNPIVOT", "TABLESAMPLE", "APPLY":
		return true
	}
	return false
}

// derivedAlias reads the alias a derived table must carry, and the column names after it.
func (p *parser) derivedAlias(withCols bool) (string, []string, error) {
	alias := p.optTableAlias()
	if alias == "" {
		return "", nil, p.syntaxNear()
	}
	if !withCols || p.peek().kind != tLParen {
		return alias, nil, nil
	}
	cols, err := p.columnList()
	if err != nil {
		return "", nil, err
	}
	return alias, cols, nil
}

// columnList reads ( name [, name]... ), the names a WITH name or a derived table gives its columns.
func (p *parser) columnList() ([]string, error) {
	p.next()
	var cols []string
	for {
		if !p.identLike() {
			return nil, p.syntaxNear()
		}
		cols = append(cols, p.peek().text)
		p.next()
		if p.peek().kind != tComma {
			break
		}
		p.next()
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return cols, nil
}

// valuesClause parses `VALUES (e, e, …), (…), …` into rows of expressions.
func (p *parser) valuesClause() (*tds.ValuesClause, error) {
	p.next() // VALUES
	vc := &tds.ValuesClause{}
	for {
		if p.peek().kind != tLParen {
			return nil, p.syntaxNear()
		}
		p.next()
		var row []*tds.ValueExpr
		for {
			ve, err := p.valueExpr()
			if err != nil {
				return nil, err
			}
			row = append(row, ve)
			if p.peek().kind == tComma {
				p.next()
				continue
			}
			break
		}
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
		vc.Rows = append(vc.Rows, row)
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	return vc, nil
}

// valuesQuery writes FROM (VALUES ...) t(cols) as the UNION ALL of one FROM-less SELECT per row.
func valuesQuery(rows [][]*tds.ValueExpr, cols []string) *tds.Query {
	var head, tail *tds.Query
	for _, row := range rows {
		arm := &tds.Query{}
		for i, ve := range row {
			name := ""
			if i < len(cols) {
				name = cols[i]
			}
			arm.Select = append(arm.Select, tds.SelectItem{Expr: ve, Alias: name})
		}
		if head == nil {
			head = arm
		} else {
			tail.Union, tail.SetOp = arm, tds.SetUnionAll
		}
		tail = arm
	}
	return head
}

// expectJoin reads the JOIN that follows INNER, LEFT, RIGHT and FULL; a join hint (LOOP, HASH, MERGE, REMOTE) may come before it, and any other name there SQL Server reports as an unknown hint.
func (p *parser) expectJoin() error {
	if p.peek().kind == tIdent {
		hint := p.peek().text
		p.next()
		switch strings.ToUpper(hint) {
		case "LOOP", "HASH", "MERGE", "REMOTE":
		default:
			if p.peek().kind == tIdent || p.isKeyword("JOIN") {
				return &sqlError{155, "'" + hint + "' is not a recognized join option."}
			}
			return p.syntaxNear()
		}
	}
	return p.expectKeyword("JOIN")
}

func (p *parser) optJoin() (*tds.Join, error) {
	var jt tds.JoinType
	switch {
	case p.isKeyword("JOIN"):
		p.next()
		jt = tds.JoinInner
	case p.isKeyword("INNER"):
		p.next()
		if err := p.expectJoin(); err != nil {
			return nil, err
		}
		jt = tds.JoinInner
	case p.isKeyword("LEFT"):
		p.next()
		if p.isKeyword("OUTER") {
			p.next()
		}
		if err := p.expectJoin(); err != nil {
			return nil, err
		}
		jt = tds.JoinLeft
	case p.isKeyword("RIGHT"):
		p.next()
		if p.isKeyword("OUTER") {
			p.next()
		}
		if err := p.expectJoin(); err != nil {
			return nil, err
		}
		jt = tds.JoinRight
	case p.isKeyword("FULL"):
		p.next()
		if p.isKeyword("OUTER") {
			p.next()
		}
		if err := p.expectJoin(); err != nil {
			return nil, err
		}
		jt = tds.JoinFull
	case p.isKeyword("CROSS"):
		p.next()
		if p.isKeyword("APPLY") {
			p.next()
			jt = tds.JoinCrossApply
		} else {
			if err := p.expectKeyword("JOIN"); err != nil {
				return nil, err
			}
			jt = tds.JoinCross
		}
	case p.isKeyword("OUTER"):
		p.next()
		if err := p.expectKeyword("APPLY"); err != nil {
			return nil, err
		}
		jt = tds.JoinOuterApply
	case p.peek().kind == tComma:
		p.next()
		jt = tds.JoinCross
	default:
		return nil, nil
	}
	var j *tds.Join
	var src hintSource
	switch {
	case p.peek().kind == tLParen && p.peekN(1).kind == tKeyword && strings.EqualFold(p.peekN(1).text, "VALUES"):
		p.next() // (
		vc, err := p.valuesClause()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
		alias, cols, err := p.derivedAlias(true)
		if err != nil {
			return nil, err
		}
		vc.Columns = cols
		j = &tds.Join{Type: jt, FromValues: vc, Alias: alias}
	case p.peek().kind == tLParen:
		p.next()
		sub, err := p.subquery()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
		alias, cols, err := p.derivedAlias(true)
		if err != nil {
			return nil, err
		}
		sub.AsName, sub.ColNames = alias, cols
		j = &tds.Join{Type: jt, FromSub: sub, Alias: alias}
	case p.peek().kind == tIdent && p.peekN(1).kind == tLParen && !p.parenHintAhead(1):
		ve, err := p.funcCall(strings.ToUpper(p.peek().text))
		if err != nil {
			return nil, err
		}
		j = &tds.Join{Type: jt, FromFunc: &tds.TableFunc{Name: ve.Func, Args: ve.Args}, Alias: p.optTableAlias()}
	default:
		db, sch, tbl, err := p.tableName()
		if err != nil {
			return nil, err
		}
		written := p.written
		src.named, src.hinted = true, p.parenHint()
		j = &tds.Join{Type: jt, Database: db, Schema: sch, Table: tbl, Written: written, Alias: p.optTableAlias()}
	}
	if err := p.tableHints(src); err != nil {
		return nil, err
	}
	if jt != tds.JoinCross && jt != tds.JoinCrossApply && jt != tds.JoinOuterApply {
		if err := p.expectKeyword("ON"); err != nil {
			return nil, err
		}
		on, err := p.orExpr()
		if err != nil {
			return nil, err
		}
		j.On = on
	}
	return j, nil
}

func (p *parser) next() token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *parser) isKeyword(kw string) bool {
	t := p.peek()
	return t.kind == tKeyword && strings.EqualFold(t.text, kw)
}

func (p *parser) expectKeyword(kw string) error {
	if !p.isKeyword(kw) {
		return p.syntaxNear()
	}
	p.next()
	return nil
}

func (p *parser) selectStmt() (*tds.Query, error) {
	collated, at, cs := p.collated, p.collatedAt, p.collateCS
	p.collated, p.collatedAt = nil, nil
	q, err := p.selectBody()
	if q != nil {
		q.Collated = p.collated
	}
	p.collated, p.collatedAt, p.collateCS = collated, at, cs
	return q, err
}

func (p *parser) selectBody() (*tds.Query, error) {
	noOrder := p.noOrder
	p.noOrder = false
	if err := p.expectKeyword("SELECT"); err != nil {
		return nil, err
	}
	q := &tds.Query{}

	if p.isKeyword("DISTINCT") {
		p.next()
		q.Distinct = true
	}

	if p.isKeyword("TOP") {
		p.next()
		if err := p.topCount(q); err != nil {
			return nil, err
		}
		q.LimitTop = true
		if p.isKeyword("PERCENT") {
			p.next()
			q.LimitPercent = true
			if q.Limit > 100 {
				p.holdBindErr(&sqlError{1031, "Percent values must be between 0 and 100."})
			}
		}
		if p.isKeyword("WITH") {
			p.next()
			if !p.peekIs("TIES") {
				return nil, p.syntaxNear()
			}
			p.next()
			q.WithTies = true
		}
	}

	items, err := p.selectItems()
	if err != nil {
		return nil, err
	}
	if len(items) != 1 || items[0].Column != "*" {
		q.Select = items
	}

	if p.isKeyword("FROM") {
		p.next()
		var src hintSource
		if p.peek().kind == tLParen && p.peekN(1).kind == tKeyword && strings.EqualFold(p.peekN(1).text, "VALUES") {
			p.next()
			vc, err := p.valuesClause()
			if err != nil {
				return nil, err
			}
			if p.peek().kind != tRParen {
				return nil, p.syntaxNear()
			}
			p.next()
			alias, cols, err := p.derivedAlias(true)
			if err != nil {
				return nil, err
			}
			q.FromSub, q.FromAlias = valuesQuery(vc.Rows, cols), alias
			q.FromSub.AsName, q.FromSub.ColNames = alias, cols
		} else if p.peek().kind == tLParen {
			p.next()
			sub, err := p.subquery()
			if err != nil {
				return nil, err
			}
			if p.peek().kind != tRParen {
				return nil, p.syntaxNear()
			}
			p.next()
			q.FromSub = sub
			alias, cols, err := p.derivedAlias(true)
			if err != nil {
				return nil, err
			}
			sub.AsName, sub.ColNames = alias, cols
			q.FromAlias = alias
		} else if p.peek().kind == tIdent && p.peekN(1).kind == tLParen && !p.parenHintAhead(1) {
			ve, err := p.funcCall(strings.ToUpper(p.peek().text))
			if err != nil {
				return nil, err
			}
			q.FromFunc = &tds.TableFunc{Name: ve.Func, Args: ve.Args}
			q.FromAlias = p.optTableAlias()
		} else {
			db, sch, tbl, err := p.tableName()
			if err != nil {
				return nil, err
			}
			q.Database = db
			q.Schema = sch
			q.Table = tbl
			q.Written = p.written
			src.named, src.hinted = true, p.parenHint()
			q.FromAlias = p.optTableAlias()
		}
		if err := p.tableHints(src); err != nil {
			return nil, err
		}
		if err := p.pivotClause(q); err != nil {
			return nil, err
		}
	}
	for {
		j, err := p.optJoin()
		if err != nil {
			return nil, err
		}
		if j == nil {
			break
		}
		q.Joins = append(q.Joins, *j)
	}

	q.FromClash = fromClash(q, p.ctes)

	if p.isKeyword("WHERE") {
		p.next()
		where, err := p.orExpr()
		if err != nil {
			return nil, err
		}
		q.Where = where
	}

	if p.isKeyword("GROUP") {
		p.next()
		if err := p.expectKeyword("BY"); err != nil {
			return nil, err
		}
		if err := p.groupByClause(q); err != nil {
			return nil, err
		}
	}

	if p.isKeyword("HAVING") {
		p.next()
		h, err := p.orExpr()
		if err != nil {
			return nil, err
		}
		q.Having = h
	}

	if noOrder && (p.isKeyword("ORDER") || p.isKeyword("OFFSET")) {
		return nil, p.syntaxNear()
	}
	if err := p.orderOffset(q); err != nil {
		return nil, err
	}
	if q.WithTies && len(q.OrderBy) == 0 {
		p.holdBindErr(&sqlError{1062, "The TOP N WITH TIES clause is not allowed without a corresponding ORDER BY clause."})
	}
	return q, nil
}

// topCount reads what follows TOP: a whole number, with or without parentheses, or a parenthesized expression, which the engine reads into the count before the query runs.
func (p *parser) topCount(q *tds.Query) error {
	paren := p.peek().kind == tLParen
	at := 0
	if paren {
		at = 1
	}
	t := p.peekN(at)
	simple := t.kind == tNumber && (!paren || p.peekN(2).kind == tRParen)
	if paren && !simple || !paren && t.kind != tNumber {
		if !paren {
			return p.syntaxNear()
		}
		ve, err := p.primaryOperand()
		if err != nil {
			return err
		}
		q.LimitExpr = ve
		return nil
	}
	n, err := strconv.Atoi(t.text)
	if err != nil {
		hex := strings.HasPrefix(strings.ToLower(t.text), "0x")
		if hex && !paren {
			return p.syntaxNear()
		}
		if hex || p.peekN(at+1+at).isWord("PERCENT") {
			ve, err := p.primaryOperand()
			if err != nil {
				return err
			}
			q.LimitExpr = ve
			return nil
		}
		if strings.ContainsAny(t.text, ".eE") {
			return &sqlError{1060, "The number of rows provided for a TOP or FETCH clauses row count parameter must be an integer."}
		}
		return fmt.Errorf("tsql: bad TOP value %q", t.text)
	}
	q.Limit = n
	if paren {
		p.next()
	}
	p.next()
	if paren {
		p.next()
	}
	return nil
}

// orderOffset reads the ORDER BY and the OFFSET ... FETCH of a query into q.
func (p *parser) orderOffset(q *tds.Query) error {
	if p.isKeyword("ORDER") {
		p.next()
		if err := p.expectKeyword("BY"); err != nil {
			return err
		}
		items, err := p.orderList(true)
		if err != nil {
			return err
		}
		for i := range items {
			if items[i].Ordinal > 0 {
				oi := items[i].Ordinal - 1
				if oi >= 0 && oi < len(q.Select) {
					si := q.Select[oi]
					if si.Column != "" {
						items[i].Column = si.Column
					} else if si.Alias != "" {
						items[i].Column = si.Alias
					}
				}
			}
		}
		q.OrderBy = items
	}

	if p.isKeyword("OFFSET") {
		p.next()
		var unknown []error
		n, err := p.rowCountOrUnknown(&unknown, 10743, "The number of rows provided for a OFFSET clause must be an integer.")
		if err != nil {
			return err
		}
		q.Offset = n
		defer func() { p.holdUnknownVariables(unknown) }()
		if q.LimitTop {
			p.holdBindErr(&sqlError{10741, "A TOP can not be used in the same query or sub-query as a OFFSET."})
		}
		if p.offsets == nil {
			p.offsets = map[*tds.Query]bool{}
		}
		p.offsets[q] = true
		if !p.isKeyword("ROWS") && !p.isKeyword("ROW") {
			return p.syntaxNear()
		}
		p.next()
		if p.isKeyword("FETCH") {
			p.next()
			if !p.isKeyword("NEXT") && !p.isKeyword("FIRST") {
				return p.syntaxNear()
			}
			p.next()
			m, err := p.rowCountOrUnknown(&unknown, 1060, "The number of rows provided for a TOP or FETCH clauses row count parameter must be an integer.")
			if err != nil {
				return err
			}
			q.Limit = m
			if !p.isKeyword("ROWS") && !p.isKeyword("ROW") {
				return p.syntaxNear()
			}
			p.next()
			if err := p.expectKeyword("ONLY"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *parser) selectItems() ([]tds.SelectItem, error) {
	var out []tds.SelectItem
	for {
		it, err := p.selectItem()
		if err != nil {
			return nil, err
		}
		out = append(out, it)
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	return out, nil
}

// starQualifier is the qualifier of a star at the cursor as it is written (t, schema.t, db.schema.t, db..t, and the longer ones SQL Server refuses with Msg 117), and the tokens it spans with the star; none gives 0.
func (p *parser) starQualifier() (string, int) {
	n := 0
	var parts []string
	for {
		if p.peekN(n).kind != tIdent || p.peekN(n+1).kind != tDot {
			return "", 0
		}
		parts = append(parts, p.peekN(n).text)
		n += 2
		switch p.peekN(n).kind {
		case tStar:
			return strings.Join(parts, "."), n + 1
		case tDot:
			parts = append(parts, "")
			n++
		}
	}
}

func (p *parser) selectItem() (tds.SelectItem, error) {
	leadAlias := ""
	if p.identLike() && p.peekN(1).kind == tOp && p.peekN(1).text == "=" {
		leadAlias = p.peek().text
		p.next()
		p.next()
	}
	t := p.peek()
	if t.kind == tStar && leadAlias == "" {
		p.next()
		return tds.SelectItem{Column: "*"}, nil
	}
	if table, n := p.starQualifier(); n > 0 {
		for ; n > 0; n-- {
			p.next()
		}
		return tds.SelectItem{Column: table + ".*", Alias: leadAlias}, nil
	}
	if p.nest == 0 && strings.EqualFold(t.text, "IDENTITY") {
		return p.identityItem(leadAlias)
	}
	if t.kind == tIdent && isAggName(t.text) && p.peekN(1).kind == tLParen && !p.aggIsOperand() {
		fn := aggOf(t.text)
		p.next()
		p.next()
		distinct := false
		if p.isKeyword("DISTINCT") {
			p.next()
			distinct = true
		}
		arg := ""
		var argExpr *tds.ValueExpr
		wantArgs := 1
		if fn == tds.AggStringAgg {
			wantArgs = 2
		}
		var argCount error = &sqlError{174, "The " + strings.ToUpper(t.text) + " function requires " + strconv.Itoa(wantArgs) + " argument(s)."}
		if fn == tds.AggStringAgg && p.overFollowsCall() {
			argCount = &windowError{4113, "The function '" + t.text + "' is not a valid windowing function, and cannot be used with the OVER clause."}
		}
		if p.peek().kind == tRParen && !distinct {
			return tds.SelectItem{}, argCount
		}
		if p.peek().kind == tStar && distinct {
			return tds.SelectItem{}, p.syntaxNear()
		}
		if p.peek().kind == tStar {
			if err := p.starArg(t.text); err != nil {
				return tds.SelectItem{}, err
			}
			arg = "*"
			p.next()
		} else {
			ve, err := p.valueExpr()
			if err != nil {
				return tds.SelectItem{}, err
			}
			if ve.Kind == tds.ValCol && ve.Collate == "" {
				arg = ve.Col // simple column — keep the fast column-fold path
			} else {
				argExpr = ve // expression argument (e.g. CASE) — evaluated per row before the fold
			}
		}
		sep := ""
		oneArg := false
		if fn == tds.AggStringAgg && distinct {
			if err := p.distinctStringAgg(); err != nil {
				return tds.SelectItem{}, err
			}
			oneArg = p.peek().kind == tRParen
		}
		if fn == tds.AggStringAgg && !oneArg {
			if p.peek().kind != tComma {
				if p.peek().kind == tRParen {
					return tds.SelectItem{}, argCount
				}
				return tds.SelectItem{}, p.syntaxNear()
			}
			p.next()
			sve, err := p.valueExpr()
			if err != nil {
				return tds.SelectItem{}, err
			}
			if p.peek().kind == tComma {
				return tds.SelectItem{}, argCount
			}
			var serr error
			if sep, serr = separatorText(sve, t.text); serr != nil {
				if _, over := argCount.(*windowError); over {
					return tds.SelectItem{}, argCount
				}
				return tds.SelectItem{}, serr
			}
		}
		if p.peek().kind == tComma {
			if fn != tds.AggStringAgg && p.peekN(1).kind == tStar {
				p.next()
				return tds.SelectItem{}, p.syntaxNear()
			}
			return tds.SelectItem{}, argCount
		}
		if p.peek().kind != tRParen {
			return tds.SelectItem{}, p.unclosedCall()
		}
		p.next()
		var aggOrder []tds.OrderItem
		if p.withinFollows() {
			if oneArg {
				return tds.SelectItem{}, p.syntaxNear()
			}
			if fn != tds.AggStringAgg {
				if arg == "*" {
					return tds.SelectItem{}, p.syntaxNear()
				}
				if _, err := p.withinGroupOrder(); err != nil {
					return tds.SelectItem{}, err
				}
				return tds.SelectItem{}, &windowError{10757, "The function '" + t.text + "' may not have a WITHIN GROUP clause."}
			}
			var err error
			if aggOrder, err = p.withinGroupOrder(); err != nil {
				return tds.SelectItem{}, err
			}
		}
		if p.peek().kind == tIdent && strings.EqualFold(p.peek().text, "OVER") {
			var wargs []*tds.ValueExpr
			if argExpr != nil {
				wargs = []*tds.ValueExpr{argExpr}
			} else if arg != "" && arg != "*" {
				wargs = []*tds.ValueExpr{{Kind: tds.ValCol, Col: arg}}
			}
			if distinct {
				p.holdBindErr(&windowError{10759, "Use of DISTINCT is not allowed with the OVER clause."})
			}
			if fn == tds.AggStringAgg {
				return tds.SelectItem{}, &windowError{4113, "The function '" + t.text + "' is not a valid windowing function, and cannot be used with the OVER clause."}
			}
			p.windowName = t.text
			win, err := p.overClause(&tds.ValueExpr{Kind: tds.ValFunc, Func: t.text, Args: wargs})
			if err != nil {
				return tds.SelectItem{}, err
			}
			if p.withinFollows() {
				return tds.SelectItem{}, p.syntaxNear()
			}
			return tds.SelectItem{Window: win, Alias: aliasOr(leadAlias, p.optAlias())}, nil
		}
		return tds.SelectItem{Agg: fn, Arg: arg, ArgExpr: argExpr, Sep: sep, AggDist: distinct, AggOrder: aggOrder, Alias: aliasOr(leadAlias, p.optAlias())}, nil
	}
	ve, err := p.valueExpr()
	if err != nil {
		return tds.SelectItem{}, err
	}
	if ve.Kind == tds.ValWindow {
		return tds.SelectItem{Window: ve.Window, Alias: aliasOr(leadAlias, p.optAlias())}, nil
	}
	if ve.Kind == tds.ValFunc && p.withinFollows() {
		win, err := p.withinGroupWindow(ve)
		if err != nil {
			return tds.SelectItem{}, err
		}
		return tds.SelectItem{Window: win, Alias: aliasOr(leadAlias, p.optAlias())}, nil
	}
	if ve.Kind == tds.ValFunc && p.peek().kind == tIdent && strings.EqualFold(p.peek().text, "OVER") {
		win, err := p.overClause(ve)
		if err != nil {
			return tds.SelectItem{}, err
		}
		return tds.SelectItem{Window: win, Alias: aliasOr(leadAlias, p.optAlias())}, nil
	}
	alias := aliasOr(leadAlias, p.optAlias())
	if ve.Kind == tds.ValCol && ve.Collate == "" {
		return tds.SelectItem{Column: ve.Col, Alias: alias}, nil
	}
	return tds.SelectItem{Expr: ve, Alias: alias}, nil
}

// aggIsOperand reports an aggregate call followed by an arithmetic operator, as in COUNT(*) + 1.
func (p *parser) aggIsOperand() bool {
	depth := 0
	for i := p.pos + 1; i < len(p.toks)-1; i++ {
		switch p.toks[i].kind {
		case tLParen:
			depth++
		case tRParen:
			depth--
			if depth == 0 {
				j := i + 1
				if j+2 < len(p.toks)-1 && p.toks[j].kind == tIdent && strings.EqualFold(p.toks[j].text, "WITHIN") && strings.EqualFold(p.toks[j+1].text, "GROUP") && p.toks[j+2].kind == tLParen {
					j = p.afterParens(j + 2)
				}
				if j < len(p.toks)-1 && p.toks[j].kind == tIdent && strings.EqualFold(p.toks[j].text, "OVER") && p.toks[j+1].kind == tLParen {
					j = p.afterParens(j + 1)
				}
				if j >= len(p.toks) {
					return false
				}
				n := p.toks[j]
				return n.kind == tStar || n.isWord("COLLATE") || (n.kind == tOp && len(n.text) == 1 && strings.Contains("+-/%&|^", n.text))
			}
		}
	}
	return false
}

// afterParens is the index of the token after the parenthesis group that opens at toks[open].
func (p *parser) afterParens(open int) int {
	d := 0
	j := open
	for ; j < len(p.toks)-1; j++ {
		if p.toks[j].kind == tLParen {
			d++
		} else if p.toks[j].kind == tRParen {
			d--
			if d == 0 {
				break
			}
		}
	}
	return j + 1
}

// overClause parses OVER (PARTITION BY … ORDER BY …) for a window function call.
func (p *parser) overClause(fn *tds.ValueExpr) (*tds.WindowSpec, error) {
	p.next() // OVER
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	w := &tds.WindowSpec{Func: strings.ToUpper(fn.Func), Args: fn.Args}
	typed := p.windowName
	if typed == "" {
		typed = fn.Func
	}
	p.windowName = ""
	if p.peek().kind == tIdent && strings.EqualFold(p.peek().text, "PARTITION") {
		p.next()
		if err := p.expectKeyword("BY"); err != nil {
			return nil, err
		}
		cols, exprs, err := p.partitionList()
		if err != nil {
			return nil, err
		}
		w.PartitionBy, w.PartitionExprs = cols, exprs
	}
	if p.isKeyword("ORDER") {
		p.next()
		if err := p.expectKeyword("BY"); err != nil {
			return nil, err
		}
		items, err := p.orderList(false)
		if err != nil {
			return nil, err
		}
		w.OrderBy = items
	}
	if (len(w.PartitionBy) > 0 || len(w.OrderBy) > 0) && (p.peekIs("ROWS") || p.peekIs("RANGE")) {
		f, err := p.frameClause()
		if err != nil {
			return nil, err
		}
		w.Frame = f
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	p.checkWindow(typed, w)
	return w, nil
}

// frameClause reads the ROWS or RANGE clause of an OVER: BETWEEN start AND end, or a start alone (the end is then CURRENT ROW). A bound the grammar does not take is a syntax error at its token, as SQL Server finds it.
func (p *parser) frameClause() (*tds.WindowFrame, error) {
	f := &tds.WindowFrame{Rows: p.peekIs("ROWS")}
	p.next()
	if p.isKeyword("BETWEEN") {
		p.next()
		start, err := p.frameBound(true)
		if err != nil {
			return nil, err
		}
		if !p.isKeyword("AND") {
			return nil, p.syntaxNear()
		}
		p.next()
		end, err := p.frameBound(false)
		if err != nil {
			return nil, err
		}
		f.Start, f.End = start, end
		return f, nil
	}
	start, err := p.frameBound(true)
	if err != nil {
		return nil, err
	}
	f.Start, f.End = start, tds.FrameBound{Kind: tds.FrameCurrentRow}
	return f, nil
}

// frameBound reads one bound: UNBOUNDED PRECEDING (a start) or UNBOUNDED FOLLOWING (an end), CURRENT ROW, or a whole number of rows PRECEDING or FOLLOWING.
func (p *parser) frameBound(start bool) (tds.FrameBound, error) {
	t := p.peek()
	switch {
	case p.peekIs("UNBOUNDED"):
		p.next()
		want, kind := "FOLLOWING", tds.FrameUnboundedFollowing
		if start {
			want, kind = "PRECEDING", tds.FrameUnboundedPreceding
		}
		if !p.peekIs(want) {
			return tds.FrameBound{}, p.syntaxNear()
		}
		p.next()
		return tds.FrameBound{Kind: kind}, nil
	case p.peekIs("CURRENT"):
		p.next()
		if !p.peekIs("ROW") {
			return tds.FrameBound{}, p.syntaxNear()
		}
		p.next()
		return tds.FrameBound{Kind: tds.FrameCurrentRow}, nil
	case t.kind == tNumber:
		n, err := strconv.ParseInt(t.text, 10, 32)
		if err != nil || n < 0 {
			return tds.FrameBound{}, p.syntaxNear()
		}
		p.next()
		switch {
		case p.peekIs("PRECEDING"):
			p.next()
			return tds.FrameBound{Kind: tds.FramePreceding, N: n}, nil
		case p.peekIs("FOLLOWING"):
			p.next()
			return tds.FrameBound{Kind: tds.FrameFollowing, N: n}, nil
		}
	}
	return tds.FrameBound{}, p.syntaxNear()
}

// withinFollows reports a WITHIN that opens a WITHIN GROUP clause or a WITHIN ( that SQL Server refuses at the token after the parenthesis; any other WITHIN is an alias.
func (p *parser) withinFollows() bool {
	if !p.peekIs("WITHIN") {
		return false
	}
	n := p.peekN(1)
	return n.kind == tLParen || ((n.kind == tIdent || n.kind == tKeyword) && strings.EqualFold(n.text, "GROUP"))
}

// withinGroupOrder reads WITHIN GROUP (ORDER BY ...) and returns its terms.
func (p *parser) withinGroupOrder() ([]tds.OrderItem, error) {
	p.next() // WITHIN
	if p.peek().kind == tLParen {
		for p.peek().kind == tLParen {
			p.next()
		}
		return nil, p.syntaxNear()
	}
	p.next() // GROUP
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	if !p.peekIs("ORDER") {
		if _, err := p.valueExpr(); err != nil {
			return nil, err
		}
		return nil, p.syntaxNear()
	}
	p.next()
	if err := p.expectKeyword("BY"); err != nil {
		return nil, err
	}
	order, err := p.orderList(false)
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return order, nil
}

// withinGroupWindow parses an ordered-set aggregate: FUNC(p) WITHIN GROUP (ORDER BY ...) OVER (PARTITION BY ...).
func (p *parser) withinGroupWindow(fn *tds.ValueExpr) (*tds.WindowSpec, error) {
	typed := p.windowName
	if typed == "" {
		typed = fn.Func
	}
	order, err := p.withinGroupOrder()
	if err != nil {
		return nil, err
	}
	if up := strings.ToUpper(fn.Func); up != "PERCENTILE_CONT" && up != "PERCENTILE_DISC" {
		return nil, &windowError{10757, "The function '" + typed + "' may not have a WITHIN GROUP clause."}
	}
	if !p.peekIs("OVER") {
		return nil, &windowError{10753, "The function '" + typed + "' must have an OVER clause."}
	}
	w, err := p.overClause(fn)
	if err != nil {
		return nil, err
	}
	w.WithinGroup = order
	return w, nil
}

func aliasOr(lead, trail string) string {
	if lead != "" {
		return lead
	}
	return trail
}

func (p *parser) valueExpr() (*tds.ValueExpr, error) {
	left, err := p.term()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tOp && (p.peek().text == "+" || p.peek().text == "-" || p.peek().text == "&" || p.peek().text == "|" || p.peek().text == "^") {
		op := p.peek().text
		p.next()
		right, err := p.term()
		if err != nil {
			return nil, err
		}
		left = &tds.ValueExpr{Kind: tds.ValBinary, Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) term() (*tds.ValueExpr, error) {
	left, err := p.factor()
	if err != nil {
		return nil, err
	}
	for {
		var op string
		switch {
		case p.peek().kind == tStar:
			op = "*"
		case p.peek().kind == tOp && (p.peek().text == "/" || p.peek().text == "%"):
			op = p.peek().text
		default:
			return left, nil
		}
		p.next()
		right, err := p.factor()
		if err != nil {
			return nil, err
		}
		left = &tds.ValueExpr{Kind: tds.ValBinary, Op: op, Left: left, Right: right}
	}
}

func (p *parser) factor() (*tds.ValueExpr, error) {
	if p.peek().kind == tOp && p.peek().text == "~" {
		p.next()
		f, err := p.factor()
		if err != nil {
			return nil, err
		}
		return &tds.ValueExpr{Kind: tds.ValBinary, Op: "~", Unary: true, Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}, Right: f}, nil // the bitwise not of f, written as an operator with a 0 beside it as the unary minus is
	}
	if p.peek().kind == tOp && p.peek().text == "+" {
		p.next()
		return p.factor() // a unary plus changes nothing of any type
	}
	if p.peek().kind == tOp && p.peek().text == "-" {
		p.next()
		f, err := p.factor()
		if err != nil {
			return nil, err
		}
		if _, hex := f.Lit.([]byte); hex && f.Kind == tds.ValLit && f.LitType == nil {
			return nil, &invalidOperator{"minus", "varbinary"}
		}
		if n, whole := f.Lit.(int64); whole && f.Dec == nil {
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: -n, Bound: f.Bound}, nil // the minus of an int is the constant it names; a written 0 - n stays a subtraction
		}
		if f.Kind == tds.ValLit && f.Dec != nil {
			neg := f.Dec.Neg()
			if n, whole := f.Lit.(int64); whole {
				if n == -math.MinInt32 {
					return &tds.ValueExpr{Kind: tds.ValLit, Lit: -n, Bound: f.Bound}, nil // -2147483648 is an int, however many zeros it is written with
				}
				return &tds.ValueExpr{Kind: tds.ValLit, Lit: -n, Dec: &neg, Bound: f.Bound}, nil
			}
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: -f.Lit.(float64), Dec: &neg, LitType: f.LitType, Bound: f.Bound}, nil
		}
		return &tds.ValueExpr{Kind: tds.ValBinary, Op: "-", Unary: true, Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}, Right: f}, nil
	}
	return p.primaryValue()
}

func (p *parser) primaryValue() (*tds.ValueExpr, error) {
	bound := p.peek().bound
	ve, err := p.primaryOperand()
	if err != nil {
		return ve, err
	}
	if bound && ve.Kind == tds.ValLit {
		ve.Bound = true
	}
	return ve, p.collateOperand(ve)
}

// collateOperand reads the COLLATE that follows an operand, which binds tighter than any operator, and keeps the operand for the engine: SQL Server takes the clause on a text operand only.
func (p *parser) collateOperand(ve *tds.ValueExpr) error {
	if !p.peekIs("COLLATE") {
		return nil
	}
	at := p.pos
	p.next()
	t := p.peek()
	if t.kind != tIdent || t.quoted {
		return p.syntaxNear()
	}
	p.next()
	p.collateCS = p.collateCS || fold.CaseSensitive(t.text)
	for n := len(p.collatedAt); n > 0 && p.collatedAt[n-1] >= at; n-- { // a COLLATE read again after the parser stepped back
		p.collated, p.collatedAt = p.collated[:n-1], p.collatedAt[:n-1]
	}
	if ve.Collate != "" {
		cp := *ve
		ve = &cp
	}
	ve.Collate = t.text
	p.collated = append(p.collated, ve)
	p.collatedAt = append(p.collatedAt, at)
	return nil
}

// collationRead is the one COLLATE name read from the token at start on, "" where there was none or two.
func (p *parser) collationRead(start int) string {
	name := ""
	for i, at := range p.collatedAt {
		if at < start {
			continue
		}
		if n := p.collated[i].Collate; name == "" {
			name = n
		} else if !strings.EqualFold(name, n) {
			return ""
		}
	}
	return name
}

func (p *parser) primaryOperand() (*tds.ValueExpr, error) {
	t := p.peek()
	switch {
	case p.isKeyword("CASE"):
		return p.caseExpr()
	case p.isKeyword("NULL"):
		p.next()
		return &tds.ValueExpr{Kind: tds.ValLit, Lit: nil}, nil
	case t.kind == tKeyword && p.peekN(1).kind == tLParen && !clauseWords[strings.ToUpper(t.text)]:
		// a reserved keyword that doubles as a function (LEFT/RIGHT/...), disambiguated by the '('
		p.plainCall = true
		return p.funcCall(strings.ToUpper(t.text))
	case p.isKeyword("CURRENT_TIMESTAMP"):
		p.next()
		return &tds.ValueExpr{Kind: tds.ValFunc, Func: "GETDATE"}, nil
	case t.kind == tLParen:
		p.next()
		if p.isKeyword("SELECT") || p.groupedQueryAhead() {
			sub, err := p.subquery()
			if err != nil {
				return nil, err
			}
			if p.peek().kind != tRParen {
				return nil, p.syntaxNear()
			}
			p.next()
			p.holdOneColumn(sub)
			return &tds.ValueExpr{Kind: tds.ValSubquery, Sub: sub}, nil
		}
		e, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
		return e, nil
	case t.kind == tMoney:
		p.next()
		return moneyLiteral(t.text)
	case t.kind == tString, t.kind == tNumber:
		v, err := p.literal()
		if err != nil {
			return nil, err
		}
		if d, whole := v.(sqlvalue.Decimal); whole {
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: d.Float64(), Dec: &d}, nil // an integer past an int64, the nearest float64 beside its digits
		}
		ve := &tds.ValueExpr{Kind: tds.ValLit, Lit: v, National: t.kind == tString && t.national}
		if t.kind == tNumber && strings.Contains(t.text, ".") {
			if d, ok := sqlvalue.ParseDecimal(t.text); ok {
				ve.Dec = &d
			}
		}
		if n, whole := v.(int64); whole && t.kind == tNumber && !strings.ContainsAny(t.text, "xX.") && (n > math.MaxInt32 || n < math.MinInt32 || len(t.text) > maxIntLiteralText) {
			d := sqlvalue.WholeDecimal(n, max(len(strings.TrimLeft(t.text, "0")), 1))
			ve.Dec = &d // an integer past an int, or written in more than 11 characters, is a numeric of its digits, as in SQL Server; Lit stays the int for a backend that filters on it
		}
		return ve, nil
	case p.identLike():
		if strings.HasPrefix(t.text, "@@") {
			p.next()
			if !sysVar(t.text) {
				p.holdBindErr(&sqlError{137, "Must declare the scalar variable \"" + t.text + "\"."})
			}
			return &tds.ValueExpr{Kind: tds.ValFunc, Func: strings.ToUpper(t.text)}, nil
		}
		if strings.EqualFold(t.text, "CAST") && p.peekN(1).kind == tLParen {
			return p.castExpr()
		}
		if strings.EqualFold(t.text, "CONVERT") && p.peekN(1).kind == tLParen {
			return p.convertExpr()
		}
		if (strings.EqualFold(t.text, "TRY_CAST") || strings.EqualFold(t.text, "TRY_CONVERT")) && p.peekN(1).kind == tLParen {
			var ve *tds.ValueExpr
			var err error
			if strings.EqualFold(t.text, "TRY_CAST") {
				ve, err = p.castExpr()
			} else {
				ve, err = p.convertExpr()
			}
			if ve != nil {
				ve.Try = true
			}
			return ve, err
		}
		if (strings.EqualFold(t.text, "PARSE") || strings.EqualFold(t.text, "TRY_PARSE")) && p.peekN(1).kind == tLParen {
			ve, err := p.parseExpr()
			if ve != nil {
				ve.Parse, ve.Try = true, strings.EqualFold(t.text, "TRY_PARSE")
			}
			return ve, err
		}
		if strings.EqualFold(t.text, "IIF") && p.peekN(1).kind == tLParen {
			return p.iifExpr()
		}
		switch strings.ToUpper(t.text) {
		case "DATEADD", "DATEDIFF", "DATEDIFF_BIG", "DATEPART", "DATENAME", "DATETRUNC":
			if p.peekN(1).kind == tLParen {
				return p.datePartCall(strings.ToUpper(t.text))
			}
		}
		if p.niladicCall() {
			p.next()
			return &tds.ValueExpr{Kind: tds.ValFunc, Func: strings.ToUpper(t.text)}, nil
		}
		if p.peekN(1).kind == tLParen {
			p.plainCall = true
			return p.funcCall(strings.ToUpper(t.text))
		}
		name, _ := p.qualifiedName()
		if p.dangling {
			return nil, p.syntaxNear()
		}
		if p.peek().kind == tLParen { // db.schema.func(args) — qualified function call
			fn := name
			if i := strings.LastIndexByte(fn, '.'); i >= 0 {
				fn = fn[i+1:]
			}
			p.callName = fn
			return p.funcArgs(strings.ToUpper(fn))
		}
		return &tds.ValueExpr{Kind: tds.ValCol, Col: name}, nil
	}
	return nil, p.syntaxNear()
}

// sysVar reports whether SQL Server 2022 reads the @@ name; any other is Msg 137.
func sysVar(name string) bool { return sysVars[strings.ToUpper(strings.TrimPrefix(name, "@@"))] }

// sysVars are the @@ names SQL Server 2022 reads.
var sysVars = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields("ERROR IDENTITY ROWCOUNT TRANCOUNT VERSION SPID SERVERNAME SERVICENAME LANGUAGE LANGID MAX_CONNECTIONS MAX_PRECISION NESTLEVEL OPTIONS TEXTSIZE TIMETICKS TOTAL_ERRORS CONNECTIONS CPU_BUSY IDLE IO_BUSY PACKET_ERRORS PACK_RECEIVED PACK_SENT TOTAL_READ TOTAL_WRITE DBTS CURSOR_ROWS FETCH_STATUS DATEFIRST LOCK_TIMEOUT MICROSOFTVERSION PROCID REMSERVER") {
		m[n] = true
	}
	return m
}()

// iifExpr desugars IIF(cond, yes, no) to a searched CASE so the boolean condition gets full parsing.
func (p *parser) iifExpr() (*tds.ValueExpr, error) {
	p.next() // IIF
	p.next() // (
	cond, err := p.orExpr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tComma {
		return nil, p.syntaxNear()
	}
	p.next()
	yes, err := p.valueExpr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tComma {
		return nil, p.syntaxNear()
	}
	p.next()
	no, err := p.valueExpr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return &tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Cond: cond, Result: yes}}, Else: no}, nil
}

// datePartCall keeps the datepart keyword (year/day/...) as a literal arg, not a column ref; a first argument that is not one is SQL Server's Msg 1023 once the count of arguments is right.
func (p *parser) datePartCall(name string) (*tds.ValueExpr, error) {
	written := p.next().text
	p.next() // (
	var args []*tds.ValueExpr
	notPart := false
	if p.peek().kind != tRParen {
		part := p.peek()
		if (part.kind == tIdent || part.kind == tKeyword) && p.peekN(1).kind == tComma {
			p.next()
			args = append(args, &tds.ValueExpr{Kind: tds.ValLit, Lit: strings.ToLower(part.text), Cast: part.text}) // Cast keeps the spelling the caller gave, for error 155
		} else {
			a, err := p.valueExpr()
			if err != nil {
				return nil, err
			}
			args = append(args, a)
			notPart = true
		}
	}
	for p.peek().kind == tComma {
		p.next()
		a, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		args = append(args, a)
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	if !CallCount(name, len(args)) {
		p.checkCall(written, name, len(args))
	} else if notPart {
		p.holdBindErr(&sqlError{1023, "Invalid parameter 1 specified for " + strings.ToLower(name) + "."})
	}
	return &tds.ValueExpr{Kind: tds.ValFunc, Func: name, Args: args}, nil
}

// identityItem reads IDENTITY(...) at the head of a select item of the statement's own SELECT: SQL Server reads it only there, wants an alias after it (a syntax error at the next token otherwise), and refuses it unless the SELECT has an INTO clause (Msg 177).
func (p *parser) identityItem(leadAlias string) (tds.SelectItem, error) {
	p.next()
	if p.peek().kind != tLParen {
		return tds.SelectItem{}, p.syntaxNear()
	}
	for depth := 0; ; {
		switch next := p.peek(); {
		case next.kind == tLParen:
			depth++
		case next.kind == tRParen:
			depth--
		case next.kind == tEOF || !next.quoted && next.kind != tString && strings.EqualFold(next.text, "FROM"):
			return tds.SelectItem{}, p.syntaxNear()
		}
		p.next()
		if depth == 0 {
			break
		}
	}
	alias := aliasOr(leadAlias, p.optAlias())
	if alias == "" {
		return tds.SelectItem{}, p.syntaxNear()
	}
	p.holdBindErr(&sqlError{177, "The IDENTITY function can only be used when the SELECT statement has an INTO clause."})
	return tds.SelectItem{Expr: &tds.ValueExpr{Kind: tds.ValLit}, Alias: alias}, nil
}

// funcCall parses NAME(args), including reserved-keyword names like LEFT/RIGHT; IDENTITY is no function of an expression, so SQL Server reads it as the keyword it is.
func (p *parser) funcCall(name string) (*tds.ValueExpr, error) {
	if strings.EqualFold(name, "IDENTITY") {
		return nil, p.syntaxNear()
	}
	p.callName = p.next().text
	return p.funcArgs(name)
}

// funcArgs parses ( args ) starting at the '(' (the function name is already consumed).
// unclosedCall is the error for a call whose arguments do not end in ')': SQL Server reads FROM as part of them, as in TRIM(x FROM y), so it names the token after what follows FROM.
func (p *parser) unclosedCall() error {
	if p.isKeyword("FROM") {
		p.next()
		if _, err := p.valueExpr(); err != nil {
			return err
		}
	}
	return p.syntaxNear()
}

// trimMode is LEADING, TRAILING or BOTH when the call TRIM( starts with it as a word of its own, which SQL Server reads as the end to trim and never as a column of that name; a name in brackets is a column.
func (p *parser) trimMode() string {
	t := p.peek()
	if t.quoted || t.kind != tIdent && t.kind != tKeyword {
		return ""
	}
	switch w := strings.ToUpper(t.text); w {
	case "LEADING", "TRAILING", "BOTH":
		return w
	}
	return ""
}

// trimFrom reads the string after the FROM of TRIM(chars FROM string); SQL Server stops at the first token that is not the closing parenthesis.
func (p *parser) trimFrom() (*tds.ValueExpr, error) {
	p.next() // FROM
	s, err := p.valueExpr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	return s, nil
}

// starArg is the Msg 102 of a * given to an aggregate that is not a row count, or with another argument after it: SQL Server stops at the comma that follows the *, else at the *.
func (p *parser) starArg(name string) error {
	if p.peekN(1).kind == tComma {
		p.next()
		return p.syntaxNear()
	}
	if strings.EqualFold(name, "COUNT") || strings.EqualFold(name, "COUNT_BIG") {
		return nil
	}
	return p.syntaxNear()
}

func (p *parser) funcArgs(name string) (*tds.ValueExpr, error) {
	typed := p.callName
	plain := p.plainCall
	p.plainCall = false
	p.next() // (
	var args []*tds.ValueExpr
	distinct := isAggName(name) && p.isKeyword("DISTINCT")
	if distinct {
		p.next()
	}
	jsonObject := name == "JSON_OBJECT"
	fromForm := false
	if plain && name == "TRIM" {
		if mode := p.trimMode(); mode != "" {
			p.next()
			chars, err := p.valueExpr()
			if err != nil {
				return nil, err
			}
			if !p.isKeyword("FROM") {
				return nil, p.syntaxNear()
			}
			str, err := p.trimFrom()
			if err != nil {
				return nil, err
			}
			args, fromForm = []*tds.ValueExpr{{Kind: tds.ValLit, Lit: strings.ToLower(mode)}, chars, str}, true
		}
	}
	if !fromForm && p.peek().kind != tRParen {
		for {
			if p.peek().kind == tStar {
				if isAggName(name) {
					if len(args) > 0 {
						return nil, p.syntaxNear()
					}
					if err := p.starArg(name); err != nil {
						return nil, err
					}
				}
				args = append(args, &tds.ValueExpr{Kind: tds.ValCol, Col: "*"})
				p.next()
			} else {
				a, err := p.valueExpr()
				if err != nil {
					return nil, err
				}
				args = append(args, a)
				if distinct && strings.EqualFold(name, "STRING_AGG") {
					if err := p.distinctStringAgg(); err != nil {
						return nil, err
					}
				}
				if plain && name == "TRIM" && len(args) == 1 && p.isKeyword("FROM") {
					str, err := p.trimFrom()
					if err != nil {
						return nil, err
					}
					args, fromForm = append(args, str), true
					break
				}
				if jsonObject {
					if p.peek().kind != tColon {
						return nil, p.syntaxNear()
					}
					p.next()
					v, err := p.valueExpr()
					if err != nil {
						return nil, err
					}
					args = append(args, v)
				}
			}
			if p.peek().kind == tComma {
				if plain && name == "NULLIF" && len(args) == 2 {
					return nil, p.syntaxNear() // NULLIF takes two, and SQL Server stops at the comma after them
				}
				p.next()
				continue
			}
			break
		}
	}
	if p.peek().kind != tRParen {
		return nil, p.unclosedCall()
	}
	if plain && callShort(name, len(args)) {
		return nil, p.syntaxNear() // the call that is cut short at its ')': COALESCE(), COALESCE(x), NULLIF(x), LEFT()
	}
	p.next()
	fn := &tds.ValueExpr{Kind: tds.ValFunc, Func: name, Args: args, AggDist: distinct}
	switch {
	case plain && p.peekIs("OVER") && !windowFuncNames[name]:
		if callShort(name, 0) {
			return nil, p.syntaxNear() // COALESCE, NULLIF, LEFT and RIGHT are read as the call of a reserved word, which OVER does not follow
		}
		if knownCall(name) {
			p.holdBindErr(&windowError{4113, "The function '" + typed + "' is not a valid windowing function, and cannot be used with the OVER clause."})
		} else {
			p.checkCall(typed, name, len(args))
		}
	case plain && !fromForm:
		p.checkCall(typed, name, len(args))
	}
	if p.peekIs("OVER") || p.withinFollows() {
		p.windowName = typed
		return p.windowValue(fn)
	}
	return fn, nil
}

// windowValue reads the OVER clause (and the WITHIN GROUP of an ordered-set aggregate) after a function call, so a window function is a value that arithmetic, CAST and CASE can wrap.
func (p *parser) windowValue(fn *tds.ValueExpr) (*tds.ValueExpr, error) {
	if fn.AggDist {
		p.holdBindErr(&windowError{10759, "Use of DISTINCT is not allowed with the OVER clause."})
		fn.AggDist = false
	}
	if len(fn.Args) == 1 && fn.Args[0].Kind == tds.ValCol && fn.Args[0].Col == "*" {
		fn = &tds.ValueExpr{Kind: tds.ValFunc, Func: fn.Func}
	}
	var win *tds.WindowSpec
	var err error
	if p.withinFollows() && strings.EqualFold(fn.Func, "STRING_AGG") {
		typed := p.windowName
		if typed == "" {
			typed = fn.Func
		}
		order, oerr := p.withinGroupOrder()
		if oerr != nil {
			return nil, oerr
		}
		if p.peekIs("OVER") {
			return nil, &windowError{4113, "The function '" + typed + "' is not a valid windowing function, and cannot be used with the OVER clause."}
		}
		p.windowName = ""
		fn.AggOrder = order
		return fn, nil
	}
	if p.withinFollows() {
		win, err = p.withinGroupWindow(fn)
	} else {
		win, err = p.overClause(fn)
	}
	if err != nil {
		return nil, err
	}
	return &tds.ValueExpr{Kind: tds.ValWindow, Window: win}, nil
}

func (p *parser) caseExpr() (*tds.ValueExpr, error) {
	p.next() // CASE
	ce := &tds.ValueExpr{Kind: tds.ValCase}
	if !p.isKeyword("WHEN") {
		op, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		ce.Operand = op
	}
	for p.isKeyword("WHEN") {
		p.next()
		var w tds.CaseWhen
		if ce.Operand != nil {
			mv, err := p.valueExpr()
			if err != nil {
				return nil, err
			}
			w.Match = mv
		} else {
			cond, err := p.orExpr()
			if err != nil {
				return nil, err
			}
			w.Cond = cond
		}
		if err := p.expectKeyword("THEN"); err != nil {
			return nil, err
		}
		res, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		w.Result = res
		ce.Whens = append(ce.Whens, w)
	}
	if p.isKeyword("ELSE") {
		p.next()
		el, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		ce.Else = el
	}
	if err := p.expectKeyword("END"); err != nil {
		return nil, err
	}
	return ce, nil
}

func (p *parser) castExpr() (*tds.ValueExpr, error) {
	p.next() // CAST
	p.next() // (
	inner, err := p.valueExpr()
	if err != nil {
		return nil, err
	}
	if err := p.expectKeyword("AS"); err != nil {
		return nil, err
	}
	typ, n, err := p.castTarget()
	if err != nil {
		return nil, err
	}
	prec, scale := p.castPrec, p.castScale
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return &tds.ValueExpr{Kind: tds.ValCast, Left: inner, Cast: typ, CastLen: n, CastPrec: prec, CastScale: scale}, nil
}

// parseExpr is PARSE(expr AS type [USING culture]) and TRY_PARSE: CAST's shape, the culture held as the one argument.
func (p *parser) parseExpr() (*tds.ValueExpr, error) {
	p.castFn = strings.ToUpper(p.next().text) // PARSE
	defer func() { p.castFn = "" }()
	p.next() // (
	inner, err := p.valueExpr()
	if err != nil {
		return nil, err
	}
	if err := p.expectKeyword("AS"); err != nil {
		return nil, err
	}
	typ, n, err := p.castTarget()
	if err != nil {
		return nil, err
	}
	ve := &tds.ValueExpr{Kind: tds.ValCast, Left: inner, Cast: typ, CastLen: n, CastPrec: p.castPrec, CastScale: p.castScale}
	if strings.EqualFold(p.peek().text, "USING") {
		p.next()
		culture, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		ve.Args = []*tds.ValueExpr{culture}
	}
	if p.peek().kind != tRParen {
		return nil, fmt.Errorf("tsql: expected ')' after PARSE, got %q", p.peek().text)
	}
	p.next()
	return ve, nil
}

func (p *parser) convertExpr() (*tds.ValueExpr, error) {
	p.next() // CONVERT
	p.next() // (
	typ, n, err := p.castTarget()
	if err != nil {
		return nil, err
	}
	prec, scale := p.castPrec, p.castScale
	if p.peek().kind != tComma {
		return nil, p.syntaxNear()
	}
	p.next()
	inner, err := p.valueExpr()
	if err != nil {
		return nil, err
	}
	ve := &tds.ValueExpr{Kind: tds.ValCast, Left: inner, Cast: typ, CastLen: n, CastPrec: prec, CastScale: scale}
	if p.peek().kind == tComma {
		p.next()
		style, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		ve.Args = []*tds.ValueExpr{style}
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return ve, nil
}

func (p *parser) typeName() (string, error) {
	name, _, err := p.castType()
	return name, err
}

// castType reads a type name and its length (string, binary; 30 when not given, 0 for MAX) or scale (time types; 7).
func (p *parser) castType() (string, int, error) {
	t := p.peek()
	if t.kind != tIdent && t.kind != tKeyword {
		return "", 0, p.syntaxNear()
	}
	name := strings.ToUpper(t.text)
	if name == "DEC" {
		name = "DECIMAL"
	}
	p.next()
	n := 0
	p.castPrec, p.castScale = 0, 0
	switch {
	case scaledType(name):
		n = 7 // SQL Server's default fractional-second scale
	case sizedType(name):
		n = 30 // CAST and CONVERT's default length; a declared variable's is 1, applied where it is declared
	case decimalType(name):
		p.castPrec = 18
	}
	if p.peek().kind == tLParen {
		p.next()
		if sizedType(name) || scaledType(name) {
			n = 0
			if p.peek().kind == tNumber {
				n, _ = strconv.Atoi(p.peek().text)
			}
		}
		if decimalType(name) && p.peek().kind == tNumber {
			p.castPrec, _ = strconv.Atoi(p.peek().text)
			if p.peekN(1).kind == tComma && p.peekN(2).kind == tNumber {
				p.castScale, _ = strconv.Atoi(p.peekN(2).text)
			}
		}
		for p.peek().kind != tRParen && p.peek().kind != tEOF {
			p.next()
		}
		if p.peek().kind == tRParen {
			p.next()
		}
	}
	return name, n, nil
}

func decimalType(name string) bool { return name == "DECIMAL" || name == "NUMERIC" || name == "DEC" }

func scaledType(name string) bool {
	return name == "TIME" || name == "DATETIME2" || name == "DATETIMEOFFSET"
}

func sizedType(name string) bool {
	switch name {
	case "CHAR", "VARCHAR", "NCHAR", "NVARCHAR", "BINARY", "VARBINARY":
		return true
	}
	return false
}

func (p *parser) optAlias() string {
	if p.isKeyword("AS") {
		p.next()
		if p.identLike() || p.peek().kind == tString { // FIRST, NEXT, ROWS ... are reserved only inside their clauses
			return p.takeAlias()
		}
		p.holdAliasErr()
		return ""
	}
	if (p.identLike() && !p.peekIs("OPTION") && !p.peekIs("COLLATE") && !p.forAhead()) || p.peek().kind == tString || p.peek().kind == tOpenText { // bare alias: `expr alias` with no AS; OPTION is reserved and opens the query hints; a string is an alias in a select list
		return p.takeAlias()
	}
	return ""
}

func (p *parser) takeAlias() string {
	t := p.peek()
	if t.text == "" && (t.kind == tString || t.quoted) {
		p.emptyAlias = true
		if t.kind == tString && p.emptyStrAt == 0 {
			p.emptyStrAt = p.pos + 1
		}
	}
	p.next()
	return t.text
}

// overFollowsCall is whether the call whose arguments the parser is in ends at a ')' that OVER follows.
func (p *parser) overFollowsCall() bool {
	depth := 0
	for i := p.pos; i < len(p.toks); i++ {
		switch p.toks[i].kind {
		case tLParen:
			depth++
		case tRParen:
			if depth == 0 {
				return i+1 < len(p.toks) && p.toks[i+1].isWord("OVER")
			}
			depth--
		}
	}
	return false
}

// separatorText is the text a STRING_AGG separator stands for: a string, a NULL (no text) and strings joined by +, which is NULL when a part is; a number or a national or binary string is SQL Server's Msg 8116 for the type the expression has, and any other value is its Msg 8733.
func separatorText(ve *tds.ValueExpr, name string) (string, error) {
	v, err := separatorValue(ve)
	if err != nil {
		return "", err
	}
	if v.typ != "" && v.typ != "varchar" {
		return "", &sqlError{8116, "Argument data type " + v.typ + " is invalid for argument 2 of " + strings.ToLower(name) + " function."}
	}
	if v.null {
		return "", nil
	}
	return v.text, nil
}

// sepValue is a constant of a separator: its text, whether it is NULL, and its type ("" for a NULL).
type sepValue struct {
	text string
	null bool
	typ  string
}

var sepRank = map[string]int{"int": 1, "numeric": 2, "float": 3}

var sepOps = map[string]string{"+": "add", "-": "subtract", "*": "multiply", "/": "divide", "%": "modulo"}

func separatorValue(ve *tds.ValueExpr) (sepValue, error) {
	switch {
	case ve.Kind == tds.ValLit && ve.Lit == nil:
		return sepValue{null: true}, nil
	case ve.Kind == tds.ValLit:
		typ := "numeric"
		switch ve.Lit.(type) {
		case string:
			if ve.National {
				return sepValue{typ: "nvarchar"}, nil
			}
			return sepValue{text: ve.Lit.(string), typ: "varchar"}, nil
		case int64:
			if ve.Dec == nil {
				typ = "int"
			}
		case float64:
			if ve.Dec == nil {
				typ = "float"
			}
		case []byte:
			typ = "varbinary"
		}
		return sepValue{typ: typ}, nil
	case ve.Kind == tds.ValBinary && !ve.Unary && sepOps[ve.Op] != "":
		l, lerr := separatorValue(ve.Left)
		r, rerr := separatorValue(ve.Right)
		switch {
		case lerr != nil:
			return sepValue{}, lerr
		case rerr != nil:
			return sepValue{}, rerr
		}
		return joinSeparators(ve.Op, l, r)
	case ve.Kind == tds.ValSubquery:
		return sepValue{}, &sqlError{130, "Cannot perform an aggregate function on an expression containing an aggregate or a subquery."}
	}
	return sepValue{}, &sqlError{8733, "Separator parameter for STRING_AGG must be a string literal or variable."}
}

// joinSeparators is the constant that l op r makes: the number type SQL Server gives it when one side is a number, the two strings joined by +, and its Msg 402 or 8117 for the strings an operator does not take.
func joinSeparators(op string, l, r sepValue) (sepValue, error) {
	switch {
	case sepRank[l.typ] > 0 || sepRank[r.typ] > 0:
		if sepRank[l.typ] < sepRank[r.typ] {
			return sepValue{typ: r.typ}, nil
		}
		return sepValue{typ: l.typ}, nil
	case l.typ == "" || r.typ == "":
		return sepValue{null: true, typ: l.typ + r.typ}, nil
	case l.typ == r.typ && (op == "*" || op == "/"):
		return sepValue{}, &sqlError{8117, "Operand data type " + l.typ + " is invalid for " + sepOps[op] + " operator."}
	case l.typ == r.typ && op == "+":
		return sepValue{text: l.text + r.text, null: l.null || r.null, typ: l.typ}, nil
	case l.typ == "varchar" && r.typ == "nvarchar" && op == "+", l.typ == "nvarchar" && r.typ == "varchar" && op == "+":
		return sepValue{typ: "nvarchar"}, nil
	}
	return sepValue{}, &sqlError{402, "The data types " + l.typ + " and " + r.typ + " are incompatible in the " + sepOps[op] + " operator."}
}

// windowFuncNames are the functions SQL Server reads with an OVER clause.
var windowFuncNames = map[string]bool{
	"ROW_NUMBER": true, "RANK": true, "DENSE_RANK": true, "NTILE": true, "CUME_DIST": true, "PERCENT_RANK": true,
	"LAG": true, "LEAD": true, "FIRST_VALUE": true, "LAST_VALUE": true, "PERCENTILE_CONT": true, "PERCENTILE_DISC": true,
	"COUNT": true, "SUM": true, "AVG": true, "MIN": true, "MAX": true, "COUNT_BIG": true, "STDEV": true, "STDEVP": true, "VAR": true, "VARP": true, "CHECKSUM_AGG": true,
}

// distinctStringAgg is what SQL Server says of STRING_AGG(DISTINCT x ...) after its one argument: it reads DISTINCT as no part of this call, so the comma that starts the separator is a syntax error (Msg 102), and a closing parenthesis is a call of one argument (Msg 313, found when the statement binds, so it is held). Nil where neither follows.
func (p *parser) distinctStringAgg() error {
	switch p.peek().kind {
	case tComma:
		return p.syntaxNear()
	case tRParen:
		p.holdBindErr(&sqlError{313, "An insufficient number of arguments were supplied for the procedure or function string_agg."})
	}
	return nil
}

func isAggName(s string) bool {
	switch strings.ToUpper(s) {
	case "COUNT", "SUM", "AVG", "MIN", "MAX", "COUNT_BIG", "STDEV", "STDEVP", "VAR", "VARP", "STRING_AGG", "CHECKSUM_AGG", "APPROX_COUNT_DISTINCT":
		return true
	}
	return false
}

func aggOf(s string) tds.AggFunc {
	switch strings.ToUpper(s) {
	case "COUNT":
		return tds.AggCount
	case "SUM":
		return tds.AggSum
	case "AVG":
		return tds.AggAvg
	case "MIN":
		return tds.AggMin
	case "MAX":
		return tds.AggMax
	case "COUNT_BIG":
		return tds.AggCountBig
	case "STDEV":
		return tds.AggStdev
	case "STDEVP":
		return tds.AggStdevp
	case "VAR":
		return tds.AggVar
	case "VARP":
		return tds.AggVarp
	case "STRING_AGG":
		return tds.AggStringAgg
	case "CHECKSUM_AGG":
		return tds.AggChecksumAgg
	case "APPROX_COUNT_DISTINCT":
		return tds.AggApproxCountDistinct
	}
	return tds.AggNone
}

func (p *parser) peekIs(s string) bool {
	t := p.peek()
	return (t.kind == tIdent || t.kind == tKeyword) && strings.EqualFold(t.text, s)
}

// skipParenGroup consumes a balanced ( … ) group at the current '(' (used to discard query/table hints).
func (p *parser) skipParenGroup() error {
	if p.peek().kind != tLParen {
		return p.syntaxNear()
	}
	depth := 0
	for {
		switch p.peek().kind {
		case tEOF:
			return p.syntaxNear()
		case tLParen:
			depth++
		case tRParen:
			depth--
			if depth == 0 {
				p.next()
				return nil
			}
		}
		p.next()
	}
}

// hintSource says what a FROM source is to the hints that follow it: a table (or view) by name, which takes a hint, and whether a hint written without WITH has been read already.
type hintSource struct {
	named  bool
	hinted bool
	write  bool
}

// noWithHints are the table hints SQL Server reads in brackets with no WITH before them, which it keeps for the code of older versions.
var noWithHints = map[string]bool{"NOLOCK": true, "READUNCOMMITTED": true, "READCOMMITTED": true, "READPAST": true, "ROWLOCK": true, "PAGLOCK": true, "TABLOCK": true, "TABLOCKX": true, "UPDLOCK": true, "XLOCK": true, "HOLDLOCK": true, "SERIALIZABLE": true, "REPEATABLEREAD": true, "NOWAIT": true}

// parenHintAhead is whether the tokens from the n-th on are a single such hint in brackets: (NOLOCK).
func (p *parser) parenHintAhead(n int) bool {
	h := p.peekN(n + 1)
	return p.peekN(n).kind == tLParen && h.kind == tIdent && !h.quoted && noWithHints[strings.ToUpper(h.text)] && p.peekN(n+2).kind == tRParen
}

// parenHint reads the table hint in brackets that follows a table's name, and says whether there was one.
func (p *parser) parenHint() bool {
	if !p.parenHintAhead(0) {
		return false
	}
	p.next()
	p.next()
	p.next()
	return true
}

// withWithoutBrackets is the error for a WITH that follows a source and opens no bracket: after a table SQL Server reads a name there as the start of a WITH statement (Msg 336) and INDEX as a table hint that needs its bracket (Msg 1018); after any other source the WITH starts a statement the previous one is not closed for (Msg 319).
func (p *parser) withWithoutBrackets(src hintSource) error {
	t := p.peekN(1)
	word := t.kind == tIdent || t.kind == tKeyword
	switch {
	case !src.named:
		return withNotTerminated
	case word && strings.EqualFold(t.text, "INDEX"):
		return &sqlError{1018, "Incorrect syntax near '" + t.text + "'. If this is intended as a part of a table hint, A WITH keyword and parenthesis are now required. See SQL Server Books Online for proper syntax."}
	case word && !reservedWords[strings.ToUpper(t.text)]:
		return &sqlError{336, "Incorrect syntax near '" + t.text + "'. If this is intended to be a common table expression, you need to explicitly terminate the previous statement with a semi-colon."}
	}
	p.next()
	return p.syntaxNear()
}

// tableHints parses and discards a table source's TABLESAMPLE and WITH (…) hints (honored as no-ops), and a table hint in brackets that follows the alias of a table.
func (p *parser) tableHints(src hintSource) error {
	for {
		switch {
		case src.named && !src.hinted && p.parenHintAhead(0):
			p.parenHint()
			src.hinted = true
		case !src.write && !src.hinted && p.isKeyword("WITH") && p.peekN(1).kind != tLParen:
			return p.withWithoutBrackets(src)
		case p.peekIs("TABLESAMPLE"):
			p.next()
			if p.peekIs("SYSTEM") {
				p.next()
			}
			if err := p.skipParenGroup(); err != nil {
				return err
			}
			if p.peekIs("REPEATABLE") {
				p.next()
				if err := p.skipParenGroup(); err != nil {
					return err
				}
			}
		case p.isKeyword("WITH") && p.peekN(1).kind == tLParen:
			p.next()
			if err := p.skipParenGroup(); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

// optionClause reads a trailing OPTION (hint, ...) clause. MAXRECURSION is kept on the query; the other hints SQL Server knows are read and dropped.
func (p *parser) optionClause(q *tds.Query) error {
	if !p.peekIs("OPTION") {
		return nil
	}
	p.hasOption = true
	p.next()
	if p.peek().kind != tLParen {
		return p.syntaxNear()
	}
	p.next()
	h := &hintList{}
	for {
		if err := p.hint(h); err != nil {
			return h.with(err)
		}
		switch p.peek().kind {
		case tComma:
			p.next()
			continue
		case tRParen:
			p.next()
			if h.maxRecursion != nil {
				q.MaxRecursion = *h.maxRecursion
				if q.MaxRecursion == 0 {
					q.MaxRecursion = -1
				}
			}
			return h.with(nil)
		}
		return h.with(p.afterHint(h.last))
	}
}

// hintList is what an OPTION clause has said so far: the values it kept, and the errors SQL Server raises for a value it refuses before the clause is over.
type hintList struct {
	maxRecursion *int
	maxDop       *int
	errs         []error
	last         int // the index of the first token of the hint just read
	valued       bool
}

func (h *hintList) with(err error) error {
	if err == nil && len(h.errs) == 0 {
		return nil
	}
	list := h.errs
	if err != nil {
		list = append(append([]error{}, h.errs...), err)
	}
	if len(list) == 1 {
		return list[0]
	}
	return &errorList{list: list}
}

func (h *hintList) conflict(name string) {
	e := &sqlError{1042, "Conflicting " + name + " optimizer hints specified."}
	for _, have := range h.errs {
		if have.Error() == e.Error() {
			return
		}
	}
	h.errs = append(h.errs, e)
}

func isIntText(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

var queryHints = map[string]bool{"RECOMPILE": true, "FAST": true, "HASH": true, "ORDER": true, "MERGE": true, "CONCAT": true, "LOOP": true, "FORCE": true,
	"KEEP": true, "KEEPFIXED": true, "EXPAND": true, "ROBUST": true, "OPTIMIZE": true, "PARAMETERIZATION": true, "USE": true, "LABEL": true, "QUERYTRACEON": true,
	"TABLE": true, "NO_PERFORMANCE_SPOOL": true, "MIN_GRANT_PERCENT": true, "MAX_GRANT_PERCENT": true, "IGNORE_NONCLUSTERED_COLUMNSTORE_INDEX": true}

// hint reads one hint of an OPTION clause, with the error SQL Server gives where it is not one.
func (p *parser) hint(h *hintList) error {
	t := p.peek()
	h.last = p.pos
	h.valued = false
	name := strings.ToUpper(t.text)
	if t.kind != tIdent && t.kind != tKeyword {
		return p.syntaxNear()
	}
	if name != "MAXRECURSION" && name != "MAXDOP" {
		if !queryHints[name] {
			return p.syntaxNear()
		}
		p.next()
		if name != "RECOMPILE" {
			return p.skipHintArgs()
		}
		return nil
	}
	p.next()
	h.valued = true
	v := p.peek()
	switch {
	case v.kind == tNumber && isIntText(v.text):
	case v.kind == tNumber && strings.HasSuffix(v.text, ".") && isIntText(strings.TrimSuffix(v.text, ".")):
		return &sqlError{1080, "The integer value " + v.text + " is out of range."}
	case v.kind == tLParen:
		p.next()
		return p.syntaxNear()
	case v.kind == tString || v.kind == tComma || v.kind == tRParen || v.kind == tEOF || v.kind == tOp && v.text == "=" || v.kind == tIdent && !strings.HasPrefix(v.text, "@"):
		p.pos = h.last
		return p.syntaxNear()
	default:
		return p.syntaxNear()
	}
	n, err := strconv.ParseInt(v.text, 10, 32)
	if err != nil {
		return &sqlError{1080, "The integer value " + v.text + " is out of range."}
	}
	p.next()
	switch name {
	case "MAXRECURSION":
		switch {
		case n > 32767:
			h.errs = append(h.errs, &sqlError{310, "The value " + v.text + " specified for the MAXRECURSION option exceeds the allowed maximum of 32767."})
		case h.maxRecursion != nil && *h.maxRecursion != int(n):
			h.conflict("maxrecursion")
		default:
			limit := int(n)
			h.maxRecursion = &limit
		}
	default:
		switch {
		case n > 32767:
			h.errs = append(h.errs, &sqlError{304, "'" + v.text + "' is out of range for index/statistics option 'MAXDOP'. See sp_configure option 'max degree of parallelism' for valid values."})
		case h.maxDop != nil && *h.maxDop != int(n):
			h.conflict("maxdop")
		default:
			dop := int(n)
			h.maxDop = &dop
		}
	}
	return nil
}

// skipHintArgs drops the rest of a hint SQL Server reads but this gateway does not act on, up to the comma or the bracket that ends it.
func (p *parser) skipHintArgs() error {
	depth := 0
	for {
		switch p.peek().kind {
		case tEOF:
			return p.syntaxNear()
		case tLParen:
			depth++
		case tRParen:
			if depth == 0 {
				return nil
			}
			depth--
		case tComma:
			if depth == 0 {
				return nil
			}
		}
		p.next()
	}
}

// afterHint is the error for a token that follows a hint where a comma or the closing bracket should: SQL Server names the token after a word it took for the next hint.
func (p *parser) afterHint(first int) error {
	t := p.peek()
	word := (t.kind == tIdent || t.kind == tKeyword) && !reservedWords[strings.ToUpper(t.text)] && !strings.HasPrefix(t.text, "@")
	hint := strings.ToUpper(p.toks[first].text)
	switch {
	case word && (hint == "MAXRECURSION" || hint == "MAXDOP") && (strings.EqualFold(t.text, "MAXRECURSION") || strings.EqualFold(t.text, "MAXDOP")) && p.peekN(1).kind == tNumber:
		p.pos = first
		return p.syntaxNear()
	case word && (hint == "MAXRECURSION" || hint == "MAXDOP"):
		p.next()
		return p.syntaxNear()
	case word && hint == "RECOMPILE" && (strings.EqualFold(t.text, "MAXRECURSION") || strings.EqualFold(t.text, "MAXDOP")):
		p.next()
		return p.syntaxNear()
	case word || t.kind == tNumber && hint == "RECOMPILE":
		p.pos = first
		return p.syntaxNear()
	}
	return p.syntaxNear()
}

func (p *parser) pivotClause(q *tds.Query) error {
	switch {
	case p.peekIs("PIVOT"):
		p.next()
		spec, err := p.parsePivot()
		if err != nil {
			return err
		}
		q.Pivot = spec
	case p.peekIs("UNPIVOT"):
		p.next()
		spec, err := p.parseUnpivot()
		if err != nil {
			return err
		}
		q.Unpivot = spec
	}
	return nil
}

// parsePivot parses ( Agg(valueCol) FOR pivotCol IN (v1, v2, …) ) AS alias.
func (p *parser) parsePivot() (*tds.PivotSpec, error) {
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	if !p.identLike() {
		return nil, p.syntaxNear()
	}
	agg := strings.ToUpper(p.peek().text)
	p.next()
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	valCol := "*"
	if p.peek().kind == tStar {
		p.next()
	} else {
		name, ok := p.qualifiedName()
		if !ok {
			return nil, p.syntaxNear()
		}
		valCol = name
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	if !p.peekIs("FOR") {
		return nil, p.syntaxNear()
	}
	p.next()
	pivotCol, ok := p.qualifiedName()
	if !ok {
		return nil, p.syntaxNear()
	}
	values, err := p.inValueList()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return &tds.PivotSpec{Agg: agg, ValueCol: valCol, PivotCol: pivotCol, Values: values, Alias: p.optTableAlias()}, nil
}

// parseUnpivot parses ( valueCol FOR nameCol IN (c1, c2, …) ) AS alias.
func (p *parser) parseUnpivot() (*tds.UnpivotSpec, error) {
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	valCol, ok := p.qualifiedName()
	if !ok {
		return nil, p.syntaxNear()
	}
	if !p.peekIs("FOR") {
		return nil, p.syntaxNear()
	}
	p.next()
	nameCol, ok := p.qualifiedName()
	if !ok {
		return nil, p.syntaxNear()
	}
	cols, err := p.inValueList()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return &tds.UnpivotSpec{ValueCol: valCol, NameCol: nameCol, Columns: cols, Alias: p.optTableAlias()}, nil
}

// inValueList parses `IN ( a, b, … )`, the column/value list shared by PIVOT and UNPIVOT.
func (p *parser) inValueList() ([]string, error) {
	if err := p.expectKeyword("IN"); err != nil {
		return nil, err
	}
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	list, err := p.identList()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return list, nil
}

// groupByClause reads the GROUP BY list: terms and ROLLUP, CUBE and GROUPING SETS elements that cross with one another, then the legacy WITH ROLLUP or WITH CUBE of a list of plain terms.
func (p *parser) groupByClause(q *tds.Query) error {
	sets := [][]string{nil}
	var universe, plain []string
	special := false
	for {
		var elem [][]string
		switch {
		case p.peekIs("ROLLUP") && p.peekN(1).kind == tLParen:
			cols, err := p.parenIdentList(q)
			if err != nil {
				return err
			}
			elem, special = rollupSets(cols), true
		case p.peekIs("CUBE") && p.peekN(1).kind == tLParen:
			cols, err := p.parenIdentList(q)
			if err != nil {
				return err
			}
			elem, special = cubeSets(cols), true
		case p.peekIs("GROUPING") && p.peekN(1).kind == tIdent && strings.EqualFold(p.peekN(1).text, "SETS"):
			listed, err := p.groupingSetsClause(q)
			if err != nil {
				return err
			}
			elem, special = listed, true
		default:
			name, err := p.groupTerm(q)
			if err != nil {
				return err
			}
			plain = append(plain, name)
			elem = [][]string{{name}}
		}
		for _, set := range elem {
			for _, c := range set {
				if !slices.Contains(universe, c) {
					universe = append(universe, c)
				}
			}
		}
		sets = crossSets(sets, elem)
		if p.peek().kind != tComma {
			break
		}
		p.next()
	}
	if p.peekIs("WITH") && p.peekN(1).kind == tIdent {
		legacy := strings.ToUpper(p.peekN(1).text)
		if legacy == "ROLLUP" || legacy == "CUBE" {
			if special {
				return &sqlError{10702, "The WITH CUBE and WITH ROLLUP options are not permitted with a ROLLUP, CUBE, or GROUPING SETS specification."}
			}
			p.next()
			p.next()
			q.GroupBy = plain
			if legacy == "ROLLUP" {
				q.GroupingSets = rollupSets(plain)
			} else {
				q.GroupingSets = cubeSets(plain)
			}
			return nil
		}
	}
	if !special {
		q.GroupBy = plain
		return nil
	}
	q.GroupBy, q.GroupingSets = universe, sets
	return nil
}

// crossSets is the grouping sets of two GROUP BY elements side by side: each set of a with each set of b, a column once.
func crossSets(a, b [][]string) [][]string {
	out := make([][]string, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			set := slices.Clone(x)
			for _, c := range y {
				if !slices.Contains(set, c) {
					set = append(set, c)
				}
			}
			out = append(out, set)
		}
	}
	return out
}

// groupTermList is the plain GROUP BY list: each term is a column, or an expression that q names by a synthetic column in GroupExprs.
func (p *parser) groupTermList(q *tds.Query) ([]string, error) {
	var out []string
	for {
		name, err := p.groupTerm(q)
		if err != nil {
			return nil, err
		}
		out = append(out, name)
		if p.peek().kind != tComma {
			return out, nil
		}
		p.next()
	}
}

func (p *parser) groupTerm(q *tds.Query) (string, error) {
	start := p.pos
	p.collateCS = false
	if name, ok := p.qualifiedName(); ok {
		if next := p.peek(); next.kind != tLParen && next.kind != tOp && next.kind != tStar {
			return name, p.groupColumn(q, name)
		}
	}
	p.pos = start
	switch p.peek().kind {
	case tEOF, tComma, tRParen, tStar, tDot, tColon:
		return "", p.syntaxNear()
	}
	ve, err := p.valueExpr()
	if err != nil {
		return "", err
	}
	if ve.Kind == tds.ValCol {
		p.groupCollate(q, ve.Col)
		return ve.Col, nil
	}
	name := fmt.Sprintf("__grp%d", len(q.GroupExprs))
	q.GroupExprs = append(q.GroupExprs, tds.GroupExpr{Name: name, Expr: ve})
	p.groupCollate(q, name)
	return name, nil
}

// groupColumn reads the COLLATE after a column of GROUP BY.
func (p *parser) groupColumn(q *tds.Query, name string) error {
	if err := p.collateOperand(&tds.ValueExpr{Kind: tds.ValCol, Col: name}); err != nil {
		return err
	}
	p.groupCollate(q, name)
	return nil
}

// groupCollate records a GROUP BY term that a _CS_ COLLATE was read after.
func (p *parser) groupCollate(q *tds.Query, name string) {
	if !p.collateCS || slices.Contains(q.GroupByCaseSensitive, name) {
		return
	}
	q.GroupByCaseSensitive = append(q.GroupByCaseSensitive, name)
}

// optCollate consumes a trailing `COLLATE name` and reports whether that collation is case-sensitive.
func (p *parser) optCollate() (bool, error) {
	if !p.peekIs("COLLATE") {
		return false, nil
	}
	p.next()
	t := p.peek()
	if t.kind != tIdent && t.kind != tKeyword {
		return false, p.syntaxNear()
	}
	p.next()
	return fold.CaseSensitive(t.text), nil
}

// parenIdentList consumes a ROLLUP/CUBE name then a parenthesized list of terms.
func (p *parser) parenIdentList(q *tds.Query) ([]string, error) {
	p.next() // ROLLUP / CUBE
	p.next() // (
	cols, err := p.groupTermList(q)
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return cols, nil
}

// groupingSetsClause parses GROUPING SETS ( set, ... ) where each set is ( terms ), (), or a bare term.
func (p *parser) groupingSetsClause(q *tds.Query) ([][]string, error) {
	p.next() // GROUPING
	p.next() // SETS
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	var sets [][]string
	for {
		var set []string
		if p.peek().kind == tLParen {
			p.next()
			if p.peek().kind != tRParen {
				cols, err := p.groupTermList(q)
				if err != nil {
					return nil, err
				}
				set = cols
			}
			if p.peek().kind != tRParen {
				return nil, p.syntaxNear()
			}
			p.next()
		} else {
			name, err := p.groupTerm(q)
			if err != nil {
				return nil, err
			}
			set = []string{name}
		}
		sets = append(sets, set)
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return sets, nil
}

// rollupSets expands ROLLUP(a,b,c) to the grouping sets (a,b,c),(a,b),(a),().
func rollupSets(cols []string) [][]string {
	sets := make([][]string, 0, len(cols)+1)
	for n := len(cols); n >= 0; n-- {
		sets = append(sets, append([]string{}, cols[:n]...))
	}
	return sets
}

// cubeSets expands CUBE(a,b) to every subset: (a,b),(a),(b),().
func cubeSets(cols []string) [][]string {
	n := len(cols)
	sets := make([][]string, 0, 1<<n)
	for mask := (1 << n) - 1; mask >= 0; mask-- {
		var set []string
		for i := 0; i < n; i++ {
			if mask&(1<<(n-1-i)) != 0 {
				set = append(set, cols[i])
			}
		}
		sets = append(sets, set)
	}
	return sets
}

// partitionList reads the PARTITION BY terms of an OVER: columns, and expressions, which come as a name no column can have beside the expression itself; constants put every row in one partition and are dropped.
func (p *parser) partitionList() ([]string, []*tds.ValueExpr, error) {
	var out []string
	var exprs []*tds.ValueExpr
	for {
		ve, err := p.valueExpr()
		if err != nil {
			return nil, nil, err
		}
		switch {
		case constantOnly(ve):
		case ve.Kind == tds.ValCol && ve.Collate == "":
			out = append(out, ve.Col)
			exprs = append(exprs, nil)
		default:
			out = append(out, partitionKeyName(len(out)))
			exprs = append(exprs, ve)
		}
		if p.peek().kind != tComma {
			if !slices.ContainsFunc(exprs, func(e *tds.ValueExpr) bool { return e != nil }) {
				exprs = nil
			}
			return out, exprs, nil
		}
		p.next()
	}
}

// partitionKeyName is the name PARTITION BY gives the expression at index i of its terms: it starts with the one character no name can hold, so no column or alias is called that.
func partitionKeyName(i int) string { return "\x00partition" + strconv.Itoa(i) }

// constantOnly is whether an expression is made of literals and operators alone.
func constantOnly(ve *tds.ValueExpr) bool {
	if ve == nil {
		return true
	}
	switch ve.Kind {
	case tds.ValLit:
		return true
	case tds.ValBinary, tds.ValCast:
		for _, c := range append([]*tds.ValueExpr{ve.Left, ve.Right}, ve.Args...) {
			if !constantOnly(c) {
				return false
			}
		}
		return true
	}
	return false
}

func (p *parser) identList() ([]string, error) {
	var out []string
	for {
		name, ok := p.qualifiedName()
		if !ok {
			return nil, p.syntaxNear()
		}
		out = append(out, name)
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	return out, nil
}

func (p *parser) tableName() (db, schema, table string, err error) {
	if !p.identLike() {
		return "", "", "", p.syntaxNear()
	}
	parts := []string{p.peek().text}
	p.next()
	for p.peek().kind == tDot {
		p.next()
		if p.peek().kind == tDot && len(parts) == 1 {
			parts = append(parts, "")
			p.next()
		}
		if !p.identLike() {
			return "", "", "", p.syntaxNear()
		}
		parts = append(parts, p.peek().text)
		p.next()
	}
	p.written = strings.Join(parts, ".")
	table = parts[len(parts)-1]
	if len(parts) >= 2 {
		schema = parts[len(parts)-2]
	}
	if len(parts) >= 3 {
		db = parts[len(parts)-3]
	}
	return db, schema, table, nil
}

func (p *parser) orExpr() (*tds.Expr, error) {
	left, err := p.andExpr()
	if err != nil {
		return nil, err
	}
	if !p.isKeyword("OR") {
		return left, nil
	}
	terms := []*tds.Expr{left}
	for p.isKeyword("OR") {
		p.next()
		t, err := p.andExpr()
		if err != nil {
			return nil, err
		}
		terms = append(terms, t)
	}
	return &tds.Expr{Or: terms}, nil
}

func (p *parser) andExpr() (*tds.Expr, error) {
	left, err := p.notExpr()
	if err != nil {
		return nil, err
	}
	if !p.isKeyword("AND") {
		return left, nil
	}
	terms := []*tds.Expr{left}
	for p.isKeyword("AND") {
		p.next()
		t, err := p.notExpr()
		if err != nil {
			return nil, err
		}
		terms = append(terms, t)
	}
	return &tds.Expr{And: terms}, nil
}

func (p *parser) notExpr() (*tds.Expr, error) {
	if p.isKeyword("NOT") {
		p.next()
		e, err := p.notExpr()
		if err != nil {
			return nil, err
		}
		return &tds.Expr{Not: e}, nil
	}
	return p.primaryExpr()
}

func (p *parser) primaryExpr() (*tds.Expr, error) {
	if p.isKeyword("EXISTS") {
		p.next()
		if p.peek().kind != tLParen {
			return nil, p.syntaxNear()
		}
		p.next()
		sub, err := p.subquery()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
		return &tds.Expr{Pred: &tds.Predicate{Op: tds.OpExists, Sub: sub}}, nil
	}
	if p.peek().kind == tLParen {
		start := p.pos
		p.next()
		e, err := p.orExpr()
		if err == nil && p.peek().kind != tRParen {
			err = p.syntaxNear()
		}
		if err == nil {
			p.next()
			return e, nil
		}
		stopped := p.pos
		p.pos = start
		e, perr := p.predicate()
		if perr == nil {
			return e, nil
		}
		if err != nil && stopped >= p.pos {
			return nil, err
		}
		return nil, perr
	}
	return p.predicate()
}

func (p *parser) predicate() (*tds.Expr, error) {
	p.collateCS = false
	start := p.pos
	left, err := p.valueExpr()
	if err != nil {
		return nil, err
	}
	cs := p.collateCS
	collate := func() {
		cs = cs || p.collateCS
	}
	leftLabel := operandLabel(left)
	col := ""
	var leftExpr *tds.ValueExpr
	if left.Kind == tds.ValCol {
		col = left.Col
	} else {
		leftExpr = left
	}
	mk := func(op tds.Op, val any) *tds.Expr {
		return &tds.Expr{Pred: &tds.Predicate{Column: col, LeftExpr: leftExpr, Op: op, Value: val, CaseSensitive: cs, Collate: p.collationRead(start)}}
	}

	// `col NOT IN/LIKE/BETWEEN …` — consume the leading NOT and negate the membership predicate.
	neg := false
	if p.isKeyword("NOT") {
		p.next()
		neg = true
	}
	wrap := func(e *tds.Expr) *tds.Expr {
		if neg {
			return &tds.Expr{Not: e}
		}
		return e
	}

	switch {
	case p.isKeyword("IS"):
		p.next()
		op := tds.OpIsNull
		if p.isKeyword("NOT") {
			p.next()
			op = tds.OpIsNotNull
		}
		if err := p.expectKeyword("NULL"); err != nil {
			return nil, err
		}
		return mk(op, nil), nil

	case p.isKeyword("IN"):
		p.next()
		if p.peek().kind != tLParen {
			return nil, p.syntaxNear()
		}
		p.next()
		if p.isKeyword("SELECT") {
			sub, err := p.subquery()
			if err != nil {
				return nil, err
			}
			if p.peek().kind != tRParen {
				return nil, p.syntaxNear()
			}
			p.next()
			p.holdOneColumn(sub)
			p.holdSub("equal to", leftLabel, sub)
			return wrap(&tds.Expr{Pred: &tds.Predicate{Column: col, LeftExpr: leftExpr, Op: tds.OpIn, Sub: sub, CaseSensitive: cs, Collate: p.collationRead(start)}}), nil
		}
		if p.peek().kind == tLParen {
			if sub, ok := p.nestedQuery(); ok {
				p.holdOneColumn(sub)
				p.holdSub("equal to", leftLabel, sub)
				return wrap(&tds.Expr{Pred: &tds.Predicate{Column: col, LeftExpr: leftExpr, Op: tds.OpIn, Sub: sub, CaseSensitive: cs, Collate: p.collationRead(start)}}), nil
			}
		}
		var vals []any
		var exprs []*tds.ValueExpr
		var nationals []bool
		labels := []string{leftLabel}
		for {
			national := p.peek().kind == tString && p.peek().national
			held := len(p.collated)
			v, ve, err := p.inMember()
			if err != nil {
				return nil, err
			}
			collate()
			if ve == nil && len(p.collated) > held {
				labels = append(labels, p.collated[len(p.collated)-1].Collate)
			} else {
				labels = append(labels, operandLabel(ve))
			}
			vals = append(vals, v)
			exprs = append(exprs, ve)
			nationals = append(nationals, national)
			if p.peek().kind != tComma {
				break
			}
			p.next()
		}
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
		if leftLabel != "" {
			p.holdConflict("equal to", labels...)
		}
		if !slices.ContainsFunc(exprs, func(e *tds.ValueExpr) bool { return e != nil }) {
			in := mk(tds.OpIn, vals)
			if slices.Contains(nationals, true) {
				in.Pred.ValueNational = nationals
			}
			return wrap(in), nil
		}
		eqs := make([]*tds.Expr, len(vals))
		for i := range vals {
			switch {
			case exprs[i] != nil:
				eqs[i] = mk(tds.OpEq, exprs[i])
			case nationals[i]:
				eqs[i] = mk(tds.OpEq, &tds.ValueExpr{Kind: tds.ValLit, Lit: vals[i], National: true})
			default:
				eqs[i] = mk(tds.OpEq, vals[i])
			}
		}
		if len(eqs) == 1 {
			return wrap(eqs[0]), nil
		}
		return wrap(&tds.Expr{Or: eqs}), nil

	case p.isKeyword("LIKE"):
		p.next()
		pat, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		collate()
		if p.peekIs("ESCAPE") {
			p.next()
			esc, err := p.likeEscape()
			if err != nil {
				return nil, err
			}
			mark := &tds.ValueExpr{Kind: tds.ValLit, Lit: string(esc)}
			if err := p.collateOperand(mark); err != nil {
				return nil, err
			}
			collate()
			p.holdConflict("like", leftLabel, operandLabel(pat), mark.Collate)
			e := mk(tds.OpLike, pat)
			e.Pred.Escape = esc
			return wrap(e), nil
		}
		p.holdConflict("like", leftLabel, operandLabel(pat))
		// A literal pattern stays a string, the form a backend may push; any other is evaluated per row.
		if s, ok := pat.Lit.(string); ok && pat.Kind == tds.ValLit {
			e := mk(tds.OpLike, s)
			if pat.National {
				e.Pred.ValueNational = []bool{true}
			}
			return wrap(e), nil
		}
		return wrap(mk(tds.OpLike, pat)), nil

	case p.isKeyword("BETWEEN"):
		p.next()
		lo, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		collate()
		p.holdConflict("greater than or equal to", leftLabel, operandLabel(lo))
		if err := p.expectKeyword("AND"); err != nil {
			return nil, err
		}
		hi, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		collate()
		p.holdConflict("less than or equal to", leftLabel, operandLabel(hi))
		return wrap(&tds.Expr{And: []*tds.Expr{mk(tds.OpGe, boundValue(lo)), mk(tds.OpLe, boundValue(hi))}}), nil
	}

	if neg {
		return nil, p.syntaxNear()
	}
	opTok := p.peek()
	if opTok.kind != tOp {
		return nil, p.syntaxNear()
	}
	p.next()
	op, err := mapOp(opTok.text)
	if err != nil {
		return nil, err
	}
	if word := p.quantifier(); word != "" {
		p.next()
		sub, err := p.quantifiedQuery()
		if err != nil {
			return nil, err
		}
		p.holdSub(opConflictName[op], leftLabel, sub)
		return quantified(col, leftExpr, op, word, sub, cs, p.collationRead(start)), nil
	}
	at := p.pos
	whole, width := p.wholeVariable()
	rhs, err := p.valueExpr()
	if err != nil {
		return nil, err
	}
	collate()
	p.holdConflict(opConflictName[op], leftLabel, operandLabel(rhs))
	if whole != nil && op == tds.OpEq && p.pos-at == width {
		rhs = whole
	}
	return mk(op, rhs), nil
}

// likeEscape reads ESCAPE's argument, which T-SQL requires to be one character.
func (p *parser) likeEscape() (rune, error) {
	t := p.peek()
	if t.kind == tString && utf8.RuneCountInString(t.text) != 1 {
		return 0, &sqlError{506, "The invalid escape character \"" + t.text + "\" was specified in a LIKE predicate."}
	}
	if t.kind != tString {
		return 0, fmt.Errorf("tsql: the ESCAPE character must be a single-character string, got %q", t.text)
	}
	p.next()
	r, _ := utf8.DecodeRuneInString(t.text)
	return r, nil
}

// boundValue keeps a literal BETWEEN bound in its literal form, an N'..' literal, a float literal and an expression bound as an expression.
func boundValue(ve *tds.ValueExpr) any {
	if _, float := ve.Lit.(float64); float && ve.Dec == nil {
		return ve
	}
	if ve.Kind == tds.ValLit && !ve.National {
		return ve.Lit
	}
	return ve
}

// exponentAhead is whether the number at the current token, after a minus, is written with an exponent, which is a float where any other number with a point is a decimal.
func (p *parser) exponentAhead() bool {
	at := 0
	if t := p.peek(); t.kind == tOp && t.text == "-" {
		at = 1
	}
	t := p.peekN(at)
	return t.kind == tNumber && isExponent(t.text)
}

// inMember reads an IN list member: a plain literal (a backend can push it) or an expression.
func (p *parser) inMember() (any, *tds.ValueExpr, error) {
	start := p.pos
	if p.exponentAhead() {
		ve, err := p.valueExpr()
		return nil, ve, err // a float keeps its type as an expression, for a plain number is read as the decimal it was written
	}
	if v, err := p.literal(); err == nil {
		if text, ok := v.(string); ok && p.peekIs("COLLATE") {
			if err := p.collateOperand(&tds.ValueExpr{Kind: tds.ValLit, Lit: text}); err != nil {
				return nil, nil, err
			}
		}
		if p.peek().kind == tComma || p.peek().kind == tRParen {
			return v, nil, nil
		}
	}
	p.pos = start
	ve, err := p.valueExpr()
	if err != nil {
		return nil, nil, err
	}
	return nil, ve, nil
}

func (p *parser) literalList() ([]any, error) {
	var out []any
	for {
		v, err := p.literal()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	return out, nil
}

func (p *parser) literal() (any, error) {
	if p.isKeyword("NULL") {
		p.next()
		return nil, nil
	}
	if whole, width := p.wholeVariable(); whole != nil {
		p.pos += width
		return whole.Lit, nil
	}
	if p.peek().kind != tString && strings.EqualFold(p.peek().text, "CAST") && p.peekN(1).kind == tLParen && strings.EqualFold(p.peekN(2).text, "NULL") && p.peekN(2).kind != tString {
		p.next()
		for depth := 0; ; { // a typed NULL, which batch writes for a NULL variable
			t := p.next()
			switch t.kind {
			case tLParen:
				depth++
			case tRParen:
				depth--
			case tEOF:
				return nil, fmt.Errorf("tsql: expected ) after CAST")
			}
			if depth == 0 {
				return nil, nil
			}
		}
	}
	if p.peek().kind == tOp && p.peek().text == "-" && p.peekN(1).kind == tNumber {
		p.next()
		v, err := p.literal()
		if err != nil {
			return nil, err
		}
		return negated(v)
	}
	t := p.peek()
	switch t.kind {
	case tString:
		p.next()
		return t.text, nil
	case tNumber:
		p.next()
		if isExponent(t.text) {
			f, err := strconv.ParseFloat(t.text, 64)
			if err != nil {
				return nil, &floatRange{t.text}
			}
			return f, nil
		}
		if strings.Contains(t.text, ".") {
			if _, _, plain := sqlvalue.ParseExact(t.text); plain {
				if _, ok := sqlvalue.ParseDecimal(t.text); !ok {
					return nil, &outOfRange{t.text}
				}
			}
			f, err := strconv.ParseFloat(t.text, 64)
			if err != nil {
				return nil, err
			}
			return f, nil
		}
		if len(t.text) >= 2 && (t.text[1] == 'x' || t.text[1] == 'X') {
			return hexBytes(t.text[2:]), nil
		}
		n, err := strconv.ParseInt(t.text, 10, 64)
		if err != nil {
			return bigWhole(t.text, err)
		}
		return n, nil
	default:
		return nil, p.syntaxNear()
	}
}

// maxIntLiteralText is the longest an integer literal is written, zeros included, and still read as an int.
const maxIntLiteralText = 11

// hexBytes is the varbinary a hex literal names: two digits a byte, an odd count read with a 0 in front, and 0x alone the empty one.
func hexBytes(digits string) []byte {
	if len(digits)%2 == 1 {
		digits = "0" + digits
	}
	out, _ := hex.DecodeString(digits)
	if out == nil {
		out = []byte{}
	}
	return out
}

// invalidOperator is SQL Server's error 403 for an operator written in front of a constant of a type it does not take.
type invalidOperator struct{ op, typ string }

func (e *invalidOperator) Error() string {
	return "Invalid operator for data type. Operator equals " + e.op + ", type equals " + e.typ + "."
}
func (e *invalidOperator) SQLNumber() int { return 403 }

// negated is the minus of a number literal.
func negated(v any) (any, error) {
	switch x := v.(type) {
	case []byte:
		return nil, &invalidOperator{"minus", "varbinary"}
	case int64:
		return -x, nil
	case float64:
		return -x, nil
	case sqlvalue.Decimal:
		return x.Neg(), nil
	}
	return v, nil
}

// isExponent is a number token with an exponent (1e3, 1.5E-2), which is a float; a hex literal is not.
func isExponent(text string) bool {
	return strings.ContainsAny(text, "eE") && !strings.HasPrefix(text, "0x") && !strings.HasPrefix(text, "0X")
}

// floatRange is SQL Server's error 168 for a float literal past the range of a double.
type floatRange struct{ text string }

func (e *floatRange) Error() string {
	return "The floating point value '" + e.text + "' is out of the range of computer representation (8 bytes)."
}
func (e *floatRange) SQLNumber() int { return 168 }

// outOfRange is SQL Server's error 1007 for a number of more than 38 digits, written as it was written.
type outOfRange struct{ text string }

func (e *outOfRange) Error() string {
	return "The number '" + e.text + "' is out of the range for numeric representation (maximum precision 38)."
}
func (e *outOfRange) SQLNumber() int { return 1007 }

// bigWhole reads an integer literal that does not fit an int64 as the numeric(p, 0) of its digits, as SQL Server does; past 38 digits it is error 1007.
func bigWhole(text string, parseErr error) (any, error) {
	if strings.Trim(text, "0123456789") != "" {
		return nil, parseErr
	}
	if len(strings.TrimLeft(text, "0")) > sqlvalue.MaxPrecision {
		return nil, &outOfRange{text}
	}
	d, ok := sqlvalue.ParseDecimal(text)
	if !ok {
		return nil, parseErr
	}
	return d, nil
}

// rowCountOrUnknown is rowCount, except that a variable the batch layer left as a name is one no DECLARE made, which SQL Server answers with Msg 137 once the statement is read.
func (p *parser) rowCountOrUnknown(unknown *[]error, number int, message string) (int, error) {
	if t := p.peek(); t.kind == tIdent && strings.HasPrefix(t.text, "@") && (!strings.HasPrefix(t.text, "@@") || !sysVar(t.text)) {
		p.next()
		*unknown = append(*unknown, &sqlError{137, "Must declare the scalar variable \"" + t.text + "\"."})
		return 0, nil
	}
	return p.rowCount(number, message)
}

func (p *parser) holdUnknownVariables(errs []error) {
	switch len(errs) {
	case 0:
	case 1:
		p.holdBindErr(errs[0])
	default:
		p.holdBindErr(&errorList{list: errs})
	}
}

func (p *parser) intLit() (int, error) {
	t := p.peek()
	if t.kind != tNumber {
		return 0, p.syntaxNear()
	}
	n, err := strconv.Atoi(t.text)
	if err != nil {
		return 0, fmt.Errorf("tsql: bad number %q", t.text)
	}
	p.next()
	return n, nil
}

// rowCount is the number of an OFFSET or a FETCH: a whole number, a number that is none (a point, an exponent or a hex literal, which SQL Server refuses as no integer), or the CAST of a literal that a variable was bound as, which is refused too unless its type is a whole number.
func (p *parser) rowCount(number int, message string) (int, error) {
	if t := p.peek(); t.kind == tNumber {
		if _, err := strconv.Atoi(t.text); err != nil {
			return 0, &sqlError{number, message}
		}
	}
	if !p.peek().isWord("CAST") {
		return p.intLit()
	}
	ve, err := p.primaryOperand()
	if err != nil {
		return 0, err
	}
	switch strings.ToUpper(ve.Cast) {
	case "TINYINT", "SMALLINT", "INT", "BIGINT":
		if n, ok := ve.Left.Lit.(int64); ok && ve.Left.Kind == tds.ValLit && ve.Left.Dec == nil && n >= 0 {
			return int(n), nil
		}
		return 0, p.syntaxNear()
	}
	return 0, &sqlError{number, message}
}

func (p *parser) orderList(statement bool) ([]tds.OrderItem, error) {
	var out []tds.OrderItem
	for {
		var item tds.OrderItem
		start := p.pos
		p.collateCS = false
		held := len(p.collated)
		ve, err := p.valueExpr()
		if err != nil {
			return nil, err
		}
		written := p.pos - start
		collate := len(p.collated) > held
		item.CaseSensitive = p.collateCS
		switch n, whole := orderPosition(ve); {
		case ve.Kind == tds.ValCol:
			item.Column, item.Collate = ve.Col, ve.Collate
		case statement && whole && (!ve.Bound || written == 1): // a bare variable is still the position it names, as before
			item.Ordinal = n
			if collate {
				p.holdBindErr(&windowError{447, "Expression type int is invalid for COLLATE clause."})
			}
		default:
			item.Expr = ve
		}

		if p.isKeyword("ASC") {
			p.next()
		} else if p.isKeyword("DESC") {
			item.Desc = true
			p.next()
		}
		out = append(out, item)
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	return out, nil
}

// orderPosition reads an ORDER BY term that is a whole number written as an int (a sign or parentheses around it count) as the position it names.
func orderPosition(ve *tds.ValueExpr) (int, bool) {
	if ve.Kind != tds.ValLit || ve.Dec != nil {
		return 0, false
	}
	n, whole := ve.Lit.(int64)
	return int(n), whole
}

func mapOp(s string) (tds.Op, error) {
	switch s {
	case "=":
		return tds.OpEq, nil
	case "<>", "!=":
		return tds.OpNe, nil
	case "<":
		return tds.OpLt, nil
	case "<=", "!>":
		return tds.OpLe, nil
	case ">":
		return tds.OpGt, nil
	case ">=", "!<":
		return tds.OpGe, nil
	}
	return 0, fmt.Errorf("tsql: unknown operator %q", s)
}

// moneyLiteral is the money a literal such as $5, £ -.5 or $1.23456 names: its number rounded to 4 decimals, half away from zero, and Msg 151 for one past the range of a money.
func moneyLiteral(text string) (*tds.ValueExpr, error) {
	rest := strings.TrimLeft(text[moneySymbolLen(text):], " ")
	neg := strings.HasPrefix(rest, "-")
	rest = strings.TrimLeft(rest, "+-")
	whole, frac, _ := strings.Cut(rest, ".")
	frac += "00000"
	units, _ := new(big.Int).SetString("0"+whole+frac[:moneyScale], 10)
	if frac[moneyScale] >= '5' {
		units.Add(units, big.NewInt(1))
	}
	if neg {
		units.Neg(units)
	}
	if !units.IsInt64() {
		return nil, &sqlError{151, "'" + text + "' is an invalid money value."}
	}
	d := sqlvalue.NewDecimal(units, 19, moneyScale)
	mt := types.Type{Kind: types.Decimal, Precision: 19, Scale: moneyScale, Name: "money"}
	return &tds.ValueExpr{Kind: tds.ValLit, Lit: d.Float64(), Dec: &d, LitType: &mt}, nil
}

const moneyScale = 4
