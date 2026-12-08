// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
)

// SQL Server reads the whole batch before it runs a statement of it, and refuses a batch that makes a # table twice (Msg 2714), declares a variable twice (Msg 134) or names a table variable where a table goes (Msg 102); the text is read here with the tokens of tx.go, so a name in a string or a comment is not one.

// nameClash is Msg 2714, an object name that is taken: found as the batch is read (state 1, the batch makes the name twice, and nothing of it runs) or as it runs (state 6, the name is there already, and the transaction ends).
type nameClash struct {
	*numberedError
	read bool
}

func (e *nameClash) SQLCompiled() bool { return e.read }

func (e *nameClash) SQLState() uint8 {
	if e.read {
		return 1
	}
	return 6
}

func (e *nameClash) SQLFate() sqlerr.Fate {
	if e.read {
		return sqlerr.Batch
	}
	return sqlerr.BatchRollback
}

func nameTaken(name string, read bool) error {
	return &nameClash{&numberedError{2714, "There is already an object named '" + name + "' in the database."}, read}
}

// nameScan reads the names of one batch: the # tables it makes and the variables it declares, and the first error in the text.
type nameScan struct {
	toks     []txTok
	declared map[string]bool // the variables declared so far, in lower case
	made     map[string]bool // the # tables made so far, in lower case
	err      error
}

// batchNameError is the error SQL Server answers for a batch whose names clash, before it runs any statement of it: the first in the text (it sends one for each clash, and the gateway the first).
func batchNameError(sql string) error {
	n := &nameScan{toks: txTokens(sql), declared: map[string]bool{}, made: map[string]bool{}}
	n.scan()
	return n.err
}

func (n *nameScan) word(i int) string {
	if i < len(n.toks) && n.toks[i].kind == 'w' {
		return strings.ToUpper(n.toks[i].text)
	}
	return ""
}

func (n *nameScan) punct(i int, p string) bool {
	return i < len(n.toks) && n.toks[i].kind == 'o' && n.toks[i].text == p
}

func (n *nameScan) fail(err error) {
	if n.err == nil {
		n.err = err
	}
}

// objectName reads the name that starts at token i: words and [names] joined by dots, an empty part where two dots stand together; it answers the last part with its brackets off and the token after the name.
func (n *nameScan) objectName(i int) (string, int) {
	last := ""
	for i < len(n.toks) && (n.toks[i].kind == 'w' || n.toks[i].kind == 'b') {
		last = strings.TrimSuffix(strings.TrimPrefix(n.toks[i].text, "["), "]")
		i++
		dots := 0
		for n.punct(i, ".") {
			dots++
			i++
		}
		if dots == 0 {
			break
		}
	}
	return last, i
}

func (n *nameScan) scan() {
	kw := "" // the statement word that the text is in now: INTO after SELECT makes a table, after INSERT or OUTPUT it does not
	for i := 0; i < len(n.toks); i++ {
		if n.toks[i].kind != 'w' {
			continue
		}
		switch up := strings.ToUpper(n.toks[i].text); up {
		case "SELECT", "INSERT", "OUTPUT", "MERGE":
			kw = up
		case "INTO":
			if kw == "SELECT" {
				n.make(i + 1)
			}
		case "DECLARE":
			i = n.declare(i+1) - 1
		case "CREATE", "ALTER":
			n.create(i, up)
		case "DROP":
			n.dropTable(i)
		case "TRUNCATE":
			if n.word(i+1) == "TABLE" && i+2 < len(n.toks) && n.toks[i+2].kind == 'v' {
				n.fail(&numberedError{102, "Incorrect syntax near '" + n.toks[i+2].text + "'."})
			}
		}
	}
}

// make records the # table that the name at token i makes: a second time is Msg 2714.
func (n *nameScan) make(i int) {
	name, _ := n.objectName(i)
	if !strings.HasPrefix(name, "#") {
		return
	}
	key := strings.ToLower(name)
	if n.made[key] {
		n.fail(nameTaken(name, true))
	}
	n.made[key] = true
}

// create reads CREATE TABLE (a # table made), CREATE INDEX (a table variable it names is a syntax error) and CREATE and ALTER of a procedure or function (its parameters are variables of the batch; CREATE OR ALTER is read at its ALTER).
func (n *nameScan) create(i int, up string) {
	j := i + 1
	switch n.word(j) {
	case "TABLE":
		if up == "CREATE" {
			n.make(j + 1)
		}
	case "PROC", "PROCEDURE", "FUNCTION":
		n.routine(j + 1)
	default:
		if up != "CREATE" {
			return
		}
		for n.word(j) == "UNIQUE" || n.word(j) == "CLUSTERED" || n.word(j) == "NONCLUSTERED" {
			j++
		}
		if n.word(j) != "INDEX" {
			return
		}
		_, j = n.objectName(j + 1)
		if n.word(j) == "ON" && j+1 < len(n.toks) && n.toks[j+1].kind == 'v' {
			n.fail(&numberedError{102, "Incorrect syntax near '" + n.toks[j+1].text + "'."})
		}
	}
}

// dropTable reads DROP TABLE [IF EXISTS] @v, which SQL Server does not take.
func (n *nameScan) dropTable(i int) {
	if n.word(i+1) != "TABLE" {
		return
	}
	j := i + 2
	if n.word(j) == "IF" && n.word(j+1) == "EXISTS" {
		j += 2
	}
	if j < len(n.toks) && n.toks[j].kind == 'v' {
		n.fail(&numberedError{102, "Incorrect syntax near '" + n.toks[j].text + "'."})
	}
}

// declareName records a variable of the batch: a second of the same name (the case does not count) is Msg 134.
func (n *nameScan) declareName(name string) {
	key := strings.ToLower(name)
	if n.declared[key] {
		n.fail(&numberedError{134, "The variable name '" + name + "' has already been declared. Variable names must be unique within a query batch or stored procedure."})
	}
	n.declared[key] = true
}

// declare reads the list of a DECLARE that starts at token i and answers the token after it: each name is a variable, and the value of one cannot name another of the same statement (Msg 137).
func (n *nameScan) declare(i int) int {
	fresh := map[string]bool{}
	for n.declares(i) {
		n.declareName(n.toks[i].text)
		fresh[strings.ToLower(n.toks[i].text)] = true
		depth := 0
		j := i + 1
	list:
		for ; j < len(n.toks); j++ {
			t := n.toks[j]
			switch {
			case n.punct(j, "("):
				depth++
			case n.punct(j, ")"):
				depth--
			case t.kind == 'v' && fresh[strings.ToLower(t.text)]:
				n.fail(&numberedError{137, "Must declare the scalar variable \"" + t.text + "\"."})
			case depth > 0:
			case t.kind == ';' || n.punct(j, ","):
				break list
			case t.kind == 'w' && stopsDeclare[strings.ToUpper(t.text)]:
				break list
			}
		}
		if j >= len(n.toks) || !n.punct(j, ",") {
			return j
		}
		i = j + 1
	}
	return i
}

// declares is whether token i is a variable with its type after it: a variable that a later statement names after a comma has none.
func (n *nameScan) declares(i int) bool {
	if i+1 >= len(n.toks) || n.toks[i].kind != 'v' {
		return false
	}
	next := n.toks[i+1]
	return next.kind == 'b' || next.kind == 'w' && !stopsDeclare[strings.ToUpper(next.text)]
}

// stopsDeclare are the words that begin the statement after a DECLARE that has no semicolon, where the statement may name a variable of the DECLARE.
var stopsDeclare = map[string]bool{
	"SELECT": true, "SET": true, "INSERT": true, "UPDATE": true, "DELETE": true, "IF": true, "WHILE": true, "BEGIN": true,
	"PRINT": true, "EXEC": true, "EXECUTE": true, "DECLARE": true, "RAISERROR": true,
}

// routine reads the head of the procedure or function whose name starts at token i, up to its AS: each is a variable of the batch, and so is the table a function returns.
func (n *nameScan) routine(i int) {
	for ; i < len(n.toks); i++ {
		switch t := n.toks[i]; {
		case t.kind == 'w' && strings.EqualFold(t.text, "AS"):
			return
		case t.kind == 'v':
			n.declareName(t.text)
		}
	}
}
