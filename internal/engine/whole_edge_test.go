// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	overflowInt    = "Arithmetic overflow error converting expression to data type int."
	overflowBigint = "Arithmetic overflow error converting expression to data type bigint."
)

// Each error is SQL Server 2022's for the same statement: the ABS of the minimum of an int or a bigint, and the minus of one, do not fit their type.
var wholeEdgeErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT ABS(CAST(-2147483648 AS int))", 8115, overflowInt},
	{"SELECT ABS(-2147483648)", 8115, overflowInt},
	{"SELECT ABS(CAST(-9223372036854775808 AS bigint))", 8115, overflowBigint},
	{"SELECT ABS(x) AS a FROM (VALUES (CAST(-2147483648 AS int))) v(x)", 8115, overflowInt},
	{"SELECT ABS(x) AS a FROM (VALUES (CAST(-9223372036854775807 AS bigint) - 1)) v(x)", 8115, overflowBigint},
	{"SELECT ABS(x) AS a FROM (VALUES (CAST(5 AS int)), (CAST(-2147483648 AS int))) v(x)", 8115, overflowInt},
	{"SELECT -ABS(CAST(-2147483648 AS int))", 8115, overflowInt},
	{"SELECT ABS(CAST(-2147483648 AS int)) + 0", 8115, overflowInt},
	{"SELECT ABS(x) + 1 AS a FROM (VALUES (CAST(-2147483648 AS int))) v(x)", 8115, overflowInt},
	{"SELECT ABS(ABS(CAST(-2147483648 AS int)))", 8115, overflowInt},
	{"SELECT x FROM (VALUES (CAST(-2147483648 AS int)), (CAST(5 AS int))) v(x) WHERE ABS(x) > 10", 8115, overflowInt},
	{"SELECT COUNT(*) AS a FROM (VALUES (CAST(-2147483648 AS int)), (CAST(5 AS int))) v(x) WHERE ABS(x) > 10", 8115, overflowInt},
	{"SELECT x FROM (VALUES (CAST(-2147483648 AS int)), (CAST(5 AS int))) v(x) ORDER BY ABS(x)", 8115, overflowInt},
	{"SELECT SUM(ABS(x)) AS a FROM (VALUES (CAST(-2147483648 AS int)), (CAST(5 AS int))) v(x)", 8115, overflowInt},
	{"SELECT -CAST(-2147483648 AS int)", 8115, overflowInt},
	{"SELECT -CAST(-9223372036854775808 AS bigint)", 8115, overflowBigint},
	{"SELECT -(CAST(-2147483648 AS int))", 8115, overflowInt},
	{"SELECT -x AS a FROM (VALUES (CAST(-2147483648 AS int))) v(x)", 8115, overflowInt},
	{"SELECT -x AS a FROM (VALUES (CAST(-9223372036854775807 AS bigint) - 1)) v(x)", 8115, overflowBigint},
	{"SELECT -(CAST(-9223372036854775807 AS bigint) - 1)", 8115, overflowBigint},
	{"SELECT -x AS a FROM (VALUES (CAST(5 AS int)), (CAST(-2147483648 AS int))) v(x)", 8115, overflowInt},
}

func TestTheMinimumOfAnIntOrABigintStopsAbsAndUnaryMinusAsSQLServerStopsThem(t *testing.T) {
	for _, c := range wholeEdgeErrors {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

// Each answer is SQL Server 2022's: the ABS of a whole number that fits, a NULL, and the numbers written out with a minus.
var wholeEdgeValues = []struct{ sql, want string }{
	{"SELECT ABS(x) AS a FROM (VALUES (CAST(5 AS int)), (CAST(NULL AS int))) v(x)", "5 ; NULL"},
	{"SELECT CASE WHEN 1 = 2 THEN ABS(CAST(-2147483648 AS int)) ELSE 7 END", "7"},
	{"SELECT ABS(CAST(-2147483647 AS int))", "2147483647"},
	{"SELECT ABS(CAST(2147483647 AS int))", "2147483647"},
	{"SELECT ABS(CAST(-9223372036854775807 AS bigint))", "9223372036854775807"},
	{"SELECT ABS(CAST(-32768 AS smallint))", "32768"},
	{"SELECT ABS(CAST(NULL AS int))", "NULL"},
	{"SELECT ABS(CAST(NULL AS bigint))", "NULL"},
	{"SELECT ABS(-5000000000)", "5000000000"},
	{"SELECT ABS(-9223372036854775808)", "9223372036854775808"},
	{"SELECT ABS(0)", "0"},
	{"SELECT ABS(-0)", "0"},
	{"SELECT -CAST(-2147483647 AS int)", "2147483647"},
	{"SELECT -x AS a FROM (VALUES (CAST(-2147483647 AS int)), (CAST(NULL AS int))) v(x)", "2147483647 ; NULL"},
	{"SELECT x FROM (VALUES (CAST(-2147483648 AS int)), (CAST(5 AS int))) v(x) WHERE x < 0", "-2147483648"},
	{"SELECT 0 - 5000000000", "-5000000000"},
	{"SELECT 0 - 2147483648", "-2147483648"},
	{"SELECT 0 - 2147483647", "-2147483647"},
	{"SELECT 0 - 9223372036854775807", "-9223372036854775807"},
	{"SELECT 0 - -5000000000", "5000000000"},
	{"SELECT 0 - 12", "-12"},
	{"SELECT 0 - 5000000000 - 1", "-5000000001"},
	{"SELECT (0 - 5000000000) * 2", "-10000000000"},
	{"SELECT (0 - 5000000000) / 3", "-1666666666.666666"},
	{"SELECT -(0 - 5000000000)", "5000000000"},
	{"SELECT ABS(0 - 5000000000)", "5000000000"},
	{"SELECT 0 - 5000000000.5", "-5000000000.5"},
	{"SELECT -5000000000", "-5000000000"},
	{"SELECT -(5000000000)", "-5000000000"},
	{"SELECT -(-5000000000)", "5000000000"},
	{"SELECT -2147483648", "-2147483648"},
	{"SELECT -2147483649", "-2147483649"},
	{"SELECT -(2147483648)", "-2147483648"},
	{"SELECT -5", "-5"},
	{"SELECT -(5)", "-5"},
	{"SELECT - -5", "5"},
	{"SELECT 0 - 0", "0"},
	{"SELECT 5 - 5000000000", "-4999999995"},
	{"SELECT 0 - 0x10", "-16"},
	{"SELECT x + (0 - 5000000000) AS a FROM (VALUES (CAST(1 AS int))) v(x)", "-4999999999"},
	{"SELECT x - 5000000000 AS a FROM (VALUES (CAST(1 AS int))) v(x)", "-4999999999"},
	{"SELECT 0 - x AS a FROM (VALUES (CAST(5000000000 AS bigint))) v(x)", "-5000000000"},
}

func TestAbsAndTheMinusOfWholeNumbersAnswerAsSQLServerDoes(t *testing.T) {
	for _, c := range wholeEdgeValues {
		if got := rowText(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}

// The type of each is SQL Server 2022's (sys.dm_exec_describe_first_result_set): a minus written out is a subtraction, so 0 - n counts the digits of n plus one.
func TestAMinusWrittenOutHasTheTypeSQLServerGivesIt(t *testing.T) {
	cases := []struct {
		sql         string
		kind        types.Kind
		prec, scale int
	}{
		{"SELECT 0 - 5000000000", types.Decimal, 11, 0},
		{"SELECT 0 - 2147483648", types.Decimal, 11, 0},
		{"SELECT 0 - 2147483647", types.Int32, 0, 0},
		{"SELECT 0 - 9223372036854775807", types.Decimal, 20, 0},
		{"SELECT 0 - -5000000000", types.Decimal, 11, 0},
		{"SELECT 0 - 12", types.Int32, 0, 0},
		{"SELECT 0 - 5000000000 - 1", types.Decimal, 12, 0},
		{"SELECT (0 - 5000000000) * 2", types.Decimal, 13, 0},
		{"SELECT (0 - 5000000000) / 3", types.Decimal, 17, 6},
		{"SELECT ABS(0 - 5000000000)", types.Decimal, 11, 0},
		{"SELECT 0 - 5000000000.5", types.Decimal, 12, 1},
		{"SELECT 5 - 5000000000", types.Decimal, 11, 0},
		{"SELECT x + (0 - 5000000000) AS a FROM (VALUES (CAST(1 AS int))) v(x)", types.Decimal, 12, 0},
		{"SELECT -5000000000", types.Decimal, 10, 0},
		{"SELECT -(5000000000)", types.Decimal, 10, 0},
		{"SELECT -(-5000000000)", types.Decimal, 10, 0},
		{"SELECT -2147483648", types.Int32, 0, 0},
		{"SELECT -2147483649", types.Decimal, 10, 0},
		{"SELECT -(2147483648)", types.Int32, 0, 0},
		{"SELECT -5", types.Int32, 0, 0},
		{"SELECT -(5)", types.Int32, 0, 0},
		{"SELECT - -5", types.Int32, 0, 0},
		{"SELECT 0 - 0", types.Int32, 0, 0},
		{"SELECT 0 - 0x10", types.Int32, 0, 0},
		{"SELECT 0 - x AS a FROM (VALUES (CAST(5000000000 AS bigint))) v(x)", types.Int64, 0, 0},
		{"SELECT ABS(CAST(-9223372036854775807 AS bigint))", types.Int64, 0, 0},
		{"SELECT ABS(CAST(-32768 AS smallint))", types.Int32, 0, 0},
		{"SELECT ABS(CAST(5 AS tinyint))", types.Int32, 0, 0},
		{"SELECT ABS(-5000000000)", types.Decimal, 10, 0},
		{"SELECT ABS(-9223372036854775808)", types.Decimal, 19, 0},
	}
	for _, c := range cases {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		got := rs.Columns()[0].Type
		collect(t, rs)
		if got.Kind != c.kind || (c.kind == types.Decimal && (got.Precision != c.prec || got.Scale != c.scale)) {
			t.Errorf("%s: kind %v (%d,%d), want kind %v (%d,%d)", c.sql, got.Kind, got.Precision, got.Scale, c.kind, c.prec, c.scale)
		}
	}
}

func TestTheAbsOfAMinimumStopsTheSameFromManyGoroutines(t *testing.T) {
	const sql = "SELECT ABS(x) AS a FROM (VALUES (CAST(5 AS int)), (CAST(-2147483648 AS int))) v(x)"
	var wg sync.WaitGroup
	errs := make(chan string, 8*50)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_, err := runToError(sql)
				var num interface{ SQLNumber() int }
				if err == nil || !errors.As(err, &num) || num.SQLNumber() != 8115 || !strings.Contains(err.Error(), "data type int.") {
					errs <- fmt.Sprint(err)
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("error %s, want Msg 8115 int", e)
	}
}
