// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// frames gives, for each member of an ordered partition, the first and last member of its frame (last is before first for an empty frame). With no frame clause it is SQL Server's default: from the start of the partition to the last peer of the row, or the whole partition where the window has no ORDER BY.
func frames(w *tds.WindowSpec, members []int, rows [][]any, idx map[string]int, env *Env) (first, last []int, err error) {
	n := len(members)
	first, last = make([]int, n), make([]int, n)
	f := w.Frame
	if f == nil {
		f = &tds.WindowFrame{Start: tds.FrameBound{Kind: tds.FrameUnboundedPreceding}, End: tds.FrameBound{Kind: tds.FrameCurrentRow}}
		if len(w.OrderBy) == 0 {
			f.End = tds.FrameBound{Kind: tds.FrameUnboundedFollowing}
		}
	}
	var peerFirst, peerLast []int
	if !f.Rows && (f.Start.Kind == tds.FrameCurrentRow || f.End.Kind == tds.FrameCurrentRow) {
		if peerFirst, peerLast, err = peerRuns(w, members, rows, idx, env); err != nil {
			return nil, nil, err
		}
	}
	for i := 0; i < n; i++ {
		first[i] = frameEdge(f.Rows, f.Start, i, n, peerFirst)
		last[i] = frameEdge(f.Rows, f.End, i, n, peerLast)
		first[i], last[i] = max(first[i], 0), min(last[i], n-1)
	}
	return first, last, nil
}

// frameEdge is the member index one bound of a frame names for member i of n: a RANGE bound at CURRENT ROW is the edge of the row's peers.
func frameEdge(rows bool, b tds.FrameBound, i, n int, peers []int) int {
	switch b.Kind {
	case tds.FrameUnboundedPreceding:
		return 0
	case tds.FrameUnboundedFollowing:
		return n - 1
	case tds.FramePreceding:
		return int(max(int64(i)-b.N, -1))
	case tds.FrameFollowing:
		return int(min(int64(i)+b.N, int64(n)))
	}
	if !rows {
		return peers[i]
	}
	return i
}

// peerRuns gives, for each member, the first and last member of the run of rows that tie with it on the window's ORDER BY.
func peerRuns(w *tds.WindowSpec, members []int, rows [][]any, idx map[string]int, env *Env) (first, last []int, err error) {
	n := len(members)
	first, last = make([]int, n), make([]int, n)
	keys := make([][]any, n)
	nat := orderNationals(w.OrderBy, env)
	for i, m := range members {
		if keys[i], err = windowOrderKey(rows[m], idx, w.OrderBy, env); err != nil {
			return nil, nil, err
		}
	}
	for i := 0; i < n; {
		j := i
		for j+1 < n && keysEqual(keys[j+1], keys[i], w.OrderBy, nat) {
			j++
		}
		for t := i; t <= j; t++ {
			first[t], last[t] = i, j
		}
		i = j + 1
	}
	return first, last, nil
}

// frameAcc folds the cells of a frame into the value of a window aggregate.
type frameAcc interface {
	add(v any) error
	result() (any, error)
}

// slidingAcc is a frameAcc that can also take a cell back, so a frame that moves is not summed again from its start.
type slidingAcc interface {
	frameAcc
	remove(v any)
}

type decimalFrame struct {
	sum decSum
	fn  tds.AggFunc
}

func (a *decimalFrame) add(v any) error {
	if d, ok := v.(sqlvalue.Decimal); ok {
		a.sum.add(d)
	}
	return nil
}

func (a *decimalFrame) remove(v any) {
	if d, ok := v.(sqlvalue.Decimal); ok {
		a.sum.sum.Sub(a.sum.sum, new(big.Int).Mul(d.Unscaled(), bigPow10(a.sum.scale-d.Scale())))
		a.sum.n--
	}
}

func (a *decimalFrame) result() (any, error) {
	if a.sum.n == 0 {
		return nil, nil
	}
	return a.sum.result(a.fn)
}

type wholeFrame struct {
	acc wholeAcc
	fn  tds.AggFunc
}

func (a *wholeFrame) add(v any) error {
	_, err := a.acc.add(v)
	return err
}

func (a *wholeFrame) remove(v any) {
	if x, ok := asWhole(v); ok {
		a.acc.sum -= x
		a.acc.n--
	}
}

func (a *wholeFrame) result() (any, error) {
	if a.acc.n == 0 {
		return nil, nil
	}
	return a.acc.result(a.fn), nil
}

// countFrame is COUNT and COUNT_BIG: the cells that are not NULL, or every row for COUNT(*).
type countFrame struct {
	star bool
	n    int64
}

func (a *countFrame) add(v any) error {
	if a.star || v != nil {
		a.n++
	}
	return nil
}

func (a *countFrame) remove(v any) {
	if a.star || v != nil {
		a.n--
	}
}

func (a *countFrame) result() (any, error) { return a.n, nil }

// floatFrame is SUM and AVG of cells that are not whole numbers or decimals, in floats.
type floatFrame struct {
	avg       bool
	sum       float64
	n         int64
	nonFinite bool
}

func (a *floatFrame) add(v any) error {
	if f, ok := toFloatOk(v); ok {
		a.nonFinite = a.nonFinite || math.IsInf(f, 0) || math.IsNaN(f)
		a.sum += f
		a.n++
	}
	return nil
}

func (a *floatFrame) result() (any, error) {
	switch {
	case a.n == 0:
		return nil, nil
	case !a.nonFinite && (math.IsInf(a.sum, 0) || math.IsNaN(a.sum)):
		return nil, floatOverflow("float")
	case a.avg:
		return a.sum / float64(a.n), nil
	}
	return a.sum, nil
}

// varFrame is STDEV, STDEVP, VAR and VARP: the frame is summed again from its first row, as SQL Server sums it.
type varFrame struct {
	fn  tds.AggFunc
	acc varAcc
}

func (a *varFrame) add(v any) error {
	if f, ok := toFloatOk(v); ok {
		a.acc.add(f)
	}
	return nil
}

func (a *varFrame) result() (any, error) { return a.acc.result(a.fn) }

// extremeFrame is MIN and MAX.
type extremeFrame struct {
	min      bool
	national bool
	coll     collKind
	best     any
}

func (a *extremeFrame) add(v any) error {
	if v == nil {
		return nil
	}
	if a.best == nil {
		a.best = v
		return nil
	}
	if c, ok := compareKind(v, a.best, a.coll, a.national); ok && ((a.min && c < 0) || (!a.min && c > 0)) {
		a.best = v
	}
	return nil
}

func (a *extremeFrame) result() (any, error) { return a.best, nil }

// runFrames evaluates a windowed aggregate over each member's frame. A frame that grows from the same first row (a running total) or moves on from the one before it over an exact accumulator (a sum, an average or a count) is not summed again from its start; any other frame is folded from its first row. With nullOnOverflow a frame whose sum overflows is NULL, and so is every later frame that grows from the same first row.
func runFrames(first, last []int, vals []any, newAcc func() frameAcc, out []any, members []int, nullOnOverflow bool) error {
	if n := len(members); n > 1 && first[0] != first[n-1] && last[0] == n-1 && last[n-1] == n-1 {
		if _, slides := newAcc().(slidingAcc); !slides {
			return runFramesBackward(first, last, vals, newAcc, out, members, nullOnOverflow)
		}
	}
	var acc frameAcc
	curS, curE := 0, -1
	deadS := -1
	for i, m := range members {
		s, e := first[i], last[i]
		if s > e {
			empty, err := newAcc().result()
			if err != nil {
				return err
			}
			out[m] = empty
			continue
		}
		if nullOnOverflow && s == deadS {
			out[m] = nil
			continue
		}
		grows := acc != nil && s == curS && e >= curE
		var err error
		switch sl, slides := acc.(slidingAcc); {
		case grows:
			err = addAll(acc, vals[curE+1:e+1])
		case acc != nil && slides && s >= curS && s <= curE+1 && e >= curE && s-curS+e-curE < e-s+1:
			for _, v := range vals[curS:s] {
				sl.remove(v)
			}
			err = addAll(sl, vals[curE+1:e+1])
		default:
			acc = newAcc()
			err = addAll(acc, vals[s:e+1])
		}
		if err != nil {
			if !nullOnOverflow || !arithNullErrors[errNumber(err)] {
				return err
			}
			out[m], acc = nil, nil
			if grows {
				deadS = s
			}
			continue
		}
		curS, curE = s, e
		r, err := acc.result()
		if err != nil {
			if !nullOnOverflow || !arithNullErrors[errNumber(err)] {
				return err
			}
			r = nil
		}
		out[m] = r
	}
	return nil
}

func addAll(acc frameAcc, vals []any) error {
	for _, v := range vals {
		if err := acc.add(v); err != nil {
			return err
		}
	}
	return nil
}

// runFramesBackward is runFrames for frames that all end at the last row (a total from each row to the end): the rows are taken from the last one up, so each frame is the one before it with the rows in front of it added.
func runFramesBackward(first, last []int, vals []any, newAcc func() frameAcc, out []any, members []int, nullOnOverflow bool) error {
	var acc frameAcc
	curS := 0
	for i := len(members) - 1; i >= 0; i-- {
		s, e := first[i], last[i]
		if s > e {
			empty, err := newAcc().result()
			if err != nil {
				return err
			}
			out[members[i]] = empty
			continue
		}
		if acc != nil && s <= curS {
			if err := addAll(acc, vals[s:curS]); err != nil {
				return err
			}
		} else {
			acc = newAcc()
			if err := addAll(acc, vals[s:e+1]); err != nil {
				return err
			}
		}
		curS = s
		r, err := acc.result()
		if err != nil {
			if !nullOnOverflow || !arithNullErrors[errNumber(err)] {
				return err
			}
			r = nil
		}
		out[members[i]] = r
	}
	return nil
}
