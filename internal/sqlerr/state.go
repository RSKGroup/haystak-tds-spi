// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package sqlerr holds the class and the state SQL Server sends with each error number the gateway raises.
package sqlerr

import (
	"errors"
	"strings"
)

// SQL Server sends class 11 for an object a DROP names that is not there, class 15 for the errors it finds while it reads a statement (syntax, a function it does not know or gives the wrong arguments, a window or a float literal) and class 16 for the rest; the state is which place in the server raised the error, and the gateway reads it from the number and the message.

var class15 = map[int]bool{
	102: true, 105: true, 113: true, 130: true, 131: true, 134: true, 144: true, 147: true, 155: true, 156: true, 168: true, 174: true, 189: true, 195: true,
	107: true, 117: true, 119: true, 166: true, 137: true, 145: true, 1001: true, 1007: true, 1023: true, 1033: true, 1038: true, 1060: true, 1062: true, 4108: true, 4109: true, 4112: true, 4116: true, 4145: true,
	10702: true, 10742: true, 10743: true, 10752: true, 10753: true, 10756: true, 10758: true, 10759: true, 10761: true,
	1015: true, 1046: true, 1087: true, 6859: true, 319: true, 321: true, 1047: true, 1065: true, 1069: true, 4102: true, 4140: true, 10724: true, 10745: true,
	109: true, 110: true, 120: true, 121: true, 153: true, 159: true, 173: true, 177: true, 183: true, 1057: true, 10705: true, 35336: true,
}

var class14 = map[int]bool{2601: true, 2627: true}

var class11 = map[int]bool{3701: true, 15409: true}

var numberState = map[int]uint8{
	137: 2, 195: 10, 201: 4, 266: 2, 206: 2, 234: 2, 235: 0, 242: 3, 257: 3, 260: 3, 292: 2, 293: 0, 294: 0, 295: 3, 313: 2, 447: 0, 468: 9, 515: 2, 535: 0, 537: 2, 547: 0, 628: 0,
	1002: 2, 1038: 5, 1087: 2, 2705: 3, 3701: 5, 6521: 2, 8110: 0, 8114: 5, 8144: 2, 6846: 4, 8152: 14, 8169: 2, 8170: 2, 10752: 3, 10753: 3, 10761: 2,
	173: 13, 483: 2, 1088: 12, 1750: 0, 1752: 0, 1779: 0, 1902: 3, 1909: 2, 2715: 6, 2744: 2, 3727: 0, 4916: 0, 4917: 0, 4922: 9, 7999: 9, 8147: 2, 8166: 0, 8168: 0,
}

var (
	state220 = map[string]uint8{"tinyint": 2, "smallint": 1, "smallmoney": 3}
	state232 = map[string]uint8{"int": 3, "tinyint": 1}
	state237 = map[string]uint8{"int": 1, "smallint": 2, "tinyint": 3, "smallmoney": 3}
	state289 = map[string]uint8{"date": 1, "time": 2, "datetime": 3, "smalldatetime": 4, "datetime2": 5, "datetimeoffset": 6}
	state536 = map[string]uint8{"left": 6, "right": 6, "substring": 8, "RIGHT": 2}
)

// lastWord is the word after the last occurrence of marker in msg, up to a comma, a full stop or the end.
func lastWord(msg, marker string) string {
	i := strings.LastIndex(msg, marker)
	if i < 0 {
		return ""
	}
	w := msg[i+len(marker):]
	if j := strings.IndexAny(w, ",. "); j >= 0 {
		w = w[:j]
	}
	return w
}

func stateOr(m map[string]uint8, key string, def uint8) uint8 {
	if s, ok := m[key]; ok {
		return s
	}
	return def
}

// overflowState is the state of error 8115: the type the value came from (a number of an unknown type is the expression) and the type it went to.
func overflowState(msg string) uint8 {
	const head = "Arithmetic overflow error converting "
	rest, ok := strings.CutPrefix(msg, head)
	if !ok {
		return 1
	}
	from, to, ok := strings.Cut(rest, " to data type ")
	if !ok {
		return 1
	}
	to = strings.TrimSuffix(to, ".")
	switch {
	case from == "expression":
		return 2
	case to == "numeric":
		switch from {
		case "float", "real", "varbinary":
			return 6
		}
		return 8
	case to == "money" || to == "smallmoney":
		return 4
	case to == "varchar" || to == "char" || to == "nvarchar" || to == "nchar":
		return 5
	}
	return 2
}

var (
	addState   = map[string]uint8{"date": 1, "datetime": 0, "datetime2": 2, "datetimeoffset": 2, "smalldatetime": 3, "time": 1}
	partState  = map[string]uint8{"date": 2, "time": 3}
	nameState  = map[string]uint8{"date": 4, "time": 5}
	truncState = map[string]uint8{"date": 10, "datetime": 9, "datetime2": 11, "datetimeoffset": 11, "smalldatetime": 8, "time": 10}
)

// datePartState is the state of error 9810, which depends on the function, the type of the date and the part: the three of them are in the message.
func datePartState(msg string) uint8 {
	rest, ok := strings.CutPrefix(msg, "The datepart ")
	if !ok {
		return 1
	}
	part, rest, ok := strings.Cut(rest, " is not supported by date function ")
	if !ok {
		return 1
	}
	fn, typ, ok := strings.Cut(rest, " for data type ")
	if !ok {
		return 1
	}
	typ = strings.TrimSuffix(typ, ".")
	switch fn {
	case "dateadd":
		if typ == "date" && part == "iso_week" {
			return 2
		}
		return stateOr(addState, typ, 1)
	case "datepart":
		return stateOr(partState, typ, 6)
	case "datename":
		return stateOr(nameState, typ, 7)
	case "datetrunc":
		if part == "weekday" && typ == "date" || typ == "time" && (part == "millisecond" || part == "microsecond" || part == "nanosecond") {
			return 11
		}
		return stateOr(truncState, typ, 1)
	}
	return 1
}

func messageState(number int, msg string) uint8 {
	switch number {
	case 9810:
		return datePartState(msg)
	case 220:
		return stateOr(state220, lastWord(strings.SplitN(msg, ",", 2)[0], "for data type "), 1)
	case 232:
		return stateOr(state232, lastWord(strings.SplitN(msg, ",", 2)[0], "for type "), 2)
	case 237:
		return stateOr(state237, lastWord(msg, " to "), 1)
	case 244:
		switch {
		case strings.Contains(msg, "INT2"):
			return 2
		}
		return 1
	case 289:
		return stateOr(state289, lastWord(msg, "data type "), 1)
	case 536:
		return stateOr(state536, lastWord(msg, "to the "), 1)
	case 8115:
		return overflowState(msg)
	case 8171:
		if strings.Contains(msg, "'noexpand'") {
			return 2
		}
	case 131: // the size of a column is state 2, of a type (a variable, a CAST) state 3
		if strings.Contains(msg, "given to the column") {
			return 2
		}
		return 3
	}
	if s, ok := numberState[number]; ok {
		return s
	}
	return 1
}

// ClassState is the class (the severity) and the state an error goes out under; an error that knows its own state names it with SQLState and its own class with SQLClass.
func ClassState(err error, number int, msg string) (class, state uint8) {
	class = 16
	switch {
	case class15[number]:
		class = 15
	case class14[number]:
		class = 14
	case class11[number]:
		class = 11
	}
	state = 1
	if number > 0 {
		state = messageState(number, msg)
	}
	var own interface{ SQLState() uint8 }
	if errors.As(err, &own) {
		state = own.SQLState()
	}
	var sev interface{ SQLClass() uint8 }
	if errors.As(err, &sev) {
		class = sev.SQLClass()
	}
	return class, state
}
