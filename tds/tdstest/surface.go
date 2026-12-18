// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// P is a predicate cell: a Case.Want entry of type P passes when it returns true for the actual cell.
type P func(any) bool

// checkFn is a whole-result-set assertion for catalog and shape cases.
type checkFn func(tb testing.TB, cols []catalog.Column, data [][]any)

// Case is one surface entry: a statement, plus either an exact single-row Want or a Check. Element is
// the namespaced wired element it proves (e.g. "func:UPPER"); the completeness gate keys off it.
type Case struct {
	Element   string
	Name      string
	SQL       string
	Want      []any
	Check     checkFn
	WantError string // when set, the statement must fail with an error that contains it
}

// RunSurface runs the cross-backend surface suite against b, one subtest per Case.
func RunSurface(t *testing.T, b tds.Backend) {
	t.Helper()
	for _, c := range allCases() {
		c := c
		name := c.Name
		if name == "" {
			name = c.Element
		}
		t.Run(name, func(t *testing.T) { c.run(t, b) })
	}
}

// RunSurfaceBare runs the surface suite against a backend that holds only its own tables, not the
// reference fixtures the in-memory example carries; it skips the cases listed in needsFixtures.
func RunSurfaceBare(t *testing.T, b tds.Backend) {
	t.Helper()
	for _, c := range allCases() {
		c := c
		name := c.Name
		if name == "" {
			name = c.Element
		}
		t.Run(name, func(t *testing.T) {
			if needsFixtures[name] {
				t.Skip("reads reference tables a bare backend does not hold")
			}
			c.run(t, b)
		})
	}
}

// allCases aggregates every per-area surface table. Each new function/view/proc adds its case here.
func allCases() []Case {
	var all []Case
	for _, group := range [][]Case{
		stringCases, mathCases, datetimeCases, logicalCases, jsonCases, cryptoCases,
		metadataCases, securityCases, systemCases, conversionCases, aggregateCases,
		formatCases, windowCases, tvfCases, sysviewCases, infoschemaCases, procCases, languageCases, moneyCases, binaryCases,
	} {
		all = append(all, group...)
	}
	return all
}

func (c Case) run(t *testing.T, b tds.Backend) {
	t.Helper()
	if c.WantError != "" {
		if err := queryError(b, c.SQL); err == nil || !strings.Contains(err.Error(), c.WantError) {
			t.Fatalf("%s: error %v, want one that contains %q", c.SQL, err, c.WantError)
		}
		return
	}
	rs, err := engine.Query(context.Background(), b, c.SQL)
	if err != nil {
		t.Fatalf("%s: query error: %v", c.SQL, err)
	}
	cols, data := drainRows(t, c.SQL, rs)
	if c.Check != nil {
		c.Check(t, cols, data)
		return
	}
	if len(data) != 1 {
		t.Fatalf("%s: got %d rows, want exactly 1", c.SQL, len(data))
	}
	row := data[0]
	if len(row) != len(c.Want) {
		t.Fatalf("%s: got %d columns, want %d", c.SQL, len(row), len(c.Want))
	}
	for i, w := range c.Want {
		if !cellEq(row[i], w) {
			t.Errorf("%s: col %d = %#v, want %s", c.SQL, i, row[i], wantDesc(w))
		}
	}
}

// queryError runs sql to its last row and returns the first error, from the statement or from a row.
func queryError(b tds.Backend, sql string) error {
	rs, err := engine.Query(context.Background(), b, sql)
	if err != nil {
		return err
	}
	if rs == nil {
		return nil
	}
	defer rs.Close()
	for rs.Next() {
		if _, err := rs.Values(); err != nil {
			return err
		}
	}
	return rs.Err()
}

func drainRows(t *testing.T, sql string, rs tds.Rows) ([]catalog.Column, [][]any) {
	t.Helper()
	if rs == nil {
		return nil, nil
	}
	defer rs.Close()
	cols := rs.Columns()
	var data [][]any
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			t.Fatalf("%s: row values: %v", sql, err)
		}
		data = append(data, v)
	}
	if err := rs.Err(); err != nil {
		t.Fatalf("%s: rows err: %v", sql, err)
	}
	return cols, data
}

func cellEq(got, want any) bool {
	switch w := want.(type) {
	case P:
		return w(got)
	case []byte:
		gb, ok := got.([]byte)
		return ok && bytes.Equal(gb, w)
	default:
		return fmt.Sprintf("%v", got) == fmt.Sprintf("%v", want)
	}
}

func wantDesc(want any) string {
	if _, ok := want.(P); ok {
		return "(predicate)"
	}
	return fmt.Sprintf("%v", want)
}

// Predicate cells for non-deterministic or representation-sensitive results.

func notNull(v any) bool { return v != nil }

func isNull(v any) bool { return v == nil }

func dateIs(y int, m time.Month, d int) P {
	return func(v any) bool {
		t, ok := v.(time.Time)
		return ok && t.Year() == y && t.Month() == m && t.Day() == d && t.Hour() == 0 && t.Minute() == 0
	}
}

func isGUID(v any) bool {
	s, ok := v.(string)
	return ok && len(s) == 36 && strings.Count(s, "-") == 4
}

func contains(sub string) P {
	return func(v any) bool { return v != nil && strings.Contains(fmt.Sprintf("%v", v), sub) }
}

func approx(want float64) P {
	return func(v any) bool {
		f, ok := toFloat(v)
		return ok && math.Abs(f-want) < 1e-9
	}
}

func inRange(lo, hi float64) P {
	return func(v any) bool {
		f, ok := toFloat(v)
		return ok && f >= lo && f <= hi
	}
}

func bytesLen(n int) P {
	return func(v any) bool {
		b, ok := v.([]byte)
		return ok && len(b) == n
	}
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case sqlvalue.Decimal:
		return n.Float64(), true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(n, 64)
		return f, err == nil
	}
	return 0, false
}

// Check builders for catalog and shape cases.

func checks(fns ...checkFn) checkFn {
	return func(tb testing.TB, cols []catalog.Column, data [][]any) {
		for _, f := range fns {
			f(tb, cols, data)
		}
	}
}

// wantCols asserts every named column is present (case-insensitive, schema/alias-stripped).
func wantCols(names ...string) checkFn {
	return func(tb testing.TB, cols []catalog.Column, _ [][]any) {
		have := map[string]bool{}
		for _, c := range cols {
			have[strings.ToLower(bareName(c.Name))] = true
		}
		for _, n := range names {
			if !have[strings.ToLower(n)] {
				tb.Errorf("missing column %q; have %v", n, colNames(cols))
			}
		}
	}
}

// wantNames asserts the result's column names, in order and exactly; an unnamed column is "".
func wantNames(names ...string) checkFn {
	return func(tb testing.TB, cols []catalog.Column, _ [][]any) {
		if len(cols) != len(names) {
			tb.Errorf("columns %v, want %v", colNames(cols), names)
			return
		}
		for i, c := range cols {
			if c.Name != names[i] {
				tb.Errorf("columns %q, want %q", colNames(cols), names)
				return
			}
		}
	}
}

// wantDecimal asserts the first column is a decimal of this precision and scale: the type a BI client reads for a decimal expression or aggregate.
func wantDecimal(prec, scale int) checkFn {
	return func(tb testing.TB, cols []catalog.Column, _ [][]any) {
		tb.Helper()
		if len(cols) == 0 {
			tb.Fatalf("no columns")
		}
		if got := cols[0].Type; got.Kind != types.Decimal || got.Precision != prec || got.Scale != scale {
			tb.Errorf("column type = kind %v (%d,%d), want decimal (%d,%d)", got.Kind, got.Precision, got.Scale, prec, scale)
		}
	}
}

// wantMoney asserts the first column is a money (precision 19) or a smallmoney (precision 10) of 4 decimals: the type a BI client reads as MONEY or SMALLMONEY.
func wantMoney(name string) checkFn {
	prec := 19
	if name == "smallmoney" {
		prec = 10
	}
	return func(tb testing.TB, cols []catalog.Column, _ [][]any) {
		tb.Helper()
		if len(cols) == 0 {
			tb.Fatalf("no columns")
		}
		if got := cols[0].Type; got.Kind != types.Decimal || !strings.EqualFold(got.Name, name) || got.Precision != prec || got.Scale != 4 {
			tb.Errorf("column type = kind %v name %q (%d,%d), want %s (%d,4)", got.Kind, got.Name, got.Precision, got.Scale, name, prec)
		}
	}
}

// wantDecimalWindow asserts the second column is a decimal of this precision and scale and its last row reads want.
func wantDecimalWindow(want string, prec, scale int) checkFn {
	return func(tb testing.TB, cols []catalog.Column, data [][]any) {
		tb.Helper()
		if len(cols) < 2 || len(data) == 0 {
			tb.Fatalf("got %d columns and %d rows, want a window column", len(cols), len(data))
		}
		if got := cols[1].Type; got.Kind != types.Decimal || got.Precision != prec || got.Scale != scale {
			tb.Errorf("column type = kind %v (%d,%d), want decimal (%d,%d)", got.Kind, got.Precision, got.Scale, prec, scale)
		}
		if got := fmt.Sprint(data[len(data)-1][1]); got != want {
			tb.Errorf("last row = %s, want %s", got, want)
		}
	}
}

// wantHostOffset asserts the first column is the host's UTC offset now, in the unit of divisor seconds, within slack of it: what a local time function minus a UTC one reads.
func wantHostOffset(divisor, slack int) checkFn {
	return func(tb testing.TB, _ []catalog.Column, data [][]any) {
		tb.Helper()
		if len(data) != 1 || len(data[0]) != 1 {
			tb.Fatalf("got %v, want one number", data)
		}
		got, err := strconv.Atoi(fmt.Sprint(data[0][0]))
		if err != nil {
			tb.Fatalf("got %v, want a number", data[0][0])
		}
		_, off := time.Now().Zone()
		if want := off / divisor; got < want-slack || got > want+slack {
			tb.Errorf("got %d, want the host's offset %d (within %d)", got, want, slack)
		}
	}
}

// wantTime asserts the first column is a date or time type of this name and, for a time, datetime2 or datetimeoffset, of this scale: the type a BI client reads for a date column.
func wantTime(name string, scale int) checkFn {
	return func(tb testing.TB, cols []catalog.Column, _ [][]any) {
		tb.Helper()
		if len(cols) == 0 {
			tb.Fatalf("no columns")
		}
		got := cols[0].Type
		scaled := name == "time" || name == "datetime2" || name == "datetimeoffset"
		if got.Kind != types.Time || !strings.EqualFold(got.Name, name) || (scaled && got.Scale != scale) {
			tb.Errorf("column type = kind %v name %q scale %d, want time %q scale %d", got.Kind, got.Name, got.Scale, name, scale)
		}
	}
}

// wantType asserts the first column's kind and, when name is not empty, its SQL type name: the type a BI client reads for a computed column.
func wantType(kind types.Kind, name string) checkFn {
	return func(tb testing.TB, cols []catalog.Column, _ [][]any) {
		tb.Helper()
		if len(cols) == 0 {
			tb.Fatalf("no columns")
		}
		if got := cols[0].Type; got.Kind != kind || !strings.EqualFold(got.Name, name) {
			tb.Errorf("column type = kind %v name %q, want kind %v name %q", got.Kind, got.Name, kind, name)
		}
	}
}

func exactRows(n int) checkFn {
	return func(tb testing.TB, _ []catalog.Column, data [][]any) {
		if len(data) != n {
			tb.Errorf("got %d rows, want exactly %d", len(data), n)
		}
	}
}

// firstCol asserts the first column, row by row, renders exactly as want.
func firstCol(want ...string) checkFn {
	return func(tb testing.TB, _ []catalog.Column, data [][]any) {
		got := make([]string, len(data))
		for i, r := range data {
			if len(r) > 0 {
				got[i] = fmt.Sprintf("%v", r[0])
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			tb.Errorf("first column = %v, want %v", got, want)
		}
	}
}

// secondCol asserts the second column, row by row, renders exactly as want.
func secondCol(want ...string) checkFn {
	return func(tb testing.TB, _ []catalog.Column, data [][]any) {
		got := make([]string, len(data))
		for i, r := range data {
			if len(r) > 1 {
				got[i] = fmt.Sprintf("%v", r[1])
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			tb.Errorf("second column = %v, want %v", got, want)
		}
	}
}

func atLeastRows(n int) checkFn {
	return func(tb testing.TB, _ []catalog.Column, data [][]any) {
		if len(data) < n {
			tb.Errorf("got %d rows, want at least %d", len(data), n)
		}
	}
}

func bareName(col string) string {
	if i := strings.LastIndex(col, "."); i >= 0 {
		return col[i+1:]
	}
	return col
}

func colNames(cols []catalog.Column) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Name
	}
	return out
}
