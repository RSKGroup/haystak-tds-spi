// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"fmt"
	"strings"
)

// Stmt is one node of a parsed control batch.
type Stmt interface{ isStmt() }

type Block struct{ Stmts []Stmt }
type Raw struct{ SQL string }
type Declare struct{ Vars []declVar }
type Set struct{ Name, Expr string }
type Print struct{ Expr string }
type Return struct{}
type Break struct{}
type Continue struct{}
type If struct {
	Cond       string
	Then, Else Stmt
}
type While struct {
	Cond string
	Body Stmt
}

// Try is BEGIN TRY … END TRY BEGIN CATCH … END CATCH (wired in the error-model wave).
type Try struct{ Body, Catch Stmt }

// Throw is THROW [n, msg, state]; Raiserror is RAISERROR(msg, sev, state) (error-model wave).
type Throw struct{ Args string }
type Raiserror struct {
	Args     string // the arguments between the parentheses
	SetError bool   // WITH SETERROR
}

type declVar struct{ name, typ, init string }

func (*Block) isStmt()     {}
func (*Raw) isStmt()       {}
func (*Declare) isStmt()   {}
func (*Set) isStmt()       {}
func (*Print) isStmt()     {}
func (*Return) isStmt()    {}
func (*Break) isStmt()     {}
func (*Continue) isStmt()  {}
func (*If) isStmt()        {}
func (*While) isStmt()     {}
func (*Try) isStmt()       {}
func (*Throw) isStmt()     {}
func (*Raiserror) isStmt() {}

type parser struct {
	toks []tok
	pos  int
}

func parse(sql string) (*Block, error) {
	p := &parser{toks: lex(sql)}
	stmts, err := p.stmtList(nil)
	if err != nil {
		return nil, err
	}
	if !p.eof() {
		return nil, fmt.Errorf("control: unexpected %q", p.toks[p.pos].text)
	}
	return &Block{stmts}, nil
}

func (p *parser) eof() bool { return p.pos >= len(p.toks) }
func (p *parser) peek() tok { return p.toks[p.pos] }
func (p *parser) advance() {
	p.pos++
}

func (p *parser) skipSemis() {
	for !p.eof() && p.peek().kind == tSemi {
		p.advance()
	}
}

// stmtList reads statements until EOF or one of the terminator keywords (END / ELSE / CATCH / TRY).
func (p *parser) stmtList(terms map[string]bool) ([]Stmt, error) {
	var out []Stmt
	for {
		p.skipSemis()
		if p.eof() {
			break
		}
		t := p.peek()
		if terms != nil && t.kind == tWord && terms[strings.ToUpper(t.text)] {
			break
		}
		s, err := p.stmt()
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (p *parser) stmt() (Stmt, error) {
	if p.eof() {
		return nil, fmt.Errorf("control: statement expected at the end of the batch")
	}
	t := p.peek()
	if t.kind == tWord {
		switch strings.ToUpper(t.text) {
		case "BEGIN":
			if p.pos+1 < len(p.toks) && eqKw(p.toks[p.pos+1], "TRY") {
				return p.tryStmt()
			}
			if beginsTran(p.toks, p.pos) {
				return &Raw{SQL: p.rawStmt()}, nil
			}
			return p.block()
		case "IF":
			return p.ifStmt()
		case "WHILE":
			return p.whileStmt()
		case "DECLARE":
			return p.declare()
		case "SET":
			return p.setStmt()
		case "PRINT":
			p.advance()
			return &Print{Expr: p.readToStmtBound()}, nil
		case "THROW":
			p.advance()
			return &Throw{Args: p.readToStmtBound()}, nil
		case "RAISERROR":
			p.advance()
			return p.raiserror(), nil
		case "RETURN":
			p.advance()
			p.readToStmtBound()
			return &Return{}, nil
		case "BREAK":
			p.advance()
			p.readToStmtBound()
			return &Break{}, nil
		case "CONTINUE":
			p.advance()
			p.readToStmtBound()
			return &Continue{}, nil
		case "WAITFOR":
			p.advance()
			kind := ""
			if !p.eof() && p.peek().kind == tWord {
				kind = strings.ToUpper(p.peek().text)
				p.advance()
			}
			val := strings.Trim(strings.TrimSpace(p.readToStmtBound()), "'")
			return &Waitfor{isDelay: kind == "DELAY", val: val}, nil
		}
	}
	return &Raw{SQL: p.rawStmt()}, nil
}

// raiserror reads what follows RAISERROR: the parenthesized arguments and the options of WITH (LOG, NOWAIT, SETERROR).
func (p *parser) raiserror() *Raiserror {
	r := &Raiserror{}
	if p.eof() || p.peek().kind != tParenL {
		r.Args = p.readToStmtBound()
		return r
	}
	var ts []tok
	for depth := 0; !p.eof(); {
		t := p.peek()
		switch t.kind {
		case tParenL:
			depth++
		case tParenR:
			depth--
		}
		p.advance()
		if depth == 0 {
			break
		}
		ts = append(ts, t)
	}
	r.Args = render(ts[1:]) // the first token is the opening parenthesis
	if !p.eof() && eqKw(p.peek(), "WITH") {
		p.advance()
		for !p.eof() && p.peek().kind == tWord && raiserrorOptions[strings.ToUpper(p.peek().text)] {
			r.SetError = r.SetError || eqKw(p.peek(), "SETERROR")
			p.advance()
			if !p.eof() && p.peek().kind == tOther && p.peek().text == "," {
				p.advance()
			}
		}
	}
	if !p.eof() && p.peek().kind == tSemi {
		p.advance()
	}
	return r
}

var raiserrorOptions = map[string]bool{"LOG": true, "NOWAIT": true, "SETERROR": true}

func (p *parser) block() (Stmt, error) {
	p.advance() // BEGIN
	stmts, err := p.stmtList(map[string]bool{"END": true})
	if err != nil {
		return nil, err
	}
	if p.eof() || !eqKw(p.peek(), "END") {
		return nil, fmt.Errorf("control: expected END to close BEGIN")
	}
	p.advance() // END
	return &Block{Stmts: stmts}, nil
}

func (p *parser) ifStmt() (Stmt, error) {
	p.advance() // IF
	cond := p.readCond()
	then, err := p.stmt()
	if err != nil {
		return nil, err
	}
	out := &If{Cond: cond, Then: then}
	save := p.pos
	p.skipSemis()
	if !p.eof() && eqKw(p.peek(), "ELSE") {
		p.advance()
		els, err := p.stmt()
		if err != nil {
			return nil, err
		}
		out.Else = els
	} else {
		p.pos = save
	}
	return out, nil
}

func (p *parser) whileStmt() (Stmt, error) {
	p.advance() // WHILE
	cond := p.readCond()
	body, err := p.stmt()
	if err != nil {
		return nil, err
	}
	return &While{Cond: cond, Body: body}, nil
}

// tryStmt parses BEGIN TRY … END TRY BEGIN CATCH … END CATCH.
func (p *parser) tryStmt() (Stmt, error) {
	p.advance() // BEGIN
	p.advance() // TRY
	body, err := p.stmtList(map[string]bool{"END": true})
	if err != nil {
		return nil, err
	}
	if err := p.expectEndKw("TRY"); err != nil {
		return nil, err
	}
	p.skipSemis()
	if p.eof() || !eqKw(p.peek(), "BEGIN") || p.pos+1 >= len(p.toks) || !eqKw(p.toks[p.pos+1], "CATCH") {
		return nil, fmt.Errorf("control: expected BEGIN CATCH after END TRY")
	}
	p.advance() // BEGIN
	p.advance() // CATCH
	catch, err := p.stmtList(map[string]bool{"END": true})
	if err != nil {
		return nil, err
	}
	if err := p.expectEndKw("CATCH"); err != nil {
		return nil, err
	}
	return &Try{Body: &Block{body}, Catch: &Block{catch}}, nil
}

func (p *parser) expectEndKw(kw string) error {
	if p.eof() || !eqKw(p.peek(), "END") {
		return fmt.Errorf("control: expected END %s", kw)
	}
	p.advance() // END
	if p.eof() || !eqKw(p.peek(), kw) {
		return fmt.Errorf("control: expected END %s", kw)
	}
	p.advance() // TRY/CATCH
	return nil
}

func (p *parser) declare() (Stmt, error) {
	p.advance() // DECLARE
	body := p.readToStmtBound()
	var vars []declVar
	for _, part := range splitTopCommas(body) {
		part = strings.TrimSpace(part)
		name := firstWord(part)
		if !strings.HasPrefix(name, "@") {
			return nil, fmt.Errorf("control: DECLARE expects @name, got %q", part)
		}
		v := declVar{name: strings.ToLower(strings.TrimPrefix(name, "@"))}
		rest := strings.TrimSpace(part[len(name):])
		if eq := topEq(rest); eq >= 0 {
			v.typ = strings.TrimSpace(rest[:eq])
			v.init = strings.TrimSpace(rest[eq+1:])
		} else {
			v.typ = rest
		}
		vars = append(vars, v)
	}
	return &Declare{Vars: vars}, nil
}

func (p *parser) setStmt() (Stmt, error) {
	p.advance() // SET
	body := p.readToStmtBound()
	eq := topEq(body)
	name := strings.TrimSpace(body)
	if eq >= 0 {
		name = strings.TrimSpace(body[:eq])
	}
	if !strings.HasPrefix(name, "@") {
		return &Raw{SQL: "SET " + body}, nil // SET NOCOUNT ON etc.: pass through to the engine
	}
	if eq < 0 {
		return nil, fmt.Errorf("control: SET %s expects '='", name)
	}
	expr := strings.TrimSpace(body[eq+1:])
	if op := compoundOp(body, eq); op != "" { // SET @v += e is SET @v = @v + (e)
		name = strings.TrimSpace(body[:eq-1])
		expr = name + " " + op + " (" + expr + ")"
	}
	return &Set{Name: strings.ToLower(strings.TrimPrefix(name, "@")), Expr: expr}, nil
}

// compoundOp is the operator of a compound assignment (+= -= *= /= %= &= |= ^=) whose '=' stands at body[eq], "" for a plain one.
func compoundOp(body string, eq int) string {
	if eq > 0 && strings.IndexByte("+-*/%&|^", body[eq-1]) >= 0 {
		return string(body[eq-1])
	}
	return ""
}

// boundaryWord bounds a statement, tracking CASE…END so a CASE's ELSE/END isn't taken as a boundary.
func boundaryWord(t tok, depth int, caseDepth *int) bool {
	if t.kind != tWord {
		return false
	}
	switch strings.ToUpper(t.text) {
	case "CASE":
		*caseDepth++
		return false
	case "END":
		if *caseDepth > 0 {
			*caseDepth--
			return false
		}
	}
	return depth == 0 && *caseDepth == 0 && isStmtKeyword(t)
}

// boundary is boundaryWord for the token at the parser's position: the IF of DROP ... IF EXISTS bounds nothing.
func (p *parser) boundary(t tok, depth int, caseDepth *int) bool {
	return boundaryWord(t, depth, caseDepth) && !dropIf(p.toks, p.pos)
}

// dropIf is whether toks[i] is the IF of DROP <object> IF EXISTS, which is no control flow.
func dropIf(toks []tok, i int) bool {
	return i >= 2 && i+1 < len(toks) && eqKw(toks[i], "IF") && eqKw(toks[i+1], "EXISTS") && eqKw(toks[i-2], "DROP")
}

// readCond reads a condition: tokens until a statement keyword at paren depth 0.
func (p *parser) readCond() string {
	var ts []tok
	depth, caseDepth := 0, 0
	for !p.eof() {
		t := p.peek()
		switch t.kind {
		case tParenL:
			depth++
		case tParenR:
			if depth > 0 {
				depth--
			}
		case tSemi:
			p.advance()
			return render(ts)
		}
		if p.boundary(t, depth, &caseDepth) {
			break
		}
		ts = append(ts, t)
		p.advance()
	}
	return render(ts)
}

// readToStmtBound reads the rest of a simple statement: until ';' (consumed) or a statement keyword
// at paren depth 0 (left for the next statement).
func (p *parser) readToStmtBound() string {
	var ts []tok
	depth, caseDepth := 0, 0
	for !p.eof() {
		t := p.peek()
		if t.kind == tSemi {
			p.advance()
			break
		}
		if t.kind == tParenL {
			depth++
		}
		if t.kind == tParenR && depth > 0 {
			depth--
		}
		if p.boundary(t, depth, &caseDepth) {
			break
		}
		ts = append(ts, t)
		p.advance()
	}
	return render(ts)
}

// rawStmt reads a plain SQL statement: its leading keyword, then until ';' or the next statement keyword.
func (p *parser) rawStmt() string {
	var ts []tok
	depth, caseDepth := 0, 0
	first := true
	lead := ""
	sawValues, sawSet := false, false
	for !p.eof() {
		t := p.peek()
		if t.kind == tSemi {
			p.advance()
			break
		}
		if t.kind == tParenL {
			depth++
		}
		if t.kind == tParenR && depth > 0 {
			depth--
		}
		b := p.boundary(t, depth, &caseDepth)
		if first && t.kind == tWord {
			lead = strings.ToUpper(t.text)
		}
		if lead == "INSERT" && t.kind == tWord && strings.EqualFold(t.text, "VALUES") {
			sawValues = true
		}
		if b && lead == "INSERT" && !sawValues { // INSERT … SELECT/EXEC is one statement; a SELECT after VALUES is the next
			switch strings.ToUpper(t.text) {
			case "SELECT", "EXEC", "EXECUTE":
				b = false
			}
		}
		if b && lead == "UPDATE" && !sawSet && strings.EqualFold(t.text, "SET") { // the SET of an UPDATE is its own; a second one starts a statement
			sawSet, b = true, false
		}
		if b && (lead == "BEGIN" || lead == "COMMIT") && strings.EqualFold(t.text, "WITH") { // BEGIN TRAN n WITH MARK, COMMIT WITH (DELAYED_DURABILITY = ON)
			b = false
		}
		if b && strings.EqualFold(t.text, "SELECT") && continuesQuery(ts) { // UNION [ALL], EXCEPT and INTERSECT take the SELECT after them into the statement
			b = false
		}
		if !first && b {
			break
		}
		ts = append(ts, t)
		p.advance()
		first = false
	}
	return render(ts)
}

// continuesQuery is whether the tokens of a statement end where a set operator wants its second query: UNION, UNION ALL, EXCEPT or INTERSECT.
func continuesQuery(ts []tok) bool {
	n := len(ts)
	if n == 0 {
		return false
	}
	switch {
	case eqKw(ts[n-1], "UNION"), eqKw(ts[n-1], "EXCEPT"), eqKw(ts[n-1], "INTERSECT"):
		return true
	case eqKw(ts[n-1], "ALL"):
		return n > 1 && eqKw(ts[n-2], "UNION")
	}
	return false
}

func render(ts []tok) string {
	var b strings.Builder
	for i, t := range ts {
		if i > 0 && (t.sp || !dottedName(ts[i-1], t)) {
			b.WriteByte(' ')
		}
		b.WriteString(t.text)
	}
	return b.String()
}

// dottedName is whether two tokens written side by side are parts of one name, as [dbo].[p] and dbo.[p] are.
func dottedName(prev, t tok) bool {
	dots := func(x tok) bool { return x.kind == tOther && strings.Trim(x.text, ".") == "" }
	return dots(t) || strings.HasSuffix(prev.text, ".")
}

func firstWord(s string) string {
	s = strings.TrimSpace(s)
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i]
		}
	}
	return s
}

// topEq / splitTopCommas operate at paren depth 0, skipping '…' strings.
func topEq(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			i = skipStr(s, i)
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case '=':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func splitTopCommas(s string) []string {
	var out []string
	start, depth := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			i = skipStr(s, i)
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

func skipStr(s string, i int) int {
	for i++; i < len(s); i++ {
		if s[i] == '\'' {
			return i
		}
	}
	return i
}
