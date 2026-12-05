// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const percentileRows = "(VALUES (1,'a',10),(2,'a',20),(3,'b',5),(4,'b',NULL),(5,'b',15)) AS W(id,g,x)"

const percentileNullRows = "(VALUES (1,'a',CAST(NULL AS int)),(2,'a',CAST(NULL AS int)),(3,'b',5),(4,'c',CAST(NULL AS int)),(5,'c',8)) AS N(id,g,x)"

const percentileAllNullRows = "(VALUES (1,'a',CAST(NULL AS int)),(2,'a',CAST(NULL AS int))) AS A(id,g,x)"

func percentileRun(sql string) (rows [][]any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	sql = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(sql, "FROM W", "FROM "+percentileRows), "FROM N", "FROM "+percentileNullRows), "FROM A", "FROM "+percentileAllNullRows)
	return runToError(sql)
}

// Each answer, error number and message is SQL Server 2022's for the same statement over the same rows.

var percentileFractionAnswers = []struct{ sql, want string }{
	{"SELECT id, PERCENTILE_CONT(0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(0.0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(1.0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(-0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(0.25) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|8.75 ; 2|8.75 ; 3|8.75 ; 4|8.75 ; 5|8.75"},
	{"SELECT id, PERCENTILE_CONT(0.75) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|16.25 ; 2|16.25 ; 3|16.25 ; 4|16.25 ; 5|16.25"},
	{"SELECT id, PERCENTILE_CONT(0.3) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|9.5 ; 2|9.5 ; 3|9.5 ; 4|9.5 ; 5|9.5"},
	{"SELECT id, PERCENTILE_CONT(0.6667) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|15.000499999999999 ; 2|15.000499999999999 ; 3|15.000499999999999 ; 4|15.000499999999999 ; 5|15.000499999999999"},
	{"SELECT id, PERCENTILE_CONT('0.5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(N'0.5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT('') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT('1e0') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(' 0.5 ') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(CAST(1 AS bit)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(CAST(0 AS bit)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(CAST(5 AS bit)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(0.25*2) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(ISNULL(NULL, 0.5)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(CAST(0.5 AS real)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(CAST(0.7 AS real)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|15.499999821186066 ; 2|15.499999821186066 ; 3|15.499999821186066 ; 4|15.499999821186066 ; 5|15.499999821186066"},
	{"SELECT id, PERCENTILE_CONT(CAST(0.5 AS money)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(CAST(1 AS tinyint)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(CAST(0 AS bigint)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(ABS(-0.5)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT((SELECT 0.5)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(CASE WHEN 1=1 THEN 0.5 ELSE 7 END) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(1.00000000000000000001) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(CAST(1.0000000000000001 AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(CAST(-0.0 AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(CAST(0.5 AS decimal(3,2))) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(0) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(0) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_CONT(0) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(0) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", "1|NULL ; 2|NULL ; 3|5 ; 4|8 ; 5|8"},
	{"SELECT id, PERCENTILE_CONT(1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_CONT(1) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(1) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_CONT(1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", "1|NULL ; 2|NULL ; 3|5 ; 4|8 ; 5|8"},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|15 ; 2|15 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|15 ; 2|15 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", "1|NULL ; 2|NULL ; 3|5 ; 4|8 ; 5|8"},
	{"SELECT id, PERCENTILE_CONT(0.25) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|7.5 ; 4|7.5 ; 5|7.5"},
	{"SELECT id, PERCENTILE_CONT(0.25) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|17.5 ; 2|17.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"SELECT id, PERCENTILE_CONT(0.25) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", "1|16.25 ; 2|16.25 ; 3|16.25 ; 4|16.25 ; 5|16.25"},
	{"SELECT id, PERCENTILE_CONT(0.25) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", "1|NULL ; 2|NULL ; 3|5 ; 4|8 ; 5|8"},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", "1|NULL ; 2|NULL"},
	{"SELECT id, PERCENTILE_CONT(0) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", "1|NULL ; 2|NULL"},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT TOP 0 id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W", ""},
	{"DECLARE @f float = 0.5; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"DECLARE @f float = 0; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"DECLARE @f float = 1; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"DECLARE @f int = 1; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"DECLARE @f int = 0; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"DECLARE @f varchar(5) = '0.5'; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"DECLARE @f decimal(5,2) = 1.00; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"DECLARE @f real = 0.5; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|12.5 ; 2|12.5 ; 3|12.5 ; 4|12.5 ; 5|12.5"},
	{"DECLARE @f float = 0.4; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|11 ; 2|11 ; 3|11 ; 4|11 ; 5|11"},
	{"DECLARE @f float = 0.5; SELECT id, PERCENTILE_CONT(@f + 0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(0.0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(1.0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(-0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(0.25) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(0.75) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|15 ; 2|15 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_DISC(0.3) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(0.3334) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(0.6667) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|15 ; 2|15 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_DISC('0.5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(N'0.5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC('') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC('1e0') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(' 0.5 ') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(CAST(1 AS bit)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(CAST(0 AS bit)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(CAST(5 AS bit)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(0.25*2) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(ISNULL(NULL, 0.5)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(CAST(0.5 AS real)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(CAST(0.7 AS real)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|15 ; 2|15 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_DISC(CAST(0.5 AS money)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(CAST(1 AS tinyint)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(CAST(0 AS bigint)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(ABS(-0.5)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC((SELECT 0.5)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(CASE WHEN 1=1 THEN 0.5 ELSE 7 END) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(1.00000000000000000001) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(CAST(1.0000000000000001 AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(CAST(-0.0 AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(CAST(0.5 AS decimal(3,2))) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"SELECT id, PERCENTILE_DISC(0) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(0) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_DISC(0) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(0) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", "1|NULL ; 2|NULL ; 3|5 ; 4|8 ; 5|8"},
	{"SELECT id, PERCENTILE_DISC(1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_DISC(1) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(1) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", "1|NULL ; 2|NULL ; 3|5 ; 4|8 ; 5|8"},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", "1|15 ; 2|15 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", "1|NULL ; 2|NULL ; 3|5 ; 4|8 ; 5|8"},
	{"SELECT id, PERCENTILE_DISC(0.25) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|5 ; 4|5 ; 5|5"},
	{"SELECT id, PERCENTILE_DISC(0.25) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|15 ; 4|15 ; 5|15"},
	{"SELECT id, PERCENTILE_DISC(0.25) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_DISC(0.25) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", "1|NULL ; 2|NULL ; 3|5 ; 4|8 ; 5|8"},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", "1|NULL ; 2|NULL"},
	{"SELECT id, PERCENTILE_DISC(0) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", "1|NULL ; 2|NULL"},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE 1 = 0 ORDER BY id", ""},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W WHERE id > 99 ORDER BY id", ""},
	{"SELECT TOP 0 id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W", ""},
	{"DECLARE @f float = 0.5; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"DECLARE @f float = 0; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"DECLARE @f float = 1; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"DECLARE @f int = 1; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"DECLARE @f int = 0; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|5 ; 2|5 ; 3|5 ; 4|5 ; 5|5"},
	{"DECLARE @f varchar(5) = '0.5'; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"DECLARE @f decimal(5,2) = 1.00; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"DECLARE @f real = 0.5; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"DECLARE @f float = 0.4; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|10 ; 2|10 ; 3|10 ; 4|10 ; 5|10"},
	{"DECLARE @f float = 0.5; SELECT id, PERCENTILE_DISC(@f + 0.5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", "1|20 ; 2|20 ; 3|20 ; 4|20 ; 5|20"},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id DESC", "5|10 ; 4|10 ; 3|10 ; 2|15 ; 1|15"},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id DESC", "5|5 ; 4|5 ; 3|5 ; 2|10 ; 1|10"},
}

var percentileFractionErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('-1') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1e300) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-1e300) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(2) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.01) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.5e0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST(5 AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST(2 AS money)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST(1.5 AS decimal(3,2))) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST(2 AS bigint)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1+1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULLIF(1,1)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST(NULL AS int)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST(NULL AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT((SELECT 5)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CASE WHEN 1=1 THEN 5 END) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST(1.0000000000000002 AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST(1.0000001 AS real)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(CAST('1e0' AS varchar(5)) + 1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 245, "Conversion failed when converting the varchar value '1e0' to data type int."},
	{"SELECT id, PERCENTILE_CONT(N'5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = 5; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = -0.1; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = NULL; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f int = 2; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f varchar(5) = '7'; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f decimal(5,2) = 1.01; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f int = -1; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f real = 1.5; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = 0.5; SELECT id, PERCENTILE_CONT(@f + 0.6) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('-1') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1e300) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-1e300) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(2) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.01) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.5e0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST(5 AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST(2 AS money)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST(1.5 AS decimal(3,2))) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST(2 AS bigint)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1+1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULLIF(1,1)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST(NULL AS int)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST(NULL AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC((SELECT 5)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CASE WHEN 1=1 THEN 5 END) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST(1.0000000000000002 AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST(1.0000001 AS real)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(CAST('1e0' AS varchar(5)) + 1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 245, "Conversion failed when converting the varchar value '1e0' to data type int."},
	{"SELECT id, PERCENTILE_DISC(N'5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x DESC) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x DESC) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM (SELECT * FROM W) q ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, COUNT(*) OVER () AS c FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p, CAST(g AS int) AS z FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W WHERE id > 1 ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER () AS a, PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY x) OVER () AS b FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC('5') WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM A ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = 5; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = -0.1; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = NULL; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f int = 2; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f varchar(5) = '7'; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f decimal(5,2) = 1.01; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f int = -1; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f real = 1.5; SELECT id, PERCENTILE_DISC(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = 0.5; SELECT id, PERCENTILE_DISC(@f + 0.6) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1/0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id, PERCENTILE_CONT(CAST('a' AS int)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 245, "Conversion failed when converting the varchar value 'a' to data type int."},
	{"SELECT id, PERCENTILE_CONT(CAST(99999999999 AS int)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT id, PERCENTILE_CONT(5000000000 * 5000000000) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(SQRT(-1)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 3623, "An invalid floating point operation occurred."},
	{"SELECT id, PERCENTILE_CONT(LOG(-1)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 3623, "An invalid floating point operation occurred."},
	{"SELECT id, PERCENTILE_CONT(CAST(5 AS int) / 0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id, PERCENTILE_CONT(1e0 / 0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id, PERCENTILE_CONT('abc') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_CONT(N'abc') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type nvarchar to float."},
	{"SELECT id, PERCENTILE_CONT('$0.5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_CONT(CAST('a' AS char(1))) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_CONT('1e999') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type float."},
	{"SELECT id, PERCENTILE_CONT(N'1e999') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type float."},
	{"SELECT id, PERCENTILE_CONT('0x10') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_CONT(x) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_CONT function must be a constant."},
	{"SELECT id, PERCENTILE_CONT(g) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_CONT function must be a constant."},
	{"SELECT id, PERCENTILE_CONT(ABS(x)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_CONT function must be a constant."},
	{"SELECT id, PERCENTILE_CONT(5 + id) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_CONT function must be a constant."},
	{"SELECT id, PERCENTILE_CONT(CASE WHEN id=1 THEN 0.5 ELSE 0.1 END) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_CONT function must be a constant."},
	{"SELECT id, PERCENTILE_CONT(id/10.0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_CONT function must be a constant."},
	{"SELECT id, PERCENTILE_CONT(CAST(x AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_CONT function must be a constant."},
	{"SELECT id, PERCENTILE_DISC(1/0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id, PERCENTILE_DISC(CAST('a' AS int)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 245, "Conversion failed when converting the varchar value 'a' to data type int."},
	{"SELECT id, PERCENTILE_DISC(CAST(99999999999 AS int)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT id, PERCENTILE_DISC(5000000000 * 5000000000) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(SQRT(-1)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 3623, "An invalid floating point operation occurred."},
	{"SELECT id, PERCENTILE_DISC(LOG(-1)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 3623, "An invalid floating point operation occurred."},
	{"SELECT id, PERCENTILE_DISC(CAST(5 AS int) / 0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id, PERCENTILE_DISC(1e0 / 0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id, PERCENTILE_DISC('abc') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_DISC(N'abc') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type nvarchar to float."},
	{"SELECT id, PERCENTILE_DISC('$0.5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_DISC(CAST('a' AS char(1))) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_DISC('1e999') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type float."},
	{"SELECT id, PERCENTILE_DISC(N'1e999') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type float."},
	{"SELECT id, PERCENTILE_DISC('0x10') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_DISC(x) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_DISC function must be a constant."},
	{"SELECT id, PERCENTILE_DISC(g) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_DISC function must be a constant."},
	{"SELECT id, PERCENTILE_DISC(ABS(x)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_DISC function must be a constant."},
	{"SELECT id, PERCENTILE_DISC(5 + id) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_DISC function must be a constant."},
	{"SELECT id, PERCENTILE_DISC(CASE WHEN id=1 THEN 0.5 ELSE 0.1 END) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_DISC function must be a constant."},
	{"SELECT id, PERCENTILE_DISC(id/10.0) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_DISC function must be a constant."},
	{"SELECT id, PERCENTILE_DISC(CAST(x AS float)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, "Input parameter of PERCENTILE_DISC function must be a constant."},
}

// Each fraction is refused or accepted by SQL Server 2022 in both functions, with and without a partition.

var percentileRefusedFractions = []string{"-1e308", "-1e19", "-9223372036854775808", "-2147483649", "-2147483648", "-2", "-1", "-0.5", "-0.0000001", "-1e-300", "1.0000001", "1.0000000000000002", "1.5", "2", "3", "5", "100", "2147483647", "2147483648", "9223372036854775807", "1e19", "1e308", "CAST(1e38 AS decimal(38,0))", "CAST(-1e38 AS decimal(38,0))", "CAST(99999999999999999999999999999999999999 AS decimal(38,0))", "$5", "CAST(214748.3647 AS smallmoney)", "CAST(5 AS tinyint)", "CAST(5 AS smallint)", "CAST(5 AS real)", "CAST(-5 AS real)"}

var percentileAcceptedFractions = []string{"0", "1e-300", "0.0000001", "0.5", "0.9999999", "0.99999999999999989", "1", "$0.5"}

func TestAPercentileFractionAnswersAsSQLServerDoesIt(t *testing.T) {
	for _, c := range percentileFractionAnswers {
		rows, err := percentileRun(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAPercentileFractionSQLServerRefusesIsRefusedWithItsNumberAndTextBeforeAnyRow(t *testing.T) {
	for _, c := range percentileFractionErrors {
		rows, err := percentileRun(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
		if len(rows) != 0 {
			t.Errorf("%s\n %d rows before the error, want none", c.sql, len(rows))
		}
	}
}

// A fraction is refused with Msg 8727 or answers a value inside the column's range, and never panics.
func TestNoPercentileFractionStopsTheStatementWithAPanic(t *testing.T) {
	run := func(fraction, fn, part string) ([][]any, error) {
		return percentileRun(fmt.Sprintf("SELECT x, %s(%s) WITHIN GROUP (ORDER BY x) OVER (%s) AS p FROM W", fn, fraction, part))
	}
	for _, fn := range []string{"PERCENTILE_CONT", "PERCENTILE_DISC"} {
		for _, part := range []string{"", "PARTITION BY g"} {
			for _, f := range percentileRefusedFractions {
				_, err := run(f, fn, part)
				var num interface{ SQLNumber() int }
				if err == nil || !errors.As(err, &num) || num.SQLNumber() != 8727 {
					t.Errorf("%s(%s) %s: %v, want Msg 8727", fn, f, part, err)
				}
			}
			for _, f := range percentileAcceptedFractions {
				rows, err := run(f, fn, part)
				if err != nil {
					t.Errorf("%s(%s) %s: %v", fn, f, part, err)
					continue
				}
				for _, r := range rows {
					if p, perr := strconv.ParseFloat(cell(r[1]), 64); r[1] != nil && (perr != nil || p < 5 || p > 20) {
						t.Errorf("%s(%s) %s: answered %v, want a value from 5 to 20", fn, f, part, r)
					}
				}
			}
		}
	}
}

func TestPercentileFractionsAnswerTheSameFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				c := percentileFractionAnswers[(g*40+i)%len(percentileFractionAnswers)]
				rows, err := percentileRun(c.sql)
				if err != nil || rowText(rows) != c.want {
					t.Errorf("%s: %v %s, want %s", c.sql, err, rowText(rows), c.want)
					return
				}
				e := percentileFractionErrors[(g*40+i)%len(percentileFractionErrors)]
				if _, err := percentileRun(e.sql); err == nil || err.Error() != e.text {
					t.Errorf("%s: %v, want %s", e.sql, err, e.text)
					return
				}
			}
		}()
	}
	wg.Wait()
}
