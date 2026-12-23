// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

// named100 is the calls of a procedure's oracle list made to its _100 form: the same rows, the _100 name in the call and in the errors that name it.
func named100(proc string, cases []discoveryCase, skip func(sql string) bool) []discoveryCase {
	var out []discoveryCase
	for _, c := range cases {
		if skip != nil && skip(c.sql) {
			continue
		}
		out = append(out, discoveryCase{strings.ReplaceAll(c.sql, proc, proc+"_100"), c.rows, strings.ReplaceAll(c.err, proc, proc+"_100")})
	}
	return out
}

// sp_statistics_100 answers what sp_statistics answers (the same rows and the same errors, the errors naming sp_statistics_100), as SQL Server 2022 does: every call of the oracle list of sp_statistics gives the same answer under the _100 name.
func TestSpStatistics100IsSqlServers(t *testing.T) {
	cases := named100("sp_statistics", statisticsCases, nil)
	if len(cases) < 50 {
		t.Fatalf("%d calls, want the whole list of sp_statistics", len(cases))
	}
	runOdbcCases(t, cases)
}

// sp_special_columns_100 answers what sp_special_columns answers but for the date and time types, which it gives as the ODBC date and time structs (date 9 or 91, time -154, datetime2 11 or 93, datetimeoffset -155, with the length of the struct and the fraction digits as the scale), as SQL Server 2022 does; the calls that name no such column are the base list under the _100 name, and the ones that do are the answers of SQL Server 2022 to the _100 call.
func TestSpSpecialColumns100IsSqlServers(t *testing.T) {
	cases := named100("sp_special_columns", specialColumnsCases, func(sql string) bool {
		return strings.Contains(sql, "N'tsk") && !strings.Contains(sql, "N'V'")
	})
	if len(cases) < 40 {
		t.Fatalf("%d calls, want the list of sp_special_columns but the date and time ones", len(cases))
	}
	cases = append(cases, []discoveryCase{
		{`EXEC sp_special_columns_100 @table_name = N'tsk'`, "1|c_int|4|int|10|4|0|1 ; 1|c_big|-5|bigint|19|8|0|1 ; 1|c_small|5|smallint|5|2|0|1 ; 1|c_tiny|-6|tinyint|3|1|0|1 ; 1|c_bit|-7|bit|1|1|NULL|1 ; 1|c_real|7|real|7|4|NULL|1 ; 1|c_f53|6|float|15|8|NULL|1 ; 1|c_mon|3|money|19|21|4|1 ; 1|c_smon|3|smallmoney|10|12|4|1 ; 1|c_sdt|11|smalldatetime|16|16|0|1 ; 1|c_dt|11|datetime|23|16|3|1 ; 1|c_date|9|date|10|6|0|1 ; 1|c_time|-154|time|14|12|5|1 ; 1|c_dt2|11|datetime2|21|16|1|1 ; 1|c_dtoff|-155|datetimeoffset|29|20|2|1 ; 1|c_dec|3|decimal|10|12|3|1 ; 1|c_num|2|numeric|5|7|0|1 ; 1|c_uid|-11|uniqueidentifier|36|16|NULL|1 ; 1|c_char|1|char|5|5|NULL|1 ; 1|c_nchar|-8|nchar|7|14|NULL|1 ; 1|c_vc|12|varchar|5|5|NULL|1 ; 1|c_nvc|-9|nvarchar|9|18|NULL|1 ; 1|c_bin|-2|binary|4|4|NULL|1 ; 1|c_vbin|-3|varbinary|9|9|NULL|1 ; 1|c_sn|-9|sysname|128|256|NULL|1", ""},
		{`EXEC sp_special_columns_100 @table_name = N'tsk', @ODBCVer = 3`, "1|c_int|4|int|10|4|0|1 ; 1|c_big|-5|bigint|19|8|0|1 ; 1|c_small|5|smallint|5|2|0|1 ; 1|c_tiny|-6|tinyint|3|1|0|1 ; 1|c_bit|-7|bit|1|1|NULL|1 ; 1|c_real|7|real|24|4|NULL|1 ; 1|c_f53|6|float|53|8|NULL|1 ; 1|c_mon|3|money|19|21|4|1 ; 1|c_smon|3|smallmoney|10|12|4|1 ; 1|c_sdt|93|smalldatetime|16|16|0|1 ; 1|c_dt|93|datetime|23|16|3|1 ; 1|c_date|91|date|10|6|0|1 ; 1|c_time|-154|time|14|12|5|1 ; 1|c_dt2|93|datetime2|21|16|1|1 ; 1|c_dtoff|-155|datetimeoffset|29|20|2|1 ; 1|c_dec|3|decimal|10|12|3|1 ; 1|c_num|2|numeric|5|7|0|1 ; 1|c_uid|-11|uniqueidentifier|36|16|NULL|1 ; 1|c_char|1|char|5|5|NULL|1 ; 1|c_nchar|-8|nchar|7|14|NULL|1 ; 1|c_vc|12|varchar|5|5|NULL|1 ; 1|c_nvc|-9|nvarchar|9|18|NULL|1 ; 1|c_bin|-2|binary|4|4|NULL|1 ; 1|c_vbin|-3|varbinary|9|9|NULL|1 ; 1|c_sn|-9|sysname|128|256|NULL|1", ""},
		{`EXEC sp_special_columns_100 @table_name = N'tsk', @ODBCVer = 2, @scope = N'C'`, "0|c_int|4|int|10|4|0|1 ; 0|c_big|-5|bigint|19|8|0|1 ; 0|c_small|5|smallint|5|2|0|1 ; 0|c_tiny|-6|tinyint|3|1|0|1 ; 0|c_bit|-7|bit|1|1|NULL|1 ; 0|c_real|7|real|7|4|NULL|1 ; 0|c_f53|6|float|15|8|NULL|1 ; 0|c_mon|3|money|19|21|4|1 ; 0|c_smon|3|smallmoney|10|12|4|1 ; 0|c_sdt|11|smalldatetime|16|16|0|1 ; 0|c_dt|11|datetime|23|16|3|1 ; 0|c_date|9|date|10|6|0|1 ; 0|c_time|-154|time|14|12|5|1 ; 0|c_dt2|11|datetime2|21|16|1|1 ; 0|c_dtoff|-155|datetimeoffset|29|20|2|1 ; 0|c_dec|3|decimal|10|12|3|1 ; 0|c_num|2|numeric|5|7|0|1 ; 0|c_uid|-11|uniqueidentifier|36|16|NULL|1 ; 0|c_char|1|char|5|5|NULL|1 ; 0|c_nchar|-8|nchar|7|14|NULL|1 ; 0|c_vc|12|varchar|5|5|NULL|1 ; 0|c_nvc|-9|nvarchar|9|18|NULL|1 ; 0|c_bin|-2|binary|4|4|NULL|1 ; 0|c_vbin|-3|varbinary|9|9|NULL|1 ; 0|c_sn|-9|sysname|128|256|NULL|1", ""},
		{`EXEC sp_special_columns_100 @table_name = N'tsk2'`, "1|c_int|4|int|10|4|0|1 ; 1|c_big|-5|bigint|19|8|0|1 ; 1|c_small|5|smallint|5|2|0|1 ; 1|c_tiny|-6|tinyint|3|1|0|1 ; 1|c_bit|-7|bit|1|1|NULL|1 ; 1|c_real|7|real|7|4|NULL|1 ; 1|c_f53|6|float|15|8|NULL|1 ; 1|c_mon|3|money|19|21|4|1 ; 1|c_smon|3|smallmoney|10|12|4|1 ; 1|c_sdt|11|smalldatetime|16|16|0|1 ; 1|c_dt|11|datetime|23|16|3|1 ; 1|c_date|9|date|10|6|0|1 ; 1|c_time|-154|time|14|12|5|1 ; 1|c_dt2|11|datetime2|21|16|1|1 ; 1|c_dtoff|-155|datetimeoffset|29|20|2|1 ; 1|c_dec|3|decimal|10|12|3|1 ; 1|c_num|2|numeric|5|7|0|1 ; 1|c_uid|-11|uniqueidentifier|36|16|NULL|1 ; 1|c_char|1|char|5|5|NULL|1 ; 1|c_nchar|-8|nchar|7|14|NULL|1 ; 1|c_vc|12|varchar|5|5|NULL|1 ; 1|c_nvc|-9|nvarchar|9|18|NULL|1 ; 1|c_bin|-2|binary|4|4|NULL|1 ; 1|c_vbin|-3|varbinary|9|9|NULL|1 ; 1|c_sn|-9|sysname|128|256|NULL|1", ""},
		{`EXEC sp_special_columns_100 @table_name = N'tsk2', @nullable = N'O'`, "", ""},
		{`EXEC sp_special_columns_100 @table_name = N'tsk2', @ODBCVer = 3`, "1|c_int|4|int|10|4|0|1 ; 1|c_big|-5|bigint|19|8|0|1 ; 1|c_small|5|smallint|5|2|0|1 ; 1|c_tiny|-6|tinyint|3|1|0|1 ; 1|c_bit|-7|bit|1|1|NULL|1 ; 1|c_real|7|real|24|4|NULL|1 ; 1|c_f53|6|float|53|8|NULL|1 ; 1|c_mon|3|money|19|21|4|1 ; 1|c_smon|3|smallmoney|10|12|4|1 ; 1|c_sdt|93|smalldatetime|16|16|0|1 ; 1|c_dt|93|datetime|23|16|3|1 ; 1|c_date|91|date|10|6|0|1 ; 1|c_time|-154|time|14|12|5|1 ; 1|c_dt2|93|datetime2|21|16|1|1 ; 1|c_dtoff|-155|datetimeoffset|29|20|2|1 ; 1|c_dec|3|decimal|10|12|3|1 ; 1|c_num|2|numeric|5|7|0|1 ; 1|c_uid|-11|uniqueidentifier|36|16|NULL|1 ; 1|c_char|1|char|5|5|NULL|1 ; 1|c_nchar|-8|nchar|7|14|NULL|1 ; 1|c_vc|12|varchar|5|5|NULL|1 ; 1|c_nvc|-9|nvarchar|9|18|NULL|1 ; 1|c_bin|-2|binary|4|4|NULL|1 ; 1|c_vbin|-3|varbinary|9|9|NULL|1 ; 1|c_sn|-9|sysname|128|256|NULL|1", ""},
		{`EXEC sp_special_columns_100 @table_name = N'tsk', @col_type = N'V'`, "NULL|c_ts|-2|timestamp|8|8|NULL|1", ""},
	}...)
	runOdbcCases(t, cases)
}

// A call of either procedure that SQL Server refuses names the _100 procedure in its message.
func TestTheErrorsOfTheStatisticsAndSpecialColumns100NameThem(t *testing.T) {
	runOdbcCases(t, []discoveryCase{
		{`EXEC sp_statistics_100`, "", "201 Procedure or function 'sp_statistics_100' expects parameter '@table_name', which was not supplied."},
		{`EXEC sp_statistics_100 @table_name = N'sa', @nosuch = 1`, "", "8145 @nosuch is not a parameter for procedure sp_statistics_100."},
		{`EXEC sp_statistics_100 N'sa', N'dbo', N'testdb', N'%', N'N', N'Q', 1`, "", "8144 Procedure or function sp_statistics_100 has too many arguments specified."},
		{`EXEC sp_special_columns_100`, "", "201 Procedure or function 'sp_special_columns_100' expects parameter '@table_name', which was not supplied."},
		{`EXEC sp_special_columns_100 @table_name = N'sa', @nosuch = 1`, "", "8145 @nosuch is not a parameter for procedure sp_special_columns_100."},
		{`EXEC sp_special_columns_100 N'sa', N'dbo', N'testdb', N'R', N'T', N'U', 2, 1`, "", "8144 Procedure or function sp_special_columns_100 has too many arguments specified."},
	})
}
