// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// procError is an error a catalog procedure raises under SQL Server's number and state.
type procError struct {
	number int
	state  uint8
	msg    string
}

func (e *procError) Error() string   { return e.msg }
func (e *procError) SQLNumber() int  { return e.number }
func (e *procError) SQLState() uint8 { return e.state }

// procSig is the parameter list of a built-in catalog procedure, in the order SQL Server declares it.
type procSig struct {
	name     string
	params   []string
	required string
}

// boundArgs are the arguments of one call, by lower-cased parameter name; a parameter the call left out is not in the map, a NULL is a nil value.
type boundArgs map[string]any

func (a boundArgs) val(name string) (any, bool) {
	v, ok := a[strings.ToLower(name)]
	return v, ok
}

// text is a parameter's text, and whether it is NULL (left out, or given as NULL).
func (a boundArgs) text(name string) (string, bool) {
	v, _ := a.val(name)
	if v == nil {
		return "", true
	}
	return str(v), false
}

// textOr is a parameter's text, def when the call left it out; a NULL given is NULL.
func (a boundArgs) textOr(name, def string) (string, bool) {
	v, ok := a.val(name)
	if !ok {
		return def, false
	}
	if v == nil {
		return "", true
	}
	return str(v), false
}

// bindProcArgs matches a call's arguments to the procedure's parameters as SQL Server does: positional ones first and then named ones, no name twice, none beyond the list, and the required one given.
func bindProcArgs(sig procSig, args []procArg) (boundArgs, error) {
	out := boundArgs{}
	named := false
	if len(sig.params) == 0 && len(args) > 0 {
		return nil, &procError{8146, 2, fmt.Sprintf("Procedure %s has no parameters and arguments were supplied.", sig.name)}
	}
	for i, a := range args {
		var key string
		if a.name == "" {
			if named {
				return nil, &procError{119, 1, fmt.Sprintf("Must pass parameter number %d and subsequent parameters as '@name = value'. After the form '@name = value' has been used, all subsequent parameters must be passed in the form '@name = value'.", i+1)}
			}
			if i >= len(sig.params) {
				return nil, &procError{8144, 2, fmt.Sprintf("Procedure or function %s has too many arguments specified.", sig.name)}
			}
			key = strings.ToLower(sig.params[i])
		} else {
			named = true
			key = strings.ToLower(a.name)
			known := false
			for _, p := range sig.params {
				known = known || strings.ToLower(p) == key
			}
			if !known {
				return nil, &procError{8145, 1, fmt.Sprintf("%s is not a parameter for procedure %s.", a.name, sig.name)}
			}
		}
		if _, dup := out[key]; dup {
			return nil, &procError{8143, 1, fmt.Sprintf("Parameter '%s' was supplied multiple times.", declaredParam(sig, key))}
		}
		out[key] = a.val
	}
	if sig.required != "" {
		if _, ok := out[strings.ToLower(sig.required)]; !ok {
			return nil, &procError{201, 4, fmt.Sprintf("Procedure or function '%s' expects parameter '%s', which was not supplied.", sig.name, sig.required)}
		}
	}
	return out, nil
}

func declaredParam(sig procSig, key string) string {
	for _, p := range sig.params {
		if strings.ToLower(p) == key {
			return p
		}
	}
	return key
}

// flag reads a bit parameter: left out or NULL is def, a number is whether it is not zero, a text that is no number is SQL Server's conversion error.
func (a boundArgs) flag(name string, def bool) (bool, error) {
	v, ok := a.val(name)
	if !ok || v == nil {
		return def, nil
	}
	switch x := v.(type) {
	case int64:
		return x != 0, nil
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return f != 0, nil
		}
	}
	return false, &procError{8114, 5, "Error converting data type nvarchar to bit."}
}

// integer reads an int parameter: left out or NULL is def.
func (a boundArgs) integer(name string, def int64) (int64, error) {
	v, ok := a.val(name)
	if !ok || v == nil {
		return def, nil
	}
	switch x := v.(type) {
	case int64:
		return x, nil
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return int64(f), nil
		}
	}
	return 0, &procError{8114, 5, "Error converting data type nvarchar to int."}
}

// convertInt reads a parameter of the integer type typ (its range lo to hi) as SQL Server converts what a call passes: left out is def, NULL is NULL, a number or a text of one is that number (a decimal is cut toward zero), and a text that is no number or a number past the range is the conversion error of the type. The call's own type is guessed from its value: a whole number is an int when it fits one and a numeric when not, a text is a varchar.
func (a boundArgs) convertInt(name string, def int64, typ string, lo, hi int64) (v int64, null bool, err error) {
	raw, ok := a.val(name)
	if !ok {
		return def, false, nil
	}
	if raw == nil {
		return 0, true, nil
	}
	fail := func(from string) (int64, bool, error) {
		return 0, false, &procError{8114, 1, fmt.Sprintf("Error converting data type %s to %s.", from, typ)}
	}
	whole := func(n int64, from string) (int64, bool, error) {
		if n < lo || n > hi {
			if from == "int" && (n < math.MinInt32 || n > math.MaxInt32) {
				from = "numeric"
			}
			return fail(from)
		}
		return n, false, nil
	}
	switch x := raw.(type) {
	case int64:
		return whole(x, "int")
	case string:
		text := strings.TrimSpace(x)
		if n, perr := strconv.ParseInt(text, 10, 64); perr == nil {
			return whole(n, "varchar")
		}
		if len(text) > 2 && (text[:2] == "0x" || text[:2] == "0X") {
			if n, perr := strconv.ParseInt(text[2:], 16, 64); perr == nil {
				return whole(n, "int")
			}
		}
		if f, perr := strconv.ParseFloat(text, 64); perr == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			from := "numeric"
			if strings.ContainsAny(text, "eE") {
				from = "float"
			}
			if f < float64(lo)-1 || f > float64(hi)+1 {
				return fail(from)
			}
			return whole(int64(f), from)
		}
	}
	return fail("varchar")
}

type qualifierKind int

const (
	qualAbsent qualifierKind = iota
	qualEmpty
	qualMatch
	qualWrong
)

// dbQualifierOf says what a database-name argument is against the session's database: left out or NULL, the empty text, the session's database (any case), or another one.
func dbQualifierOf(ctx context.Context, v any) qualifierKind {
	if v == nil {
		return qualAbsent
	}
	s := strings.TrimRight(str(v), " ")
	switch db := currentDB(ctx); {
	case s == "":
		return qualEmpty
	case db == "" || strings.EqualFold(s, db):
		return qualMatch
	}
	return qualWrong
}

var errWrongDatabase = &procError{15250, 1, "The database name component of the object qualifier must be the name of the current database."}

// invalidArg is SQL Server's refusal of a value a parameter does not take: allowed names the values it takes, quoted.
func invalidArg(param, allowed string) *procError {
	return &procError{15251, 1, fmt.Sprintf("Invalid '%s' specified. It must be %s.", param, allowed)}
}

// nameMatches is whether a name is the one a procedure's argument names: by LIKE when the call reads patterns, else equal; the argument's trailing spaces do not count.
func nameMatches(name, arg string, pattern bool) bool {
	arg = strings.TrimRight(arg, " ")
	if pattern {
		return exec.Like(name, arg)
	}
	return strings.EqualFold(name, arg)
}

// shapeCol is a column of a catalog procedure's answer, of the type SQL Server declares.
func shapeCol(name string, k types.Kind, nullable bool) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: k, Nullable: nullable}}
}
