// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"
	"testing"
)

func TestAKeyedWriteReadsItsWholeWhereAndAPlainOneStillRefusesWhatItCannotRead(t *testing.T) {
	wheres := []string{"a = 1 OR b = 2", "a IN (1, 2)", "n LIKE 'x%'", "a BETWEEN 1 AND 3", "a IS NULL", "a IS NOT NULL", "NOT (a = 1)", "(a = 1 OR a = 2) AND b <> 3"}
	for _, w := range wheres {
		for _, sql := range []string{"UPDATE dbo.t SET c = 1 WHERE " + w, "DELETE FROM dbo.t WHERE " + w} {
			st, ok, err := ParseWriteKeyed(sql)
			if err != nil || !ok {
				t.Errorf("%s: ok=%v err=%v", sql, ok, err)
				continue
			}
			switch {
			case st.Update != nil && (st.Update.Expr == nil || st.Update.Where != nil):
				t.Errorf("%s: Expr %v, Where %v", sql, st.Update.Expr, st.Update.Where)
			case st.Delete != nil && (st.Delete.Expr == nil || st.Delete.Where != nil):
				t.Errorf("%s: Expr %v, Where %v", sql, st.Delete.Expr, st.Delete.Where)
			}
			if _, _, err := ParseWrite(sql); err == nil && !strings.Contains(w, " AND ") && !strings.HasPrefix(w, "a = 1 AND") {
				t.Errorf("%s: a plain backend was given a WHERE it cannot evaluate", sql)
			}
		}
	}
}

func TestAKeyedWriteWithNoWhereHasNoExprAndAPlainOneIsUnchanged(t *testing.T) {
	st, _, err := ParseWriteKeyed("DELETE FROM t")
	if err != nil || st.Delete.Expr != nil {
		t.Errorf("err %v, Expr %v", err, st.Delete.Expr)
	}
	st, _, err = ParseWrite("UPDATE t SET a = 1 WHERE b = 2 AND c > 3")
	if err != nil || len(st.Update.Where) != 2 || st.Update.Expr != nil {
		t.Errorf("err %v, Where %v, Expr %v", err, st.Update.Where, st.Update.Expr)
	}
}

func TestMatchQueryIsTheSelectOfTheKeyUnderTheWhere(t *testing.T) {
	q, err := MatchQuery("UPDATE [db].dbo.[My Table] SET c = 1 WHERE a = 1 OR b = 2", "id")
	if err != nil || q == nil {
		t.Fatalf("q %v err %v", q, err)
	}
	if q.Database != "db" || q.Schema != "dbo" || q.Table != "My Table" || q.Written != "db.dbo.My Table" {
		t.Errorf("table %q.%q.%q written %q", q.Database, q.Schema, q.Table, q.Written)
	}
	if len(q.Select) != 1 || q.Select[0].Column != "id" || q.Where == nil || len(q.Where.Or) != 2 {
		t.Errorf("select %v where %v", q.Select, q.Where)
	}
	d, err := MatchQuery("DELETE FROM t WHERE x IN (SELECT y FROM u)", "id")
	if err != nil || d == nil || d.Where == nil || d.Written != "t" {
		t.Errorf("a delete with a sub-select: %v %v", d, err)
	}
}

func TestMatchQueryIsNothingForAStatementThatIsNotAnUpdateOrDelete(t *testing.T) {
	for _, sql := range []string{"INSERT INTO t (a) VALUES (1)", "SELECT 1", "DROP TABLE t"} {
		if q, err := MatchQuery(sql, "id"); q != nil || err != nil {
			t.Errorf("%s: %v %v", sql, q, err)
		}
	}
}

func TestMatchQueryReportsAWhereThatDoesNotParse(t *testing.T) {
	if _, err := MatchQuery("DELETE FROM t WHERE a = ", "id"); err == nil {
		t.Error("a WHERE that stops short parsed")
	}
}

func TestAnInsertReadsTheColumnsOfItsOutputClause(t *testing.T) {
	cases := map[string][]string{
		"INSERT INTO t (a) OUTPUT inserted.id VALUES (1)":                 {"id"},
		"INSERT INTO t (a) OUTPUT inserted.id, inserted.[a b] VALUES (1)": {"id", "a b"},
		"INSERT INTO t (a) OUTPUT [inserted].[id] VALUES (1)":             {"id"},
		"INSERT INTO t OUTPUT INSERTED.* VALUES (1)":                      {"*"},
		"INSERT INTO t (a) VALUES (1)":                                    nil,
	}
	for sql, want := range cases {
		st, _, err := ParseWrite(sql)
		if err != nil {
			t.Errorf("%s: %v", sql, err)
			continue
		}
		if strings.Join(st.Insert.Output, "|") != strings.Join(want, "|") {
			t.Errorf("%s: %v, want %v", sql, st.Insert.Output, want)
		}
	}
	for _, sql := range []string{"INSERT INTO t (a) OUTPUT VALUES (1)", "INSERT INTO t (a) OUTPUT inserted VALUES (1)", "INSERT INTO t (a) OUTPUT deleted.id VALUES (1)", "INSERT INTO t (a) OUTPUT inserted.id, VALUES (1)", "INSERT INTO t (a) OUTPUT inserted.id INTO x VALUES (1)"} {
		if _, _, err := ParseWrite(sql); err == nil {
			t.Errorf("%s parsed", sql)
		}
	}
}
