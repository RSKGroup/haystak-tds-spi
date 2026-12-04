// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package funcs implements SQL Server scalar/system functions the expression evaluator can't infer
// generically — catalog and metadata functions like DB_ID, HAS_DBACCESS, SCHEMA_NAME, QUOTENAME.
//
// To add a function: register it from the relevant group file's init (catalog.go, and future
// string.go / datetime.go / security.go as groups grow). The evaluator calls Eval for any function
// it doesn't handle itself, so registration is the whole ritual — no engine changes.
package functions

import (
	"sort"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// registry maps an upper-cased function name to its implementation.
var registry = map[string]func([]any) any{}

func register(name string, fn func([]any) any) { registry[strings.ToUpper(name)] = fn }

// RegisteredNames returns every registered function name, upper-cased and sorted.
func RegisteredNames() []string {
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Has reports whether name is a registered function.
func Has(name string) bool {
	_, ok := registry[strings.ToUpper(name)]
	return ok
}

// Eval evaluates a registered function; ok is false when the name isn't one of ours.
func Eval(name string, args []any) (any, bool) {
	if fn, ok := registry[strings.ToUpper(name)]; ok {
		return fn(args), true
	}
	return nil, false
}

// argStr returns the i-th argument as a string, or "" if absent/NULL.
func argStr(a []any, i int) string {
	if i < len(a) && a[i] != nil {
		return toStr(a[i])
	}
	return ""
}

func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// textOrNull reads the i-th argument as the text SQL Server converts it to; ok is false for NULL.
func textOrNull(a []any, i int) (string, bool) {
	if i >= len(a) {
		return "", false
	}
	switch v := a[i].(type) {
	case nil:
		return "", false
	case string:
		return v, true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int:
		return strconv.Itoa(v), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case sqlvalue.Decimal:
		return v.String(), true
	case bool:
		if v {
			return "1", true
		}
		return "0", true
	}
	return "", true
}

// textFn applies a text function to the first argument, NULL for NULL.
func textFn(a []any, f func(string) string) any {
	if s, ok := textOrNull(a, 0); ok {
		return f(s)
	}
	return nil
}

// raised is a function's answer that stops the statement with a SQL Server error of this number; the evaluator returns it as the error.
type raised struct {
	number int
	text   string
}

func (e *raised) Error() string  { return e.text }
func (e *raised) SQLNumber() int { return e.number }
