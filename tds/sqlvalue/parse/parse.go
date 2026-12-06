// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package parse reads a text as PARSE and TRY_PARSE of SQL Server 2022 do: a number or a date spelled by the layouts of a culture.
package parse

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
)

// SmalldateMessage is the text of error 6521, which SQL Server raises from PARSE and TRY_PARSE of a date outside a smalldatetime.
const SmalldateMessage = exec.ParseSmalldateMessage

// Target says PARSE reads a text as the type: tinyint, smallint, int, bigint, decimal, numeric, float, real, money, smallmoney, date, time, datetime, smalldatetime, datetime2 and datetimeoffset (the base name, in any case).
func Target(name string) bool { return exec.ParseTarget(name) }

// Culture says SQL Server has data for the culture name; "" is no culture (a PARSE with no USING reads en-US, which Text takes as "").
func Culture(name string) bool {
	_, ok := culture.Lookup(name)
	return ok
}

// Text is the text CAST of the type target reads for what s spells under the culture name ("" is en-US): the plain number or the ISO date of the type. ok is false where the text is no value of the type in that culture, where PARSE is error 9819 and TRY_PARSE NULL, and for a culture that does not exist (Culture says so first).
func Text(target, s, name string) (text string, ok bool) {
	c := culture.Default()
	if name != "" {
		var found bool
		if c, found = culture.Lookup(name); !found {
			return "", false
		}
	}
	return exec.ParseReading(strings.ToUpper(target), s, c)
}

// PastSmallDate says the text Text answered for a smalldatetime is a date outside the type, which is error 6521 (SmalldateMessage) even for TRY_PARSE.
func PastSmallDate(text string) bool { return exec.ParsePastSmallDate(text) }
