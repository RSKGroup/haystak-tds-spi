// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() {
	datetimeCases = append(datetimeCases, fromPartsSurfaceCases...)
}

// The surface cases of the date and time construction functions (1376): the value, the type and the error 289 of each.
var fromPartsSurfaceCases = []Case{
	{Element: "func:TIMEFROMPARTS", SQL: "SELECT CAST(TIMEFROMPARTS(10, 5, 3, 250, 3) AS varchar(30))", Want: []any{"10:05:03.250"}},
	{Element: "func:TIMEFROMPARTS", Name: "TIMEFROMPARTS/type", SQL: "SELECT TIMEFROMPARTS(10, 5, 3, 250, 3)", Check: wantTime("time", 3)},
	{Element: "func:TIMEFROMPARTS", Name: "TIMEFROMPARTS/hour-past-the-day-is-289", SQL: "SELECT TIMEFROMPARTS(25, 0, 0, 0, 0)", WantError: "Cannot construct data type time, some of the arguments have values which are not valid."},
	{Element: "func:DATETIME2FROMPARTS", SQL: "SELECT CAST(DATETIME2FROMPARTS(2026, 3, 6, 10, 5, 3, 250, 3) AS varchar(40))", Want: []any{"2026-03-06 10:05:03.250"}},
	{Element: "func:DATETIME2FROMPARTS", Name: "DATETIME2FROMPARTS/type", SQL: "SELECT DATETIME2FROMPARTS(2026, 3, 6, 10, 5, 3, 250, 3)", Check: wantTime("datetime2", 3)},
	{Element: "func:DATETIME2FROMPARTS", Name: "DATETIME2FROMPARTS/month-past-the-year-is-289", SQL: "SELECT DATETIME2FROMPARTS(2026, 13, 6, 10, 5, 3, 250, 3)", WantError: "Cannot construct data type datetime2, some of the arguments have values which are not valid."},
	{Element: "func:SMALLDATETIMEFROMPARTS", SQL: "SELECT CAST(SMALLDATETIMEFROMPARTS(2026, 3, 6, 10, 5) AS varchar(40))", Want: []any{"Mar  6 2026 10:05AM"}},
	{Element: "func:SMALLDATETIMEFROMPARTS", Name: "SMALLDATETIMEFROMPARTS/type", SQL: "SELECT SMALLDATETIMEFROMPARTS(2026, 3, 6, 10, 5)", Check: wantTime("smalldatetime", 0)},
	{Element: "func:SMALLDATETIMEFROMPARTS", Name: "SMALLDATETIMEFROMPARTS/hour-past-the-day-is-289", SQL: "SELECT SMALLDATETIMEFROMPARTS(2026, 3, 6, 24, 5)", WantError: "Cannot construct data type smalldatetime, some of the arguments have values which are not valid."},
	{Element: "func:DATETIMEOFFSETFROMPARTS", SQL: "SELECT CAST(DATETIMEOFFSETFROMPARTS(2026, 3, 6, 10, 5, 3, 250, 1, 0, 3) AS varchar(40))", Want: []any{"2026-03-06 10:05:03.250 +01:00"}},
	{Element: "func:DATETIMEOFFSETFROMPARTS", Name: "DATETIMEOFFSETFROMPARTS/type", SQL: "SELECT DATETIMEOFFSETFROMPARTS(2026, 3, 6, 10, 5, 3, 250, 1, 0, 3)", Check: wantTime("datetimeoffset", 3)},
	{Element: "func:DATETIMEOFFSETFROMPARTS", Name: "DATETIMEOFFSETFROMPARTS/offset-hours-past-the-range-is-289", SQL: "SELECT DATETIMEOFFSETFROMPARTS(2026, 3, 6, 10, 5, 3, 250, 15, 0, 3)", WantError: "Cannot construct data type datetimeoffset, some of the arguments have values which are not valid."},
}
