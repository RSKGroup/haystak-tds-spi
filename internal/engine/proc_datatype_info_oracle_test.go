// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
)

// sp_datatype_info and sp_datatype_info_100 answer the rows SQL Server 2022 answers, in its order: 37 rows a driver reads one way below ODBC version 3 (the default) and another way from 3 on, and the _100 procedure has its own list of the date and time types; @data_type narrows to the types with that ODBC code, 0 (the default) is all of them and NULL is none.
func TestDatatypeInfoIsSqlServers(t *testing.T) {
	raw, err := os.ReadFile("testdata/datatype_info_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	b := unitsBackend(t)
	n := 0
	for _, block := range strings.Split(string(raw), "<<<\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		head, want, _ := strings.Cut(strings.TrimPrefix(block, ">>> "), "\n")
		n++
		if got := nullabilityText(b, head); got != strings.TrimRight(want, "\n") {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", head, got, want)
		}
	}
	if n < 146 {
		t.Fatalf("read %d calls of SQL Server's answers, want at least 146", n)
	}
}

// The columns of both procedures are the types SQL Server declares, DATA_TYPE and SQL_DATA_TYPE allowing NULL in sp_datatype_info only.
func TestDatatypeInfoColumnsAreSqlServers(t *testing.T) {
	const tail = "TYPE_NAME nvarchar(128) null|PRECISION int null|LITERAL_PREFIX varchar(32) null|LITERAL_SUFFIX varchar(32) null|CREATE_PARAMS varchar(32) null|NULLABLE smallint null|CASE_SENSITIVE smallint null|SEARCHABLE smallint not null|UNSIGNED_ATTRIBUTE smallint null|MONEY smallint not null|AUTO_INCREMENT smallint null|LOCAL_TYPE_NAME nvarchar(128) null|MINIMUM_SCALE smallint null|MAXIMUM_SCALE smallint null|SQL_DATETIME_SUB smallint null|NUM_PREC_RADIX int null|INTERVAL_PRECISION smallint null|USERTYPE smallint null"
	want := map[string]string{
		"sp_datatype_info":     "DATA_TYPE smallint null|SQL_DATA_TYPE smallint null|" + tail,
		"sp_datatype_info_100": "DATA_TYPE smallint not null|SQL_DATA_TYPE smallint not null|" + tail,
	}
	s := engine.NewSession(unitsBackend(t), "testdb")
	for proc, w := range want {
		got := shapes(t, s, "EXEC "+proc+" 0, @ODBCVer = 3")
		if len(got) != 1 {
			t.Fatalf("%s: %d result sets", proc, len(got))
		}
		have := map[string]string{}
		for _, c := range got[0].cols {
			null := "not null"
			if c.Type.Nullable {
				null = "null"
			}
			size := ""
			if c.Type.MaxLen > 0 {
				size = "(" + strconv.Itoa(c.Type.MaxLen) + ")"
			}
			have[c.Name] = c.Name + " " + systypes.Name(c.Type) + size + " " + null
		}
		if len(got[0].cols) != 20 {
			t.Errorf("%s: %d columns, want 20", proc, len(got[0].cols))
		}
		for _, cell := range strings.Split(w, "|") {
			name, _, _ := strings.Cut(cell, " ")
			if have[name] != cell {
				t.Errorf("%s: column %q, want %q", proc, have[name], cell)
			}
		}
	}
}

// What SQL Server refuses in a call of the two procedures: a value that is no int or no tinyint, a value past the range of its type, a parameter named twice, one the procedure has not, and too many arguments.
func TestDatatypeInfoRefusesWhatSQLServerRefuses(t *testing.T) {
	var cases []discoveryCase
	for _, proc := range []string{"sp_datatype_info", "sp_datatype_info_100"} {
		for _, c := range []struct{ args, err string }{
			{"'abc'", "8114 Error converting data type varchar to int."},
			{"'4x'", "8114 Error converting data type varchar to int."},
			{"2147483648", "8114 Error converting data type numeric to int."},
			{"-2147483649", "8114 Error converting data type numeric to int."},
			{"4000000000", "8114 Error converting data type numeric to int."},
			{"1e20", "8114 Error converting data type float to int."},
			{"0, @ODBCVer = 'x'", "8114 Error converting data type varchar to tinyint."},
			{"4, @ODBCVer = 'abc'", "8114 Error converting data type varchar to tinyint."},
			{"0, @ODBCVer = 256", "8114 Error converting data type int to tinyint."},
			{"0, @ODBCVer = -1", "8114 Error converting data type int to tinyint."},
			{"4, 99999999999", "8114 Error converting data type numeric to tinyint."},
			{"4, 3, 5", "8144 Procedure or function " + proc + " has too many arguments specified."},
			{"@foo = 1", "8145 @foo is not a parameter for procedure " + proc + "."},
			{"4, @data_type = 4", "8143 Parameter '@data_type' was supplied multiple times."},
		} {
			cases = append(cases, discoveryCase{"EXEC " + proc + " " + c.args, "", c.err})
		}
	}
	runOdbcCases(t, cases)
}
