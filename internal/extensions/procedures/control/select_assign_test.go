// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import "testing"

// A SELECT that sets a variable is control flow wherever it stands in the batch, with DISTINCT, ALL or TOP before the variable and with the compound operators (1542).
func TestASelectThatSetsAVariableIsControlFlowWhereverItStands(t *testing.T) {
	for in, want := range map[string]bool{
		"DECLARE @x int SELECT @x = 1 SELECT @x":            true,
		"INSERT t VALUES (1) SELECT @x = 2":                 true,
		"SELECT 1 AS a SELECT @x = a FROM t":                true,
		"SELECT TOP 1 @x = a FROM t ORDER BY a":             true,
		"SELECT TOP (2) @x = a FROM t":                      true,
		"SELECT TOP (@n + 1) @x = a FROM t":                 true,
		"SELECT TOP @n @x = a FROM t":                       true,
		"SELECT TOP 5 PERCENT @x = a FROM t":                true,
		"SELECT DISTINCT @x = a FROM t":                     true,
		"SELECT ALL TOP 1 @x = a FROM t":                    true,
		"SELECT @x += 1":                                    true,
		"SELECT @x -= 1, @y *= 2":                           true,
		"SELECT @x /= 2":                                    true,
		"SELECT @x %= 2":                                    true,
		"SELECT @x |= 1":                                    true,
		"SELECT @x":                                         false,
		"SELECT @x, @y":                                     false,
		"SELECT TOP 1 a FROM t":                             false,
		"SELECT TOP 1 @x FROM t":                            false,
		"SELECT a = @x FROM t":                              false,
		"SELECT @x <= 1":                                    false,
		"SELECT @x >= 1":                                    false,
		"SELECT 1 = 1":                                      false,
		"SELECT (SELECT @x = 1)":                            false,
		"SELECT TOP":                                        false,
		"SELECT TOP (":                                      false,
		"SELECT DISTINCT":                                   false,
		"INSERT t SELECT 1 WHERE 1 = 1":                     false,
		"UPDATE t SET @v = a":                               true, // 1546: the variable takes the value of the last row the UPDATE visits
		"DECLARE @x int = 1; SELECT @x = @x + 1; SELECT @x": true,
		"SELECT * FROM t WHERE a = 1 SELECT @x = 1 FROM t":  true,
		"SELECT * FROM t WHERE a = @x SELECT a FROM t":      false,
	} {
		if got := HasControlFlow(in); got != want {
			t.Errorf("HasControlFlow(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestTheModifiersOfASelectListAreCutOff(t *testing.T) {
	for _, c := range []struct{ in, mods, rest string }{
		{"@x = 1", "", "@x = 1"},
		{"TOP 1 @x = a", "TOP 1 ", "@x = a"},
		{"top (2) @x = a", "top (2) ", "@x = a"},
		{"TOP(2) @x = a", "TOP (2) ", "@x = a"},
		{"TOP (@n + (1)) @x = a", "TOP (@n + (1)) ", "@x = a"},
		{"TOP @n @x = a", "TOP @n ", "@x = a"},
		{"TOP 5 PERCENT @x = a", "TOP 5 PERCENT ", "@x = a"},
		{"DISTINCT @x = a", "DISTINCT ", "@x = a"},
		{"ALL TOP 1 @x = a", "ALL TOP 1 ", "@x = a"},
		{"DISTINCT TOP 2 @x = a, @y = b", "DISTINCT TOP 2 ", "@x = a, @y = b"},
		{"TOP", "TOP ", ""},
		{"", "", ""},
	} {
		if mods, rest := splitSelectModifiers(c.in); mods != c.mods || rest != c.rest {
			t.Errorf("splitSelectModifiers(%q) = %q, %q; want %q, %q", c.in, mods, rest, c.mods, c.rest)
		}
	}
}

func TestAnAssignmentItemIsReadWithItsOperator(t *testing.T) {
	for _, c := range []struct{ in, name, op, expr string }{
		{"@x = 1", "x", "", " 1"},
		{"@x=1", "x", "", "1"},
		{"@x += 1", "x", "+", " 1"},
		{"@x-=a - 1", "x", "-", "a - 1"},
		{"@Total *= (SELECT 2)", "Total", "*", " (SELECT 2)"},
		{"@x %= 2", "x", "%", " 2"},
		{"@x ^= 2", "x", "^", " 2"},
		{"@x = @y = 2", "x", "", " @y = 2"},
		{"@x = a >= b", "x", "", " a >= b"},
	} {
		m := assignItem.FindStringSubmatch(c.in)
		if m == nil || m[1] != c.name || m[2] != c.op || m[3] != c.expr {
			t.Errorf("assignItem(%q) = %q, want %q %q %q", c.in, m, c.name, c.op, c.expr)
		}
	}
	for _, in := range []string{"@x", "@x <= 1", "@x >= 1", "@x <> 1", "a = 1", "@x != 1", "@x"} {
		if m := assignItem.FindStringSubmatch(in); m != nil {
			t.Errorf("assignItem(%q) = %q, want none", in, m)
		}
	}
}
