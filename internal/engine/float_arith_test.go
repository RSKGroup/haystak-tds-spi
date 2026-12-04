// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"testing"
)

// Each statement stops, or answers, as SQL Server 2022 does for the same text: a float or a real beside any other type under % is an error from the types, a result past a double is 8115, a float divided by zero is 8134 and a function with no real result is 3623.
func TestAFloatStopsWhereSQLServerStopsIt(t *testing.T) {
	cases := []struct {
		sql    string
		number int
		text   string
	}{
		{"SELECT 1e3 % 7", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT 7 % 1e3", 402, "The data types int and float are incompatible in the modulo operator."},
		{"SELECT 1e3 % 7e0", 8117, "Operand data type float is invalid for modulo operator."},
		{"SELECT CAST(5 AS real) % 2", 402, "The data types real and int are incompatible in the modulo operator."},
		{"SELECT 5 % CAST(2 AS real)", 402, "The data types int and real are incompatible in the modulo operator."},
		{"SELECT CAST(5 AS float) % CAST(2 AS float)", 8117, "Operand data type float is invalid for modulo operator."},
		{"SELECT CAST(5 AS real) % CAST(2 AS real)", 8117, "Operand data type real is invalid for modulo operator."},
		{"SELECT CAST(5 AS real) % CAST(2 AS float)", 8117, "Operand data type real is invalid for modulo operator."},
		{"SELECT CAST(5 AS float) % CAST(2 AS real)", 8117, "Operand data type float is invalid for modulo operator."},
		{"SELECT 1e3 % CAST(7 AS decimal(5,0))", 402, "The data types float and decimal are incompatible in the modulo operator."},
		{"SELECT 1e3 % CAST(7 AS bigint)", 402, "The data types float and bigint are incompatible in the modulo operator."},
		{"SELECT 1e3 % CAST(7 AS smallint)", 402, "The data types float and smallint are incompatible in the modulo operator."},
		{"SELECT 1e3 % CAST(7 AS tinyint)", 402, "The data types float and tinyint are incompatible in the modulo operator."},
		{"SELECT 1e3 % CAST(7 AS money)", 402, "The data types float and money are incompatible in the modulo operator."},
		{"SELECT 1e3 % CAST(7 AS numeric(5,0))", 402, "The data types float and numeric are incompatible in the modulo operator."},
		{"SELECT 1e3 % 7.5", 402, "The data types float and numeric are incompatible in the modulo operator."},
		{"SELECT 1e3 % 0", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT 1e3 % NULL", 402, "The data types float and NULL are incompatible in the modulo operator."},
		{"SELECT NULL % 1e3", 402, "The data types NULL and float are incompatible in the modulo operator."},
		{"SELECT 1e3 % CAST(NULL AS int)", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT CAST(NULL AS float) % 7", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT 1e3 % CAST(1 AS bit)", 402, "The data types float and bit are incompatible in the modulo operator."},
		{"SELECT CAST(1 AS bit) % 1e3", 402, "The data types bit and float are incompatible in the modulo operator."},
		{"SELECT 1e3 % '7'", 402, "The data types float and varchar are incompatible in the modulo operator."},
		{"SELECT -1e3 % 7", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT 1e3 + 1e3 % 7", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT ROUND(1e3, 0) % 7", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT SQRT(4) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT FLOOR(1e3) % 7", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT ABS(1e3) % 7", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT SIGN(1e3) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT 5e0 % 2.5", 402, "The data types float and numeric are incompatible in the modulo operator."},
		{"SELECT 2.5 % 5e0", 402, "The data types numeric and float are incompatible in the modulo operator."},
		{"SELECT 1e308 * 10", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT 1e308 + 1e308", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT -1e308 - 1e308", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT 1e308 / 0.1", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT 1e308 * 1e308", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT -1e308 * 10", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT CAST(3.4e38 AS real) * 10", 8115, "Arithmetic overflow error converting expression to data type real."},
		{"SELECT CAST(3e38 AS real) * 10", 8115, "Arithmetic overflow error converting expression to data type real."},
		{"SELECT 1e308 * 10.0", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT 1e308 * CAST(10 AS bigint)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT EXP(1000)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT EXP(710)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT POWER(1e308, 2)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT POWER(10e0, 400)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT 1e3 / 0", 8134, "Divide by zero error encountered."},
		{"SELECT 1e3 / 0e0", 8134, "Divide by zero error encountered."},
		{"SELECT 1e3 / 0.0", 8134, "Divide by zero error encountered."},
		{"SELECT 0e0 / 0", 8134, "Divide by zero error encountered."},
		{"SELECT 1e3 / CAST(0 AS int)", 8134, "Divide by zero error encountered."},
		{"SELECT SQRT(-1)", 3623, "An invalid floating point operation occurred."},
		{"SELECT SQRT(-4)", 3623, "An invalid floating point operation occurred."},
		{"SELECT LOG(0)", 3623, "An invalid floating point operation occurred."},
		{"SELECT LOG(-1)", 3623, "An invalid floating point operation occurred."},
		{"SELECT LOG10(0)", 3623, "An invalid floating point operation occurred."},
		{"SELECT ACOS(2)", 3623, "An invalid floating point operation occurred."},
		{"SELECT ASIN(2)", 3623, "An invalid floating point operation occurred."},
		{"SELECT COT(0)", 3623, "An invalid floating point operation occurred."},
		{"SELECT POWER(0e0, -1)", 8134, "Divide by zero error encountered."},
		{"SELECT POWER(0, -1)", 8134, "Divide by zero error encountered."},
		{"SELECT POWER(-1e0, 0.5)", 3623, "An invalid floating point operation occurred."},
		{"SELECT SQUARE(1e200)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT 1e308 * 10 * 0", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT CAST(1e308 AS float) + CAST(1e308 AS float)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT ABS(-1e308) * 2", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT CEILING(1.5e0) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT SIN(1) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT COS(1) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT TAN(1) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT LOG10(10) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT ASIN(1) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT ATAN(1) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT ATN2(1, 1) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT COT(1) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT PI() % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT SQUARE(2) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT LOG(2) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT EXP(1) % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT RAND() % 2", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT 1e3 / 4 % 7", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT CAST(2e38 AS real) * 1 * 10", 8115, "Arithmetic overflow error converting expression to data type real."},
		{"SELECT CAST(1e38 AS real) * 1e308", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT CAST(2e38 AS real) * CAST(10 AS real)", 8115, "Arithmetic overflow error converting expression to data type real."},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

func TestAFloatThatFitsIsAnsweredAsBefore(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT 1e308 * NULL", "NULL"},
		{"SELECT 1.5e0 * 2", "3"},
		{"SELECT 1e3 / 4", "250"},
		{"SELECT 1e3 / 3", "333.3333333333333"},
		{"SELECT 7 / 2e0", "3.5"},
		{"SELECT 1e0 + 1", "2"},
	}
	for _, c := range cases {
		if got := rowText(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %q, want %q", c.sql, got, c.want)
		}
	}
}

func TestAFloatSumOrAverageStopsPastADouble(t *testing.T) {
	for _, sql := range []string{
		"SELECT SUM(x) FROM (VALUES (1e308), (1e308)) v(x)",
		"SELECT AVG(x) FROM (VALUES (1e308), (1e308)) v(x)",
		"SELECT g, SUM(x) FROM (VALUES (1, 1e308), (1, 1e308)) v(g, x) GROUP BY g",
	} {
		_, err := runToError(sql)
		var num interface{ SQLNumber() int }
		want := "Arithmetic overflow error converting expression to data type float."
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 8115 || err.Error() != want {
			t.Errorf("%s: error %v, want Msg 8115 %s", sql, err, want)
		}
	}
	if got := rowText(qry(t, "SELECT SUM(x) / 1e307 FROM (VALUES (1e307), (1e307)) v(x)")); got != "2" {
		t.Errorf("a float sum that fits = %q, want 2", got)
	}
}

func TestAFloatColumnIsATypeErrorUnderModuloAndStopsPastADouble(t *testing.T) {
	cases := []struct {
		sql    string
		number int
		text   string
	}{
		{"SELECT x % 7 FROM (VALUES (CAST(5 AS float))) v(x)", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT 7 % x FROM (VALUES (CAST(5 AS float))) v(x)", 402, "The data types int and float are incompatible in the modulo operator."},
		{"SELECT x % x FROM (VALUES (CAST(5 AS float))) v(x)", 8117, "Operand data type float is invalid for modulo operator."},
		{"SELECT x * 1e308 FROM (VALUES (CAST(10 AS float))) v(x)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT x / 0 FROM (VALUES (CAST(10 AS float))) v(x)", 8134, "Divide by zero error encountered."},
		{"SELECT x % 7 FROM (VALUES (CAST(NULL AS float))) v(x)", 402, "The data types float and int are incompatible in the modulo operator."},
		{"SELECT x % 7 FROM (VALUES (CAST(5 AS float))) v(x) WHERE 1 = 0", 402, "The data types float and int are incompatible in the modulo operator."},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

func TestAWholeOrDecimalModuloIsNotAFloatClash(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT 7 % 3", "1"},
		{"SELECT CAST(7 AS bigint) % 3", "1"},
		{"SELECT x % 3 FROM (VALUES (CAST(7 AS int))) v(x)", "1"},
		{"SELECT CAST(7.5 AS decimal(5,1)) % 2", "1.5"},
	}
	for _, c := range cases {
		if got := rowText(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %q, want %q", c.sql, got, c.want)
		}
	}
}
