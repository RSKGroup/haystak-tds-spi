// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

func dec(t *testing.T, text string, prec, scale int) sqlvalue.Decimal {
	t.Helper()
	d, ok := sqlvalue.DecimalOf(text, prec, scale)
	if !ok {
		t.Fatalf("not a decimal: %s", text)
	}
	return d
}

// The sum is the same whatever order the scales arrive in: the widest scale seen wins and earlier cells are rescaled to it.
func TestADecimalSumTakesTheWidestScaleWhateverTheOrder(t *testing.T) {
	cells := []sqlvalue.Decimal{dec(t, "1.5", 5, 1), dec(t, "2.125", 6, 3), dec(t, "0.25", 4, 2)}
	orders := [][]int{{0, 1, 2}, {2, 1, 0}, {1, 0, 2}, {1, 2, 0}}
	for _, o := range orders {
		var acc decSum
		for _, i := range o {
			acc.add(cells[i])
		}
		got, err := acc.result(tds.AggSum)
		if err != nil || got.(sqlvalue.Decimal).String() != "3.875" || got.(sqlvalue.Decimal).Scale() != 3 {
			t.Errorf("order %v: sum %v (%v), want 3.875", o, got, err)
		}
		avg, err := acc.result(tds.AggAvg)
		if err != nil || avg.(sqlvalue.Decimal).String() != "1.291666" {
			t.Errorf("order %v: avg %v (%v), want 1.291666", o, avg, err)
		}
	}
}

func TestADecimalSumAnswersAgainAfterMoreCellsAreAdded(t *testing.T) {
	var acc decSum
	acc.add(dec(t, "1.00", 5, 2))
	first, _ := acc.result(tds.AggSum)
	acc.add(dec(t, "2.00", 5, 2))
	second, _ := acc.result(tds.AggSum)
	again, _ := acc.result(tds.AggSum)
	if first.(sqlvalue.Decimal).String() != "1.00" || second.(sqlvalue.Decimal).String() != "3.00" || again.(sqlvalue.Decimal).String() != "3.00" {
		t.Errorf("running sums %v %v %v, want 1.00 3.00 3.00", first, second, again)
	}
}

func TestADecimalSumPastThirtyEightDigitsIsAnOverflowAndThirtyEightIsNot(t *testing.T) {
	var acc decSum
	acc.add(dec(t, "99999999999999999999999999999999999998", 38, 0))
	acc.add(dec(t, "1", 38, 0))
	if got, err := acc.result(tds.AggSum); err != nil || got.(sqlvalue.Decimal).String() != "99999999999999999999999999999999999999" {
		t.Errorf("38 digits: %v (%v), want them back", got, err)
	}
	acc.add(dec(t, "1", 38, 0))
	if _, err := acc.result(tds.AggSum); !errors.Is(err, sqlvalue.ErrDecimalOverflow) {
		t.Errorf("39 digits: error %v, want ErrDecimalOverflow", err)
	}
}

func TestDecimalCellsOfAPartitionAreAllDecimalsOrTheyAreNot(t *testing.T) {
	d := dec(t, "1.5", 5, 1)
	for name, c := range map[string]struct {
		vals []any
		want bool
	}{
		"decimals and NULLs":      {[]any{d, nil, d}, true},
		"only NULLs":              {[]any{nil, nil}, false},
		"a float beside decimals": {[]any{d, 2.5}, false},
		"a whole number":          {[]any{d, int64(2)}, false},
		"nothing":                 {nil, false},
	} {
		if got := decimalCells(c.vals); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestADecimalSumIsSafeToAskFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var acc decSum
			for j := 0; j < 200; j++ {
				acc.add(dec(t, "0.01", 5, 2))
			}
			if got, err := acc.result(tds.AggSum); err != nil || got.(sqlvalue.Decimal).String() != "2.00" {
				t.Errorf("sum %v (%v), want 2.00", got, err)
			}
		}()
	}
	wg.Wait()
}
