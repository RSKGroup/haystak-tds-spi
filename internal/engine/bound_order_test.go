// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"testing"
)

// An ORDER BY term that holds a variable or a column of an enclosing query is not a constant, as SQL Server reads it: the statement is sorted by the expression, and Msg 408 is for a term of the statement's own constants; every answer and error below is SQL Server 2022's for the same statement.

const sevenTens = "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10 ; 6|10 ; 7|10"
const sevenFifteens = "1|15 ; 2|15 ; 3|15 ; 4|15 ; 5|15 ; 6|15 ; 7|15"
const sevenX = "1|10 ; 2|20 ; 3|20 ; 4|40 ; 5|5 ; 6|NULL ; 7|15"
const sevenIDs = "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"

var boundOrderAnswers = []struct{ sql, want string }{
	{"SELECT W.id, (SELECT TOP 1 T.x FROM T ORDER BY W.id) AS s FROM W", sevenTens},
	{"SELECT W.id, (SELECT TOP 1 T.x FROM T ORDER BY W.id + 1) AS s FROM W", sevenTens},
	{"SELECT W.id, (SELECT TOP 1 T.x FROM T ORDER BY T.id DESC, W.id) AS s FROM W", sevenFifteens},
	{"SELECT W.id, (SELECT TOP 1 T.x FROM T ORDER BY W.id, T.id DESC) AS s FROM W", sevenFifteens},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY W.id) AS s FROM W", sevenX},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY W.id + 1) AS s FROM W", sevenX},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY -W.id) AS s FROM W", sevenX},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY (SELECT W.id)) AS s FROM W", sevenX},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY W.id, 1) AS s FROM W", sevenX},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY CAST(W.id AS int)) AS s FROM W", sevenX},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY ABS(W.id)) AS s FROM W", sevenX},
	{"SELECT W.id, a.x FROM W CROSS APPLY (SELECT TOP 1 T.x FROM T ORDER BY W.id) a", sevenTens},
	{"SELECT W.id, a.x FROM W CROSS APPLY (SELECT TOP 1 T.x FROM T ORDER BY W.id + 1) a", sevenTens},
	{"SELECT W.id FROM W WHERE W.x = (SELECT TOP 1 T.x FROM T ORDER BY W.id)", "1"},
	{"SELECT W.id FROM W WHERE W.x = (SELECT TOP 1 T.x FROM T ORDER BY W.id + 1)", "1"},
	{"SELECT W.id FROM W WHERE W.id IN (SELECT TOP 2 T.id FROM T ORDER BY W.id)", "1 ; 2"},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY @v + 1", sevenIDs},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY @v + 1 DESC", sevenIDs},
	{"DECLARE @v int = 0; SELECT id FROM W ORDER BY -@v", sevenIDs},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY -@v", sevenIDs},
	{"DECLARE @v int = 2; SELECT id FROM W ORDER BY -@v", sevenIDs},
	{"DECLARE @v int = 1; SELECT id, g FROM W ORDER BY @v * 2, id DESC", "7|b ; 6|b ; 5|b ; 4|a ; 3|a ; 2|a ; 1|a"},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY ABS(@v)", sevenIDs},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY @v + id DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"DECLARE @v varchar(3) = 'a'; SELECT id FROM W ORDER BY @v + 'b'", sevenIDs},
	{"DECLARE @v int = 1; DECLARE @w int = 2; SELECT id FROM W ORDER BY @v + @w", sevenIDs},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY 1 + @v", sevenIDs},
	{"DECLARE @v int = 1; SELECT TOP 2 id FROM W ORDER BY @v + 1", "1 ; 2"},
	{"DECLARE @v int = 3; SELECT (SELECT TOP 1 T.x FROM T ORDER BY @v + T.id DESC) AS s", "15"},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY id, @v + 1 DESC", sevenIDs},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY CASE WHEN id > 3 THEN @v ELSE 0 END, id", sevenIDs},
	{"DECLARE @v int = 5; SELECT id FROM W ORDER BY (@v + id) % 3, id", "1 ; 4 ; 7 ; 2 ; 5 ; 3 ; 6"},
	{"DECLARE @v int = 1; IF 1 = 1 SELECT id FROM W ORDER BY @v + 1", sevenIDs},
	{"DECLARE @v int = 1; IF 1 = 1 SELECT id FROM W ORDER BY -@v", sevenIDs},
	{"DECLARE @v int = 1; SELECT id FROM W WHERE id > @v ORDER BY id", "2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"DECLARE @n int = 2; SELECT id FROM W ORDER BY id OFFSET @n ROWS FETCH NEXT @n ROWS ONLY", "3 ; 4"},
	{"DECLARE @n int = 2; SELECT TOP (@n) id FROM W ORDER BY id", "1 ; 2"},
	{"DECLARE @n int = 2; SELECT id FROM W ORDER BY id + @n DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY (SELECT TOP 1 T.x FROM T ORDER BY T.x + @v), @v + 1", sevenIDs},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY (SELECT TOP 1 T.x FROM T WHERE T.id = W.id ORDER BY T.x + @v), @v + 1, id", "6 ; 5 ; 1 ; 7 ; 2 ; 3 ; 4"},
	{"DECLARE @v int = 0; SELECT id FROM W ORDER BY (SELECT TOP 1 T.x FROM T WHERE T.id = W.id ORDER BY T.x + @v), -@v, id", "6 ; 5 ; 1 ; 7 ; 2 ; 3 ; 4"},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY id, (SELECT TOP 1 T.x FROM T ORDER BY T.x + @v), @v + 1", sevenIDs},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY (SELECT TOP 1 T.x FROM T ORDER BY T.x + @v), (SELECT TOP 1 T.x FROM T ORDER BY T.x - @v), @v + 1", sevenIDs},
	{"DECLARE @v int = 1; IF 1 = 1 SELECT id FROM W ORDER BY (SELECT TOP 1 T.x FROM T ORDER BY T.x + @v), @v + 1", sevenIDs},
}

var boundOrderErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY 1 + 1) AS s FROM W", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY 1 + 1, W.id) AS s FROM W", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT W.id, (SELECT TOP 1 W.x ORDER BY W.id + 1, 1 + 1) AS s FROM W", 408, "A constant expression was encountered in the ORDER BY list, position 2."},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY @v + 1, 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 2."},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY 1 + 1, @v + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"DECLARE @v int = 1; IF 1 = 1 SELECT id FROM W ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"DECLARE @v int = 1; SELECT id FROM W ORDER BY (SELECT TOP 1 T.x FROM T ORDER BY T.x + @v), 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 2."},
}

func TestAnOrderByOfAVariableOrAnOuterColumnIsSortedNotRefusedAsAConstant(t *testing.T) {
	for _, c := range boundOrderAnswers {
		rows, err := runToError(subSelectSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAnOrderByOfConstantsIsStillRefusedBesideAVariableOrAnOuterColumn(t *testing.T) {
	for _, c := range boundOrderErrors {
		_, err := runToError(subSelectSQL(c.sql))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}
