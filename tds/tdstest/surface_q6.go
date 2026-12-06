// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() { formatCases = append(formatCases, q6Cases...) }

// q6Cases are the cultures of release 1.9.40.6, lane Q (1384), each answer read from SQL Server 2022.
var q6Cases = []Case{
	{Name: "q1384/gd: gd-GB number N2", SQL: "SELECT FORMAT(-1234567.891, 'N2', 'gd-GB')", Want: []any{"-1,234,567.89"}},
	{Name: "q1384/gd: gd-GB currency", SQL: "SELECT FORMAT(-1234567.891, 'C', 'gd-GB')", Want: []any{"-\u00a31,234,567.89"}},
	{Name: "q1384/gd: gd-GB date format D", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'D', 'gd-GB')", Want: []any{"DihAoine, 6mh dhen Mh\u00e0rt 2026"}},
	{Name: "q1384/gd: gd-GB date format F", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'F', 'gd-GB')", Want: []any{"DihAoine, 6mh dhen Mh\u00e0rt 2026 14:05:09"}},
	{Name: "q1384/gd: gd-GB date format g", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'g', 'gd-GB')", Want: []any{"06/03/2026 14:05"}},
	{Name: "q1384/gd: gd-GB every month name", SQL: "SELECT CONCAT(FORMAT(CAST('2026-01-05' AS date), 'd MMMM', 'gd-GB'), '|', FORMAT(CAST('2026-02-05' AS date), 'd MMMM', 'gd-GB'), '|', FORMAT(CAST('2026-04-05' AS date), 'd MMMM', 'gd-GB'), '|', FORMAT(CAST('2026-06-05' AS date), 'd MMMM', 'gd-GB'), '|', FORMAT(CAST('2026-10-05' AS date), 'd MMMM', 'gd-GB'))", Want: []any{"5 dhen Fhaoilleach|5 dhen Ghearran|5 dhen Ghiblean|5 dhen \u00d2gmhios|5 dhen D\u00e0mhair"}},
	{Name: "q1384/gd: gd-GB day names", SQL: "SELECT CONCAT(FORMAT(CAST('2026-03-01' AS date), 'dddd', 'gd-GB'), '|', FORMAT(CAST('2026-03-04' AS date), 'dddd', 'gd-GB'), '|', FORMAT(CAST('2026-03-06' AS date), 'ddd', 'gd-GB'))", Want: []any{"DiD\u00f2mhnaich|DiCiadain|Dih"}},
	{Name: "q1384/gd: gd-DJ currency", SQL: "SELECT FORMAT(1234.5, 'C', 'gd-DJ')", Want: []any{"Fdj1,234.50"}},
	{Name: "q1384/gd: gd-Latn-QQ date", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'D', 'gd-Latn-QQ')", Want: []any{"DihAoine, 6mh dhen Mh\u00e0rt 2026"}},
	{Name: "q1384/gd: try_parse short date", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE('06/03/2026' AS date USING 'gd-GB'), 121)", Want: []any{"2026-03-06"}},
	{Name: "q1384/gd: try_parse genitive name", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE('6 dhen Mh\u00e0rt 2026' AS date USING 'gd'), 121)", Want: []any{"2026-03-06"}},
	{Name: "q1384/gd: parse f format", SQL: "SELECT CONVERT(varchar(40), PARSE(FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'f', 'gd-GB') AS datetime2(0) USING 'gd-GB'), 121)", Want: []any{"2026-03-06 14:05:00"}},
	{Name: "q1384/gd: parse two digit year 30", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE('06/03/30' AS date USING 'gd-GB'), 121)", Want: []any{"1930-03-06"}},
	{Name: "q1384/gd: parse bad date", SQL: "SELECT PARSE('32/13/2026' AS date USING 'gd-GB')", WantError: "Error converting string value '32/13/2026' into data type date using culture 'gd-GB'."},
	{Name: "q1384/th: th-TH number N2", SQL: "SELECT FORMAT(-1234567.891, 'N2', 'th-TH')", Want: []any{"-1,234,567.89"}},
	{Name: "q1384/th: th-TH currency", SQL: "SELECT FORMAT(-1234567.891, 'C', 'th-TH')", Want: []any{"-\u0e3f1,234,567.89"}},
	{Name: "q1384/th: th-TH format d", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'd', 'th-TH')", Want: []any{"6/3/2569"}},
	{Name: "q1384/th: th-TH format D", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'D', 'th-TH')", Want: []any{"6 \u0e21\u0e35\u0e19\u0e32\u0e04\u0e21 2569"}},
	{Name: "q1384/th: th-TH format F", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'F', 'th-TH')", Want: []any{"6 \u0e21\u0e35\u0e19\u0e32\u0e04\u0e21 2569 14:05:09"}},
	{Name: "q1384/th: th-TH format G", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'G', 'th-TH')", Want: []any{"6/3/2569 14:05:09"}},
	{Name: "q1384/th: th-TH format o stays Gregorian", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'o', 'th-TH')", Want: []any{"2026-03-06T14:05:09.2500000"}},
	{Name: "q1384/th: th-TH first day", SQL: "SELECT CONCAT(FORMAT(CAST('0001-01-01' AS date), 'd', 'th-TH'), '|', FORMAT(CAST('0001-01-01' AS date), 'D', 'th-TH'), '|', FORMAT(CAST('0001-01-01' AS date), 'yyyy yy', 'th-TH'))", Want: []any{"1/1/0544|1 \u0e21\u0e01\u0e23\u0e32\u0e04\u0e21 0544|0544 44"}},
	{Name: "q1384/th: th-TH last day", SQL: "SELECT CONCAT(FORMAT(CAST('9999-12-31' AS date), 'd', 'th-TH'), '|', FORMAT(CAST('9999-12-31' AS date), 'D', 'th-TH'), '|', FORMAT(CAST('9999-12-31' AS date), 'yyyy yy yyyyy', 'th-TH'))", Want: []any{"31/12/10542|31 \u0e18\u0e31\u0e19\u0e27\u0e32\u0e04\u0e21 10542|10542 42 10542"}},
	{Name: "q1384/th: th-TH datetimeoffset", SQL: "SELECT FORMAT(CAST('2026-03-06 23:30:00 +07:00' AS datetimeoffset), 'dd/MM/yyyy HH:mm zzz', 'th-TH')", Want: []any{"06/03/2569 23:30 +07:00"}},
	{Name: "q1384/th: th-DJ currency", SQL: "SELECT FORMAT(1234.5, 'C', 'th-DJ')", Want: []any{"Fdj1,234.50"}},
	{Name: "q1384/th: th-XX keeps the calendar", SQL: "SELECT FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'd', 'th-XX')", Want: []any{"6/3/2569"}},
	{Name: "q1384/th: try_parse date 6 \u0e21\u0e35\u0e19\u0e32\u0e04\u0e21 2569", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(N'6 \u0e21\u0e35\u0e19\u0e32\u0e04\u0e21 2569' AS date USING N'th-TH'), 121)", Want: []any{"2026-03-06"}},
	{Name: "q1384/th: parse the D format back", SQL: "SELECT CONVERT(varchar(40), PARSE(FORMAT(CAST('2026-03-06 14:05:09.250' AS datetime2(3)), 'D', 'th-TH') AS date USING 'th-TH'), 121)", Want: []any{"2026-03-06"}},
	{Name: "q1384/th: parse a Gregorian year is a Buddhist year", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(N'6/3/2026' AS date USING N'th-TH'), 121)", Want: []any{"1483-03-06"}},
	{Name: "q1384/th: parse the last Buddhist day", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(N'31/12/10542' AS date USING N'th-TH'), 121)", Want: []any{"9999-12-31"}},
	{Name: "q1384/th: parse past the last day", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(N'1/1/10543' AS date USING N'th-TH'), 121)", Want: []any{nil}},
	{Name: "q1384/th: parse 29 February 2570 is no day", SQL: "SELECT PARSE('29/2/2570' AS date USING 'th-TH')", WantError: "Error converting string value '29/2/2570' into data type date using culture 'th-TH'."},
	{Name: "q1384/th: parse two digit year 72", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(N'6/3/72' AS date USING N'th-TH'), 121)", Want: []any{"2029-03-06"}},
	{Name: "q1384/th: parse two digit year 73", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(N'6/3/73' AS date USING N'th-TH'), 121)", Want: []any{"1930-03-06"}},
	{Name: "q1384/era: th-TH writes dd/MM/yyyy g and reads it back", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(FORMAT(CAST('2026-03-06 14:05:09' AS datetime2(0)), N'dd/MM/yyyy g', N'th-TH') AS datetime2(0) USING N'th-TH'), 121)", Want: []any{"2026-03-06 00:00:00"}},
	{Name: "q1384/era: en-US writes d MMMM yyyy g and reads it back", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(FORMAT(CAST('2026-03-06 14:05:09' AS datetime2(0)), N'd MMMM yyyy g', N'en-US') AS datetime2(0) USING N'en-US'), 121)", Want: []any{"2026-03-06 00:00:00"}},
	{Name: "q1384/era: read 6/3/2026 AD with en-US", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(N'6/3/2026 AD' AS datetime2(0) USING N'en-US'), 121)", Want: []any{"2026-06-03 00:00:00"}},
	{Name: "q1384/era: read 6/3/2569 \u0e1e.\u0e28. with th-TH", SQL: "SELECT CONVERT(varchar(40), TRY_PARSE(N'6/3/2569 \u0e1e.\u0e28.' AS datetime2(0) USING N'th-TH'), 121)", Want: []any{"2026-03-06 00:00:00"}},
}
