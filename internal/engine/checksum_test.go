// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
)

// CHECKSUM and BINARY_CHECKSUM answer what SQL Server 2022 answers (default collation): the hash of each argument by its type, folded four bits to the left and exclusive or.
func TestChecksumIsTheHashOfEachArgumentByItsType(t *testing.T) {
	cases := []struct{ expr, want string }{
		{"CHECKSUM('A')", "142"}, {"BINARY_CHECKSUM('A')", "65"}, {"CHECKSUM('abc')", "34400"}, {"CHECKSUM('ABC')", "34400"},
		{"CHECKSUM('a b')", "35983"}, {"CHECKSUM('abc ')", "34400"}, {"BINARY_CHECKSUM('abc ')", "26435"},
		{"CHECKSUM(1)", "1"}, {"CHECKSUM(1,2)", "18"}, {"CHECKSUM(CAST(1 AS bigint))", "1"}, {"CHECKSUM(CAST(5000000000 AS bigint))", "705032705"},
		{"CHECKSUM(CAST(1.5 AS float))", "1073217536"}, {"CHECKSUM(CAST(1.5 AS real))", "1069547520"}, {"CHECKSUM(CAST(0 AS float))", "0"},
		{"CHECKSUM(CAST(NULL AS int))", "2147483647"}, {"CHECKSUM(CAST('2020-01-02' AS date))", "43830"},
		{"CHECKSUM(CAST('12:34:56' AS time))", "1988434025"}, {"CHECKSUM(CAST('2020-01-02 03:04:05' AS datetime))", "3286122"},
		{"CHECKSUM(CAST('2020-01-02 03:04:05' AS datetime2))", "-1219105873"}, {"CHECKSUM(CAST('2020-01-02 03:04:00' AS smalldatetime))", "-1422524232"},
		{"CHECKSUM(CAST(1 AS bit))", "1"}, {"CHECKSUM(0x0102)", "18"},
		{"CHECKSUM(CAST('00112233-4455-6677-8899-AABBCCDDEEFF' AS uniqueidentifier))", "131074"},
		{"CHECKSUM(CAST(12.5 AS money))", "125000"}, {"CHECKSUM(CAST(12.5 AS smallmoney))", "125000"},
		{"BINARY_CHECKSUM(N'abc')", "26435"}, {"BINARY_CHECKSUM(1, CAST(NULL AS int))", "2147483631"}, {"BINARY_CHECKSUM('Zoe', 'x')", "379176"},
		{"CHECKSUM('é')", "914"}, {"CHECKSUM('Æ')", "6514"}, {"CHECKSUM(CAST(-1 AS smallint))", "65535"}, {"CHECKSUM(CAST(200 AS tinyint))", "200"},
		{"CHECKSUM('', 'a')", "142"}, {"CHECKSUM(CAST(-12.5 AS smallmoney))", "-125000"}, {"CHECKSUM(CAST(-12.5 AS money))", "124999"},
		{"CHECKSUM(0x010200)", "18"}, {"CHECKSUM('a\u00c6')", "38770"}, {"CHECKSUM('\u00c6a')", "104366"}, {"CHECKSUM('\u00df')", "7072"},
		{"CHECKSUM('a\u00dfb')", "613007"}, {"BINARY_CHECKSUM('\u00e9')", "-23"}, {"BINARY_CHECKSUM(N'abc  ')", "26435"},
		{"BINARY_CHECKSUM(N'\u00e9')", "233"}, {"BINARY_CHECKSUM(N'\U0001f600')", "875984"},
		{"CHECKSUM(CAST('2020-01-02 03:04:05 +05:00' AS datetimeoffset))", "-118992115"},
		{"CHECKSUM(CAST('2020-01-02 03:04:05.123' AS datetime))", "3286199"}, {"CHECKSUM(CAST('2020-01-02 03:04:05.127' AS datetime))", "3286196"},
		{"CHECKSUM(CAST('12:34:56.1234567' AS time))", "1989668590"}, {"CHECKSUM(CAST('12:34:56.1234567' AS time(3)))", "1989663961"},
		{"BINARY_CHECKSUM(1, NULL)", "1"}, {"BINARY_CHECKSUM(NULL, 1)", "1"},
	}
	var list []serverCase
	for _, c := range cases {
		list = append(list, serverCase{"SELECT " + c.expr, c.want, nil})
	}
	checkServerCases(t, list)
}

func TestChecksumOfAnUntypedNullIsError8116(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT CHECKSUM(NULL)", "", []string{"8116 Argument data type NULL is invalid for argument 1 of checksum function."}},
		{"SELECT CHECKSUM(1, NULL)", "", []string{"8116 Argument data type NULL is invalid for argument 2 of checksum function."}},
		{"SELECT BINARY_CHECKSUM(NULL)", "", []string{"8184 Error in binarychecksum. There are no comparable columns in the binarychecksum input."}},
	})
}

// The error of an untyped NULL is found before any row is read, and CHECKSUM's carries state 4.
func TestChecksumOfAnUntypedNullIsRaisedBeforeAnyRowWithItsState(t *testing.T) {
	b := inmem.New()
	for _, c := range []struct {
		sql   string
		state uint8
	}{
		{"SELECT CHECKSUM(NULL) FROM (VALUES (1)) v(x) WHERE 1 = 0", 4},
		{"SELECT CHECKSUM(x, NULL) FROM (VALUES (1)) v(x) WHERE 1 = 0", 4},
		{"SELECT BINARY_CHECKSUM(NULL) FROM (VALUES (1)) v(x) WHERE 1 = 0", 1},
	} {
		_, _, err := runAllRows(b, c.sql)
		if err == nil {
			t.Errorf("%s: no error", c.sql)
			continue
		}
		var s interface{ SQLState() uint8 }
		got := uint8(1)
		if errors.As(err, &s) {
			got = s.SQLState()
		}
		if got != c.state {
			t.Errorf("%s: state %d (%v), want %d", c.sql, got, err, c.state)
		}
	}
}
