// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"reflect"
	"testing"
)

// A number with an exponent is one word, the sign inside it is not a plus or a minus; a name that ends in e (x1e, 0x1e) before a sign is a name and an operator.
func TestANumberWithAnExponentIsOneWord(t *testing.T) {
	cases := []struct {
		sql  string
		want []string
	}{
		{"1.5e+3", []string{"1.5e+3"}},
		{"2E5", []string{"2E5"}},
		{"1e-5", []string{"1e-5"}},
		{"7E+2,", []string{"7E+2", ","}},
		{".5e1", []string{".", "5e1"}},
		{"5-3", []string{"5", "-", "3"}},
		{"15-3", []string{"15", "-", "3"}},
		{"12+3", []string{"12", "+", "3"}},
		{"0x1e-5", []string{"0x1e", "-", "5"}},
		{"x1e-5", []string{"x1e", "-", "5"}},
		{"@e-1", []string{"@e", "-", "1"}},
		{"1.2.3e+4", []string{"1.2.3e", "+", "4"}},
		{"1e+", []string{"1e", "+"}},
		{"e+3", []string{"e", "+", "3"}},
		{"3e0", []string{"3e0"}},
		{"1e+0", []string{"1e+0"}},
		{"1e+x", []string{"1e", "+", "x"}},
		{"3e-a", []string{"3e", "-", "a"}},
		{"1#e+5", []string{"1#e", "+", "5"}},
		{"1e-9", []string{"1e-9"}},
		{"1e+10", []string{"1e+10"}},
	}
	for _, c := range cases {
		var got []string
		for _, tk := range lex(c.sql) {
			got = append(got, tk.text)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("lex(%q) = %q, want %q", c.sql, got, c.want)
		}
	}
}

// UNION, UNION ALL, EXCEPT and INTERSECT take the SELECT after them into the statement of the query; a SELECT after anything else starts one of its own.
func TestASetOperatorKeepsItsSecondQueryInTheStatement(t *testing.T) {
	cases := []struct {
		sql  string
		want []string
	}{
		{"IF 1 = 1 SELECT 1 AS a UNION ALL SELECT 2 UNION ALL SELECT 3", []string{"SELECT 1 AS a UNION ALL SELECT 2 UNION ALL SELECT 3"}},
		{"IF 1 = 1 SELECT 1 AS a UNION SELECT 2", []string{"SELECT 1 AS a UNION SELECT 2"}},
		{"IF 1 = 1 SELECT 1 AS a EXCEPT SELECT 2", []string{"SELECT 1 AS a EXCEPT SELECT 2"}},
		{"IF 1 = 1 SELECT 1 AS a INTERSECT SELECT 1", []string{"SELECT 1 AS a INTERSECT SELECT 1"}},
		{"IF 1 = 1 SELECT 1 AS a UNION ALL (SELECT 2)", []string{"SELECT 1 AS a UNION ALL ( SELECT 2 )"}},
		{"IF 1 = 1 SELECT 1 AS a UNION ALL SELECT 2; SELECT 7 AS z", []string{"SELECT 1 AS a UNION ALL SELECT 2", "SELECT 7 AS z"}},
		{"IF 1 = 1 INSERT #p SELECT 5 UNION ALL SELECT 6", []string{"INSERT #p SELECT 5 UNION ALL SELECT 6"}},
		{"PRINT 1\nSELECT 2 AS a\nSELECT 3 AS b", nil},
		{"ALL SELECT 1", nil},
	}
	for _, c := range cases {
		blk, err := parse(c.sql)
		if err != nil {
			t.Errorf("parse(%q): %v", c.sql, err)
			continue
		}
		var got []string
		var walk func(s Stmt)
		walk = func(s Stmt) {
			switch x := s.(type) {
			case *Block:
				for _, y := range x.Stmts {
					walk(y)
				}
			case *Raw:
				got = append(got, x.SQL)
			case *If:
				walk(x.Then)
			}
		}
		walk(blk)
		if c.want != nil && !reflect.DeepEqual(got, c.want) {
			t.Errorf("parse(%q) statements %q, want %q", c.sql, got, c.want)
		}
	}
	blk, err := parse("PRINT 1\nSELECT 2 AS a\nSELECT 3 AS b")
	if err != nil {
		t.Fatal(err)
	}
	raws := 0
	for _, s := range blk.Stmts {
		if _, ok := s.(*Raw); ok {
			raws++
		}
	}
	if raws != 2 {
		t.Errorf("two SELECTs with no operator between them are %d statements, want 2", raws)
	}
}

// SET @v op= e is SET @v = @v op (e), for each of the eight operators, with the sign of a number and the spaces as they come (the statement is rendered with a space between tokens).
func TestACompoundSetIsTheAssignmentOfTheOperation(t *testing.T) {
	cases := []struct{ sql, name, expr string }{
		{"SET @i += 1", "i", "@i + (1)"},
		{"SET @i -= 2", "i", "@i - (2)"},
		{"SET @i *= 3", "i", "@i * (3)"},
		{"SET @i /= 4", "i", "@i / (4)"},
		{"SET @i %= 5", "i", "@i % (5)"},
		{"SET @i &= 6", "i", "@i & (6)"},
		{"SET @i |= 7", "i", "@i | (7)"},
		{"SET @i ^= 8", "i", "@i ^ (8)"},
		{"SET @i+=1", "i", "@i + (1)"},
		{"SET @i -= -1", "i", "@i - (- 1)"},
		{"SET @s += ' = ' + 'b'", "s", "@s + (' = ' + 'b')"},
		{"SET @i = 1 + 2", "i", "1 + 2"},
		{"SET @i = -1", "i", "- 1"},
		{"SET @i=-1", "i", "- 1"},
		{"SET @i = @i + 1", "i", "@i + 1"},
	}
	for _, c := range cases {
		blk, err := parse(c.sql)
		if err != nil {
			t.Errorf("parse(%q): %v", c.sql, err)
			continue
		}
		s, ok := blk.Stmts[0].(*Set)
		if len(blk.Stmts) != 1 || !ok || s.Name != c.name || s.Expr != c.expr {
			t.Errorf("parse(%q) = %+v, want SET %s = %s", c.sql, blk.Stmts, c.name, c.expr)
		}
	}
}
