// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

type clashCase struct {
	sql    string
	number int
	text   string
}

// A date, time, datetime2 or datetimeoffset beside a bit, a text, a uniqueidentifier, another date or a datetime under + or - is the error SQL Server raises, for both orders of the operands and both operators; each is read from SQL Server 2022.
var dateClashGrid = []clashCase{
	{"SELECT CAST('2026-03-01' AS date) + CAST(1 AS bit)", 402, "The data types date and bit are incompatible in the add operator."},
	{"SELECT CAST(1 AS bit) + CAST('2026-03-01' AS date)", 402, "The data types bit and date are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) + 'a'", 402, "The data types date and varchar are incompatible in the add operator."},
	{"SELECT 'a' + CAST('2026-03-01' AS date)", 402, "The data types varchar and date are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('a' AS varchar(5))", 402, "The data types date and varchar are incompatible in the add operator."},
	{"SELECT CAST('a' AS varchar(5)) + CAST('2026-03-01' AS date)", 402, "The data types varchar and date are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('a' AS nvarchar(5))", 402, "The data types date and nvarchar are incompatible in the add operator."},
	{"SELECT CAST('a' AS nvarchar(5)) + CAST('2026-03-01' AS date)", 402, "The data types nvarchar and date are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('a' AS char(3))", 402, "The data types date and char are incompatible in the add operator."},
	{"SELECT CAST('a' AS char(3)) + CAST('2026-03-01' AS date)", 402, "The data types char and date are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST(NULL AS varchar(5))", 402, "The data types date and varchar are incompatible in the add operator."},
	{"SELECT CAST(NULL AS varchar(5)) + CAST('2026-03-01' AS date)", 402, "The data types varchar and date are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST(NULL AS bit)", 402, "The data types date and bit are incompatible in the add operator."},
	{"SELECT CAST(NULL AS bit) + CAST('2026-03-01' AS date)", 402, "The data types bit and date are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier) + CAST('2026-03-01' AS date)", 8117, "Operand data type uniqueidentifier is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('2026-03-01' AS date)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('2026-03-01' AS date)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('10:20:30' AS time)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('2026-03-01' AS date)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('2026-03-01' AS date)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('2026-03-01' AS date)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('2026-03-01 10:20:30' AS datetime)", 402, "The data types date and datetime are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) + CAST('2026-03-01' AS date)", 402, "The data types datetime and date are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('2026-03-01 10:20:00' AS smalldatetime)", 402, "The data types date and smalldatetime are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) + CAST('2026-03-01' AS date)", 402, "The data types smalldatetime and date are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST(1 AS bit)", 402, "The data types time and bit are incompatible in the add operator."},
	{"SELECT CAST(1 AS bit) + CAST('10:20:30' AS time)", 402, "The data types bit and time are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + 'a'", 402, "The data types time and varchar are incompatible in the add operator."},
	{"SELECT 'a' + CAST('10:20:30' AS time)", 402, "The data types varchar and time are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('a' AS varchar(5))", 402, "The data types time and varchar are incompatible in the add operator."},
	{"SELECT CAST('a' AS varchar(5)) + CAST('10:20:30' AS time)", 402, "The data types varchar and time are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('a' AS nvarchar(5))", 402, "The data types time and nvarchar are incompatible in the add operator."},
	{"SELECT CAST('a' AS nvarchar(5)) + CAST('10:20:30' AS time)", 402, "The data types nvarchar and time are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('a' AS char(3))", 402, "The data types time and char are incompatible in the add operator."},
	{"SELECT CAST('a' AS char(3)) + CAST('10:20:30' AS time)", 402, "The data types char and time are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST(NULL AS varchar(5))", 402, "The data types time and varchar are incompatible in the add operator."},
	{"SELECT CAST(NULL AS varchar(5)) + CAST('10:20:30' AS time)", 402, "The data types varchar and time are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST(NULL AS bit)", 402, "The data types time and bit are incompatible in the add operator."},
	{"SELECT CAST(NULL AS bit) + CAST('10:20:30' AS time)", 402, "The data types bit and time are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier) + CAST('10:20:30' AS time)", 8117, "Operand data type uniqueidentifier is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('2026-03-01' AS date)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('10:20:30' AS time)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('10:20:30' AS time)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('10:20:30' AS time)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('10:20:30' AS time)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('10:20:30' AS time)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('2026-03-01 10:20:30' AS datetime)", 402, "The data types time and datetime are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) + CAST('10:20:30' AS time)", 402, "The data types datetime and time are incompatible in the add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('2026-03-01 10:20:00' AS smalldatetime)", 402, "The data types time and smalldatetime are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) + CAST('10:20:30' AS time)", 402, "The data types smalldatetime and time are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST(1 AS bit)", 402, "The data types datetime2 and bit are incompatible in the add operator."},
	{"SELECT CAST(1 AS bit) + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types bit and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + 'a'", 402, "The data types datetime2 and varchar are incompatible in the add operator."},
	{"SELECT 'a' + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types varchar and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('a' AS varchar(5))", 402, "The data types datetime2 and varchar are incompatible in the add operator."},
	{"SELECT CAST('a' AS varchar(5)) + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types varchar and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('a' AS nvarchar(5))", 402, "The data types datetime2 and nvarchar are incompatible in the add operator."},
	{"SELECT CAST('a' AS nvarchar(5)) + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types nvarchar and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('a' AS char(3))", 402, "The data types datetime2 and char are incompatible in the add operator."},
	{"SELECT CAST('a' AS char(3)) + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types char and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST(NULL AS varchar(5))", 402, "The data types datetime2 and varchar are incompatible in the add operator."},
	{"SELECT CAST(NULL AS varchar(5)) + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types varchar and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST(NULL AS bit)", 402, "The data types datetime2 and bit are incompatible in the add operator."},
	{"SELECT CAST(NULL AS bit) + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types bit and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type uniqueidentifier is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('2026-03-01' AS date)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('10:20:30' AS time)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('2026-03-01 10:20:30' AS datetime)", 402, "The data types datetime2 and datetime are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types datetime and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('2026-03-01 10:20:00' AS smalldatetime)", 402, "The data types datetime2 and smalldatetime are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) + CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types smalldatetime and datetime2 are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST(1 AS bit)", 402, "The data types datetimeoffset and bit are incompatible in the add operator."},
	{"SELECT CAST(1 AS bit) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types bit and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + 'a'", 402, "The data types datetimeoffset and varchar are incompatible in the add operator."},
	{"SELECT 'a' + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types varchar and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('a' AS varchar(5))", 402, "The data types datetimeoffset and varchar are incompatible in the add operator."},
	{"SELECT CAST('a' AS varchar(5)) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types varchar and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('a' AS nvarchar(5))", 402, "The data types datetimeoffset and nvarchar are incompatible in the add operator."},
	{"SELECT CAST('a' AS nvarchar(5)) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types nvarchar and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('a' AS char(3))", 402, "The data types datetimeoffset and char are incompatible in the add operator."},
	{"SELECT CAST('a' AS char(3)) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types char and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST(NULL AS varchar(5))", 402, "The data types datetimeoffset and varchar are incompatible in the add operator."},
	{"SELECT CAST(NULL AS varchar(5)) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types varchar and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST(NULL AS bit)", 402, "The data types datetimeoffset and bit are incompatible in the add operator."},
	{"SELECT CAST(NULL AS bit) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types bit and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type uniqueidentifier is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('2026-03-01' AS date)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('2026-03-01' AS date) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type date is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('10:20:30' AS time)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('10:20:30' AS time) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type time is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type datetime2 is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type datetimeoffset is invalid for add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('2026-03-01 10:20:30' AS datetime)", 402, "The data types datetimeoffset and datetime are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types datetime and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) + CAST('2026-03-01 10:20:00' AS smalldatetime)", 402, "The data types datetimeoffset and smalldatetime are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) + CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types smalldatetime and datetimeoffset are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST(1 AS bit)", 402, "The data types date and bit are incompatible in the subtract operator."},
	{"SELECT CAST(1 AS bit) - CAST('2026-03-01' AS date)", 402, "The data types bit and date are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - 'a'", 402, "The data types date and varchar are incompatible in the subtract operator."},
	{"SELECT 'a' - CAST('2026-03-01' AS date)", 402, "The data types varchar and date are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('a' AS varchar(5))", 402, "The data types date and varchar are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS varchar(5)) - CAST('2026-03-01' AS date)", 402, "The data types varchar and date are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('a' AS nvarchar(5))", 402, "The data types date and nvarchar are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS nvarchar(5)) - CAST('2026-03-01' AS date)", 402, "The data types nvarchar and date are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('a' AS char(3))", 402, "The data types date and char are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS char(3)) - CAST('2026-03-01' AS date)", 402, "The data types char and date are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST(NULL AS varchar(5))", 402, "The data types date and varchar are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS varchar(5)) - CAST('2026-03-01' AS date)", 402, "The data types varchar and date are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST(NULL AS bit)", 402, "The data types date and bit are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS bit) - CAST('2026-03-01' AS date)", 402, "The data types bit and date are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier) - CAST('2026-03-01' AS date)", 8117, "Operand data type uniqueidentifier is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-03-01' AS date)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-03-01' AS date)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('10:20:30' AS time)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('2026-03-01' AS date)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('2026-03-01' AS date)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('2026-03-01' AS date)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-03-01 10:20:30' AS datetime)", 402, "The data types date and datetime are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) - CAST('2026-03-01' AS date)", 402, "The data types datetime and date are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-03-01 10:20:00' AS smalldatetime)", 402, "The data types date and smalldatetime are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) - CAST('2026-03-01' AS date)", 402, "The data types smalldatetime and date are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST(1 AS bit)", 402, "The data types time and bit are incompatible in the subtract operator."},
	{"SELECT CAST(1 AS bit) - CAST('10:20:30' AS time)", 402, "The data types bit and time are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - 'a'", 402, "The data types time and varchar are incompatible in the subtract operator."},
	{"SELECT 'a' - CAST('10:20:30' AS time)", 402, "The data types varchar and time are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('a' AS varchar(5))", 402, "The data types time and varchar are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS varchar(5)) - CAST('10:20:30' AS time)", 402, "The data types varchar and time are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('a' AS nvarchar(5))", 402, "The data types time and nvarchar are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS nvarchar(5)) - CAST('10:20:30' AS time)", 402, "The data types nvarchar and time are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('a' AS char(3))", 402, "The data types time and char are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS char(3)) - CAST('10:20:30' AS time)", 402, "The data types char and time are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST(NULL AS varchar(5))", 402, "The data types time and varchar are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS varchar(5)) - CAST('10:20:30' AS time)", 402, "The data types varchar and time are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST(NULL AS bit)", 402, "The data types time and bit are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS bit) - CAST('10:20:30' AS time)", 402, "The data types bit and time are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier) - CAST('10:20:30' AS time)", 8117, "Operand data type uniqueidentifier is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('2026-03-01' AS date)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('10:20:30' AS time)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('10:20:30' AS time)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('10:20:30' AS time)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('10:20:30' AS time)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('10:20:30' AS time)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('2026-03-01 10:20:30' AS datetime)", 402, "The data types time and datetime are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) - CAST('10:20:30' AS time)", 402, "The data types datetime and time are incompatible in the subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('2026-03-01 10:20:00' AS smalldatetime)", 402, "The data types time and smalldatetime are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) - CAST('10:20:30' AS time)", 402, "The data types smalldatetime and time are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST(1 AS bit)", 402, "The data types datetime2 and bit are incompatible in the subtract operator."},
	{"SELECT CAST(1 AS bit) - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types bit and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - 'a'", 402, "The data types datetime2 and varchar are incompatible in the subtract operator."},
	{"SELECT 'a' - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types varchar and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('a' AS varchar(5))", 402, "The data types datetime2 and varchar are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS varchar(5)) - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types varchar and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('a' AS nvarchar(5))", 402, "The data types datetime2 and nvarchar are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS nvarchar(5)) - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types nvarchar and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('a' AS char(3))", 402, "The data types datetime2 and char are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS char(3)) - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types char and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST(NULL AS varchar(5))", 402, "The data types datetime2 and varchar are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS varchar(5)) - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types varchar and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST(NULL AS bit)", 402, "The data types datetime2 and bit are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS bit) - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types bit and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type uniqueidentifier is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('2026-03-01' AS date)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('10:20:30' AS time)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('2026-03-01 10:20:30' AS datetime)", 402, "The data types datetime2 and datetime are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types datetime and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('2026-03-01 10:20:00' AS smalldatetime)", 402, "The data types datetime2 and smalldatetime are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) - CAST('2026-03-01 10:20:30' AS datetime2)", 402, "The data types smalldatetime and datetime2 are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST(1 AS bit)", 402, "The data types datetimeoffset and bit are incompatible in the subtract operator."},
	{"SELECT CAST(1 AS bit) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types bit and datetimeoffset are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - 'a'", 402, "The data types datetimeoffset and varchar are incompatible in the subtract operator."},
	{"SELECT 'a' - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types varchar and datetimeoffset are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('a' AS varchar(5))", 402, "The data types datetimeoffset and varchar are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS varchar(5)) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types varchar and datetimeoffset are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('a' AS nvarchar(5))", 402, "The data types datetimeoffset and nvarchar are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS nvarchar(5)) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types nvarchar and datetimeoffset are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('a' AS char(3))", 402, "The data types datetimeoffset and char are incompatible in the subtract operator."},
	{"SELECT CAST('a' AS char(3)) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types char and datetimeoffset are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST(NULL AS varchar(5))", 402, "The data types datetimeoffset and varchar are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS varchar(5)) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types varchar and datetimeoffset are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST(NULL AS bit)", 402, "The data types datetimeoffset and bit are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS bit) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types bit and datetimeoffset are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('00000000-0000-0000-0000-000000000001' AS uniqueidentifier) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type uniqueidentifier is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('2026-03-01' AS date)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('10:20:30' AS time)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('10:20:30' AS time) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type time is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('2026-03-01 10:20:30' AS datetime2)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime2) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type datetime2 is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 8117, "Operand data type datetimeoffset is invalid for subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('2026-03-01 10:20:30' AS datetime)", 402, "The data types datetimeoffset and datetime are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types datetime and datetimeoffset are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset) - CAST('2026-03-01 10:20:00' AS smalldatetime)", 402, "The data types datetimeoffset and smalldatetime are incompatible in the subtract operator."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) - CAST('2026-03-01 10:20:30 +05:00' AS datetimeoffset)", 402, "The data types smalldatetime and datetimeoffset are incompatible in the subtract operator."},
}

// The same errors found from the operand types before any row, in each place an expression is read, and the datetime overflows.
var dateClashErrors = []clashCase{
	{"SELECT 3000000 - CAST('2026-03-01 10:20:30' AS datetime)", 8115, "Arithmetic overflow error converting expression to data type datetime."},
	{"SELECT 1 - CAST('2026-03-01 10:20:00' AS smalldatetime)", 8115, "Arithmetic overflow error converting expression to data type smalldatetime."},
	{"SELECT CAST('1760-01-01' AS datetime) - CAST('2026-03-01' AS datetime)", 8115, "Arithmetic overflow error converting expression to data type datetime."},
	{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) + CAST('2026-03-01 10:20:00' AS smalldatetime)", 8115, "Arithmetic overflow error converting expression to data type smalldatetime."},
	{"SELECT CAST('2026-03-01' AS date) + CAST(1 AS bit) FROM E WHERE id > 99", 402, "The data types date and bit are incompatible in the add operator."},
	{"SELECT CAST('2026-03-01' AS date) - CAST('2026-02-01' AS date) FROM E WHERE id > 99", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT id, CAST(d AS date) + 'a' FROM E WHERE id > 99", 402, "The data types date and varchar are incompatible in the add operator."},
	{"SELECT id FROM E WHERE CAST(d AS date) + CAST(1 AS bit) > 0", 402, "The data types date and bit are incompatible in the add operator."},
	{"SELECT id FROM E ORDER BY CAST(d AS date) - CAST(d AS date)", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT id, 1 + CAST(d AS datetime2) + CAST('a' AS varchar(3)) FROM E", 206, "Operand type clash: datetime2 is incompatible with int"},
	{"SELECT id, CAST(d AS datetime2) + CAST(g AS nvarchar(5)) FROM E", 402, "The data types datetime2 and nvarchar are incompatible in the add operator."},
	{"SELECT id, CAST(g AS char(3)) + CAST(d AS date) FROM E", 402, "The data types char and date are incompatible in the add operator."},
	{"SELECT id, CAST(d AS date) - CONCAT(g, 'x') FROM E", 402, "The data types date and varchar are incompatible in the subtract operator."},
	{"SELECT id, CAST(d AS date) + CAST(d AS datetime) FROM E", 402, "The data types date and datetime are incompatible in the add operator."},
	{"SELECT id, CAST(d AS datetime) + CAST(d AS date) FROM E", 402, "The data types datetime and date are incompatible in the add operator."},
	{"SELECT id, CAST(d AS date) - CAST(d AS date) FROM E", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT SUM(CAST(d AS date) + CAST(1 AS bit)) FROM E", 402, "The data types date and bit are incompatible in the add operator."},
	{"SELECT id, CAST(d AS date) + (1 + CAST(d AS date)) FROM E", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT MAX(CAST(d AS date)) - MIN(CAST(d AS date)) FROM E", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT id FROM E GROUP BY id HAVING MAX(CAST(d AS date)) - MIN(CAST(d AS date)) > 0", 8117, "Operand data type date is invalid for subtract operator."},
	{"SELECT g, MAX(CAST(d AS datetime2)) + 1 FROM E GROUP BY g", 206, "Operand type clash: datetime2 is incompatible with int"},
	{"SELECT g, MAX(CAST(d AS date)) + CAST(1 AS bit) FROM E GROUP BY g", 402, "The data types date and bit are incompatible in the add operator."},
	{"SELECT id, (CAST(d AS date) + CAST(1 AS bit)) + 1 FROM E", 402, "The data types date and bit are incompatible in the add operator."},
	{"SELECT id, UPPER(CAST(g AS varchar(5))) + CAST(d AS datetimeoffset) FROM E", 402, "The data types varchar and datetimeoffset are incompatible in the add operator."},
}

// A datetime or smalldatetime beside another one, and a number minus one, are a datetime (a smalldatetime where both sides are one); each answer is SQL Server 2022's.
var datetimeDifferenceCases = []struct{ sql, want string }{
	{"SELECT CONVERT(varchar(30), 1 - CAST('2026-03-01 10:20:30' AS datetime), 121) AS r", "1773-11-02 13:39:30.000"},
	{"SELECT CONVERT(varchar(30), 2 - CAST('1900-01-01 10:20:30' AS datetime), 121) AS r", "1900-01-02 13:39:30.000"},
	{"SELECT CONVERT(varchar(30), 0 - CAST('1900-01-02 06:00:00' AS datetime), 121) AS r", "1899-12-30 18:00:00.000"},
	{"SELECT CONVERT(varchar(30), CAST(1 AS bigint) - CAST('2026-03-01 10:20:30' AS datetime), 121) AS r", "1773-11-02 13:39:30.000"},
	{"SELECT CONVERT(varchar(30), 1.5 - CAST('2026-03-01 10:20:30' AS datetime), 121) AS r", "1773-11-03 01:39:30.000"},
	{"SELECT CONVERT(varchar(30), 1e0 - CAST('2026-03-01 10:20:30' AS datetime), 121) AS r", "1773-11-02 13:39:30.000"},
	{"SELECT CONVERT(varchar(30), 100000 - CAST('2026-03-01 10:20:30' AS datetime), 121) AS r", "2047-08-17 13:39:30.000"},
	{"SELECT CONVERT(varchar(30), 50000 - CAST('2026-03-01 10:20:00' AS smalldatetime), 121) AS r", "1910-09-25 13:40:00.000"},
	{"SELECT CONVERT(varchar(30), 50000.5 - CAST('2026-03-01 10:20:00' AS smalldatetime), 121) AS r", "1910-09-26 01:40:00.000"},
	{"SELECT CONVERT(varchar(30), 100000 - CAST('2026-03-01 10:20:30.123' AS datetime), 121) AS r", "2047-08-17 13:39:29.877"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01 10:20:30' AS datetime) - CAST('2026-02-01' AS datetime), 121) AS r", "1900-01-29 10:20:30.000"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01 10:20:30.123' AS datetime) - CAST('2026-02-01 10:20:30.120' AS datetime), 121) AS r", "1900-01-29 00:00:00.003"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01' AS datetime) + CAST('2026-03-01' AS datetime), 121) AS r", "2152-04-29 00:00:00.000"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01' AS datetime) + CAST('2150-03-01' AS datetime), 121) AS r", "2276-04-29 00:00:00.000"},
	{"SELECT CONVERT(varchar(30), CAST('1900-01-01' AS datetime) - CAST('2026-03-01' AS datetime), 121) AS r", "1773-11-02 00:00:00.000"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01' AS datetime) - CAST('2027-03-01' AS datetime), 121) AS r", "1899-01-01 00:00:00.000"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01 10:20:30' AS datetime) - CAST('2026-03-01 10:20:00' AS smalldatetime), 121) AS r", "1900-01-01 00:00:30.000"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01 10:20:00' AS smalldatetime) - CAST('2026-03-01 10:15:00' AS smalldatetime), 121) AS r", "1900-01-01 00:05:00.000"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01 10:20:00' AS smalldatetime) + CAST('1900-01-02 00:15:00' AS smalldatetime), 121) AS r", "2026-03-02 10:35:00.000"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01 10:20:00' AS smalldatetime) - CAST('2026-03-01 10:20:00' AS datetime), 121) AS r", "1900-01-01 00:00:00.000"},
	{"SELECT CONVERT(varchar(30), CAST('2026-03-01 10:20:00' AS smalldatetime) + CAST('2026-03-01 10:20:00' AS datetime), 121) AS r", "2152-04-29 20:40:00.000"},
	{"SELECT CAST(NULL AS int) - CAST('2026-03-01 10:20:30' AS datetime) AS r", "NULL"},
	{"SELECT NULL - CAST('2026-03-01 10:20:30' AS datetime) AS r", "NULL"},
	{"SELECT CAST('2026-03-01 10:20:30' AS datetime) - CAST(NULL AS datetime) AS r", "NULL"},
	{"SELECT CAST(NULL AS datetime) - CAST('2026-03-01 10:20:30' AS datetime) AS r", "NULL"},
	{"SELECT CAST(NULL AS datetime) + CAST(NULL AS datetime) AS r", "NULL"},
	{"SELECT id, CONVERT(varchar(30), CAST(d AS datetime) - CAST('2026-03-01' AS datetime), 121) AS r FROM E ORDER BY id", "1|1900-01-01 00:00:00.000 ; 2|1900-01-05 00:00:00.000 ; 3|1900-01-03 00:00:00.000 ; 4|NULL ; 5|1900-01-09 00:00:00.000"},
	{"SELECT id, CONVERT(varchar(30), 5 - CAST(d AS datetime), 121) AS r FROM E ORDER BY id", "1|1773-11-07 00:00:00.000 ; 2|1773-11-03 00:00:00.000 ; 3|1773-11-05 00:00:00.000 ; 4|NULL ; 5|1773-10-30 00:00:00.000"},
	{"SELECT id, CONVERT(varchar(30), CAST(d AS datetime) + CAST(d AS datetime), 121) AS r FROM E ORDER BY id", "1|2152-04-29 00:00:00.000 ; 2|2152-05-07 00:00:00.000 ; 3|2152-05-03 00:00:00.000 ; 4|NULL ; 5|2152-05-15 00:00:00.000"},
	{"SELECT id, DATEPART(day, CAST(d AS datetime) - CAST('2026-03-01' AS datetime)) AS r FROM E ORDER BY id", "1|1 ; 2|5 ; 3|3 ; 4|NULL ; 5|9"},
	{"SELECT id FROM E WHERE CAST(d AS datetime) - CAST('2026-03-01' AS datetime) > CAST('1900-01-03' AS datetime) ORDER BY id", "2 ; 5"},
	{"SELECT COUNT(*) AS r FROM E WHERE 1 - CAST(d AS datetime) < CAST('1773-01-01' AS datetime)", "0"},
	{"SELECT MAX(CAST(d AS datetime) - CAST('2026-03-01' AS datetime)) AS r FROM E WHERE id > 99", "NULL"},
}

func clashSQL(sql string) string {
	return strings.ReplaceAll(sql, "FROM E", "FROM "+windowValueRows)
}

func checkClash(t *testing.T, cases []clashCase) {
	t.Helper()
	for _, c := range cases {
		_, err := runToError(clashSQL(c.sql))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

func TestADateBesideABitATextOrADateIsRefusedAsSQLServerRefusesIt(t *testing.T) {
	checkClash(t, dateClashGrid)
}

func TestADateClashIsFoundFromTheOperandTypesInEveryPlace(t *testing.T) {
	checkClash(t, dateClashErrors)
}

func TestADatetimeBesideADatetimeAndANumberMinusADatetimeAnswerAsSQLServerDoes(t *testing.T) {
	for _, c := range datetimeDifferenceCases {
		rows, err := runToError(clashSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// The column types are SQL Server 2022's describe of the same expression.
// A text column with no declared name is a varchar in every message, as a text of a VALUES list is and as a conversion error names it.
func TestADateBesideATextColumnNamesItVarchar(t *testing.T) {
	_, err := runToError("SELECT CAST('2026-03-01' AS date) + name FROM users")
	if err == nil || err.Error() != "The data types date and varchar are incompatible in the add operator." {
		t.Errorf("error %v, want Msg 402 date and varchar", err)
	}
}

func TestADatetimeDifferenceHasTheTypeSQLServerGivesIt(t *testing.T) {
	cases := []struct{ sql, typeName string }{
		{"SELECT 1 - CAST('2026-03-01 10:20:30' AS datetime) AS r", "datetime"},
		{"SELECT 1.5 - CAST('2026-03-01 10:20:30' AS datetime) AS r", "datetime"},
		{"SELECT 50000 - CAST('2026-03-01 10:20:00' AS smalldatetime) AS r", "smalldatetime"},
		{"SELECT CAST('2026-03-01 10:20:30' AS datetime) - CAST('2026-02-01' AS datetime) AS r", "datetime"},
		{"SELECT CAST('2026-03-01 10:20:30' AS datetime) - CAST('2026-03-01 10:20:00' AS smalldatetime) AS r", "datetime"},
		{"SELECT CAST('2026-03-01 10:20:00' AS smalldatetime) - CAST('2026-03-01 10:15:00' AS smalldatetime) AS r", "smalldatetime"},
	}
	for _, c := range cases {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		col := rs.Columns()[0]
		collect(t, rs)
		if col.Type.Kind != types.Time || col.Type.Name != c.typeName {
			t.Errorf("%s: column is %+v, want %s", c.sql, col.Type, c.typeName)
		}
	}
}

func TestDateClashesAnswerTheSameFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				if c := dateClashGrid[(g*31+i)%len(dateClashGrid)]; true {
					_, err := runToError(clashSQL(c.sql))
					if err == nil || err.Error() != c.text {
						t.Errorf("%s: error %v, want %s", c.sql, err, c.text)
						return
					}
				}
				c := datetimeDifferenceCases[(g+i)%len(datetimeDifferenceCases)]
				rows, err := runToError(clashSQL(c.sql))
				if err != nil || rowText(rows) != c.want {
					t.Errorf("%s: got %v %v, want %s", c.sql, rowText(rows), err, c.want)
					return
				}
			}
		}()
	}
	wg.Wait()
}
