// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "testing"

// A bracket after the name of a table is a hint only where it holds one hint word; any other list is read as it was, as the arguments of a table function.
func TestABracketAfterATableIsAHintOnlyForOneHintWord(t *testing.T) {
	for _, c := range []struct {
		sql  string
		hint bool
	}{
		{"SELECT id FROM users (NOLOCK)", true},
		{"SELECT id FROM users (nolock)", true},
		{"SELECT id FROM users (NOWAIT)", true},
		{"SELECT id FROM users (HOLDLOCK)", true},
		{"SELECT id FROM users u (NOLOCK)", true},
		{"SELECT id FROM users (NOLOCK) u", true},
		{"SELECT id FROM users (NOLOCK, READPAST)", false},
		{"SELECT id FROM users (NOLOCK,)", false},
		{"SELECT id FROM users (NOSUCH)", false},
		{"SELECT id FROM users ([NOLOCK])", false},
		{"SELECT id FROM users (\"NOLOCK\")", false},
		{"SELECT id FROM users ()", false},
		{"SELECT id FROM users (1)", false},
		{"SELECT id FROM users (id)", false},
		{"SELECT id FROM users (NOLOCK + 1)", false},
	} {
		q, err := Parse(c.sql)
		if err != nil && c.hint {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if err == nil && (q.Table == "users" && q.FromFunc == nil) != c.hint {
			t.Errorf("%s: table %q function %v, a hint is %v", c.sql, q.Table, q.FromFunc != nil, c.hint)
		}
	}
	q, err := Parse("SELECT a.id FROM users a JOIN orders (NOLOCK) o ON a.id = o.user_id")
	if err != nil || len(q.Joins) != 1 || q.Joins[0].Table != "orders" || q.Joins[0].FromFunc != nil || q.Joins[0].Alias != "o" {
		t.Errorf("a join to a table with a hint: %v, %+v", err, q)
	}
	q, err = Parse("SELECT a.id FROM users a JOIN orders (NOLOCK, READPAST) o ON a.id = o.user_id")
	if err != nil || len(q.Joins) != 1 || q.Joins[0].FromFunc == nil {
		t.Errorf("a join to a function: %v, %+v", err, q)
	}
}

// A WITH after a hint in brackets is no hint of its own: it is left to what follows, and only a WITH straight after a table is Msg 336.
func TestAWithAfterAHintInBracketsIsNotMsg336(t *testing.T) {
	for _, sql := range []string{"SELECT id FROM users (NOLOCK) WITH x", "SELECT id FROM users u (NOLOCK) WITH NOLOCK", "SELECT id FROM users (NOLOCK) u WITH x"} {
		if se, ok := parseError(sql).(*sqlError); ok && se.number == 336 {
			t.Errorf("%s is Msg 336", sql)
		}
	}
	for _, sql := range []string{"SELECT id FROM users WITH x", "SELECT id FROM users u WITH x", "SELECT id FROM users AS u WITH NOLOCK", "SELECT a.id FROM users a JOIN orders o WITH NOLOCK ON 1 = 1"} {
		if se, ok := parseError(sql).(*sqlError); !ok || se.number != 336 {
			t.Errorf("%s: %v, want Msg 336", sql, parseError(sql))
		}
	}
	for _, sql := range []string{"SELECT id FROM (SELECT 1 AS id) d WITH NOLOCK", "SELECT id FROM STRING_SPLIT('a', ',') WITH NOLOCK"} {
		if se, ok := parseError(sql).(*sqlError); !ok || se.number != 319 {
			t.Errorf("%s: %v, want Msg 319", sql, parseError(sql))
		}
	}
	if se, ok := parseError("SELECT id FROM users WITH INDEX(0)").(*sqlError); !ok || se.number != 1018 {
		t.Errorf("WITH INDEX(0): %v, want Msg 1018", parseError("SELECT id FROM users WITH INDEX(0)"))
	}
}

func parseError(sql string) error {
	_, err := Parse(sql)
	return err
}

// The table of a write takes a WITH hint in brackets and nothing else: a hint in brackets without WITH, and a WITH with none, are errors there and not the Msg 336 or 319 of a select.
func TestTheTableOfAWriteTakesOnlyAWithHintInBrackets(t *testing.T) {
	for _, sql := range []string{
		"UPDATE users WITH (TABLOCK) SET name = 'z' WHERE id = 99",
		"DELETE FROM users WITH (TABLOCK) WHERE id = 99",
	} {
		if _, _, err := ParseWrite(sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
	for _, sql := range []string{
		"UPDATE users (NOLOCK) SET name = 'z'",
		"DELETE FROM users (TABLOCK)",
		"INSERT INTO users (NOLOCK) (id, name) VALUES (9, 'z')",
		"UPDATE users WITH NOLOCK SET name = 'z'",
		"DELETE FROM users WITH x",
		"INSERT INTO users WITH x (id) VALUES (1)",
	} {
		_, _, err := ParseWrite(sql)
		if err == nil {
			t.Errorf("%s: no error", sql)
			continue
		}
		if se, ok := err.(*sqlError); ok && (se.number == 336 || se.number == 319) {
			t.Errorf("%s: Msg %d", sql, se.number)
		}
	}
}
