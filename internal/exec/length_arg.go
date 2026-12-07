// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// rowError is an error a statement raises for one row, which a source read again for the rows its filters keep may not raise.
type rowError struct{ error }

func (e rowError) Unwrap() error { return e.error }
func (rowError) RowError()       {}

// lengthPos is the place of the length argument of LEFT, RIGHT and SUBSTRING.
func lengthPos(ve *tds.ValueExpr) (int, bool) {
	switch {
	case (ve.Func == "LEFT" || ve.Func == "RIGHT") && len(ve.Args) == 2:
		return 1, true
	case ve.Func == "SUBSTRING" && len(ve.Args) == 3:
		return 2, true
	}
	return 0, false
}

// writtenConstant is whether ve is made of what the statement wrote: a variable reaches the engine as the cast of its value, a sub-select as a typed literal, and a CASE may read either.
func writtenConstant(ve *tds.ValueExpr) bool {
	if ve == nil {
		return true
	}
	switch ve.Kind {
	case tds.ValCast, tds.ValCase:
		return false
	case tds.ValLit:
		return ve.LitType == nil
	}
	for _, c := range append([]*tds.ValueExpr{ve.Left, ve.Right}, ve.Args...) {
		if !writtenConstant(c) {
			return false
		}
	}
	return true
}

// foldedInt is the value of a length SQL Server folds at compile: an int of constants joined by the operators and functions it folds, which no variable, column or sub-select takes part in; 0 for any other.
func foldedInt(ve *tds.ValueExpr, env *Env) int64 {
	if !writtenConstant(ve) || !isConstOrderExpr(ve, env) {
		return 0
	}
	v, _ := evalValue(map[string]int{}, nil, ve, env) // a constant that fails has no value and is read per row
	n, _ := v.(int64)
	return n
}

// lengthClash is error 536 for a length below 0 that SQL Server folds at compile: it stops the statement whether or not a row reaches the call. A first argument that is a max type is no such call; its length is read per row.
func lengthClash(ve *tds.ValueExpr, env *Env) error {
	pos, ok := lengthPos(ve)
	if !ok || isMaxValue(ve.Args[0], env.typeOf(ve.Args[0])) {
		return nil
	}
	if foldedInt(ve.Args[pos], env) < 0 {
		return &sqlError{536, "Invalid length parameter passed to the " + strings.ToLower(ve.Func) + " function."}
	}
	return nil
}

// lengthArgError reads the length argument of LEFT, RIGHT and SUBSTRING as an int, the way SQL Server converts it, and stops at a length below 0 where the text and the start are not NULL: error 537 for LEFT and SUBSTRING, 536 for RIGHT, under the state its first argument's type gives. A NULL length, text or start answers NULL; any other call is left alone.
func lengthArgError(ve *tds.ValueExpr, args []any, env *Env) error {
	pos, ok := lengthPos(ve)
	if !ok {
		return nil
	}
	if _, whole := args[pos].(int64); !whole {
		n, err := chooseIndex(ve.Args[pos], args[pos], env)
		if err != nil {
			return err
		}
		args[pos] = n
	}
	if n, whole := args[pos].(int64); !whole || n >= 0 {
		return nil
	}
	for _, a := range args[:pos] {
		if a == nil {
			return nil
		}
	}
	big := isMaxValue(ve.Args[0], env.typeOf(ve.Args[0]))
	if ve.Func == "RIGHT" {
		err := error(rowError{&sqlError{536, "Invalid length parameter passed to the RIGHT function."}})
		if big {
			err = withState(err, 5)
		}
		return err
	}
	err := error(rowError{&sqlError{537, "Invalid length parameter passed to the LEFT or SUBSTRING function."}})
	if big {
		err = withState(err, 3)
	}
	return err
}
