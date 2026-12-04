// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// windowError is an error SQL Server raises when it binds a window function, with the number it gives it.
type windowError struct {
	number int
	msg    string
}

func (e *windowError) Error() string  { return e.msg }
func (e *windowError) SQLNumber() int { return e.number }

// noFrameFuncs are the window functions that take no ROWS or RANGE clause.
var noFrameFuncs = map[string]bool{"ROW_NUMBER": true, "RANK": true, "DENSE_RANK": true, "NTILE": true, "PERCENT_RANK": true, "CUME_DIST": true, "LAG": true, "LEAD": true, "PERCENTILE_CONT": true, "PERCENTILE_DISC": true}

// orderedFuncs are the window functions that need an ORDER BY in their OVER.
var orderedFuncs = map[string]bool{"ROW_NUMBER": true, "RANK": true, "DENSE_RANK": true, "NTILE": true, "PERCENT_RANK": true, "CUME_DIST": true, "LAG": true, "LEAD": true, "FIRST_VALUE": true, "LAST_VALUE": true}

func (p *parser) holdBindErr(err error) {
	if p.bindErr == nil {
		p.bindErr = err
	}
}

// checkWindow keeps the first error SQL Server finds in a window function once it has parsed: a frame on a function that takes none, a missing ORDER BY, an ORDER BY an ordered-set function does not take, a frame with no ORDER BY, and a frame that is not valid. name is the function as the statement wrote it, which the messages repeat.
func (p *parser) checkWindow(name string, w *tds.WindowSpec) {
	if err := windowArity(name, w); err != nil {
		p.holdBindErr(err)
		return
	}
	switch {
	case w.Frame != nil && noFrameFuncs[w.Func]:
		p.holdBindErr(&windowError{10752, "The function '" + name + "' may not have a window frame."})
	case orderedFuncs[w.Func] && len(w.OrderBy) == 0:
		p.holdBindErr(&windowError{4112, "The function '" + name + "' must have an OVER clause with ORDER BY."})
	case (w.Func == "PERCENTILE_CONT" || w.Func == "PERCENTILE_DISC") && len(w.OrderBy) > 0:
		p.holdBindErr(&windowError{10758, "The function '" + name + "' may not have ORDER BY in OVER clause."})
	case w.Frame != nil && len(w.OrderBy) == 0:
		p.holdBindErr(&windowError{10756, "Window frame with ROWS or RANGE must have an ORDER BY clause."})
	}
	if w.Frame != nil && p.frameErr == nil {
		p.frameErr = frameError(w.Frame)
	}
}

// frameError is SQL Server's error for a frame whose start lies after its end by kind (4193), or a RANGE frame with a number of rows (4194).
func frameError(f *tds.WindowFrame) error {
	s, e := f.Start.Kind, f.End.Kind
	var form string
	switch {
	case s == tds.FrameFollowing && e == tds.FramePreceding:
		form = "BETWEEN ... FOLLOWING AND ... PRECEDING"
	case s == tds.FrameFollowing && e == tds.FrameCurrentRow:
		form = "BETWEEN ... FOLLOWING AND CURRENT ROW"
	case s == tds.FrameCurrentRow && e == tds.FramePreceding:
		form = "BETWEEN CURRENT ROW AND ... PRECEDING"
	}
	if form != "" {
		return &windowError{4193, "'" + form + "' is not a valid window frame and cannot be used with the OVER clause."}
	}
	if !f.Rows && (s == tds.FramePreceding || s == tds.FrameFollowing || e == tds.FramePreceding || e == tds.FrameFollowing) {
		return &windowError{4194, "RANGE is only supported with UNBOUNDED and CURRENT ROW window frame delimiters."}
	}
	return nil
}

// windowArity is the error for a window function given the wrong count of arguments (Msg 4114, 10755 or 174), and for a column in the one argument of NTILE (Msg 4195).
func windowArity(name string, w *tds.WindowSpec) error {
	n := len(w.Args)
	if !windowFuncNames[w.Func] {
		return &windowError{4113, "The function '" + name + "' is not a valid windowing function, and cannot be used with the OVER clause."}
	}
	switch w.Func {
	case "ROW_NUMBER", "RANK", "DENSE_RANK", "CUME_DIST", "PERCENT_RANK":
		if n != 0 {
			return &windowError{4114, "The function '" + name + "' takes exactly 0 argument(s)."}
		}
	case "NTILE":
		if n != 1 {
			return &windowError{4114, "The function '" + name + "' takes exactly 1 argument(s)."}
		}
		if a := w.Args[0]; a.Kind == tds.ValCol && a.Col != "*" {
			return &windowError{4195, "The reference to column \"" + a.Col + "\" is not allowed in an argument to the " + name + " function. Only references to columns at an outer scope or standalone expressions and subqueries are allowed here."}
		}
	case "LAG", "LEAD":
		if n < 1 || n > 3 {
			return &windowError{10755, "The function '" + name + "' takes between 1 and 3 arguments."}
		}
	case "FIRST_VALUE", "LAST_VALUE":
		if n != 1 {
			return &windowError{174, "The " + name + " function requires 1 argument(s)."}
		}
	}
	return nil
}
