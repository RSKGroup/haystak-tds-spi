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
}
