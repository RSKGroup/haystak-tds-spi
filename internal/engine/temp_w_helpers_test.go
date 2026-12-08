// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
)

var (
	wKeyHex  = regexp.MustCompile(`((?:UQ|PK)__[^'"]*?)[0-9A-F]{16}(['"])`)
	wCheckHx = regexp.MustCompile(`((?:CK|DF)__[^'"]*?)[0-9A-F]{8}(['"])`)
	wVarName = regexp.MustCompile(`((?:UQ|PK|CK|DF)__)#[0-9A-F]{7,8}__`)
	wTableID = regexp.MustCompile(`_+[0-9A-F]{12}'`)
	wVarID   = regexp.MustCompile(`tempdb\.dbo\.#[0-9A-F]{8}'`)
)

// wNormalize cuts the digits SQL Server draws at random (the hexadecimal digits of a name it makes, the number of a table) out of an answer.
func wNormalize(s string) string {
	s = wKeyHex.ReplaceAllString(s, "${1}<h>${2}")
	s = wCheckHx.ReplaceAllString(s, "${1}<h>${2}")
	s = wVarName.ReplaceAllString(s, "${1}#<v>__")
	s = wTableID.ReplaceAllString(s, "<id>'")
	return wVarID.ReplaceAllString(s, "tempdb.dbo.#<var>'")
}

// wErrors is every error of a statement as SQL Server sends them: the number and the text of each, joined with " | ".
func wErrors(err error) string {
	var parts []string
	for _, e := range exec.SplitErrors(err) {
		parts = append(parts, sqlErrorText(e))
	}
	return strings.Join(parts, " | ")
}

// wBatch is the rows of every result of a batch in order, or the error with its number, or "(no rows)" for a batch that ends in a statement that sends no result set.
func wBatch(t *testing.T, sess *engine.Session, sql string) string {
	t.Helper()
	res, _, err := sess.ExecBatch(context.Background(), sql)
	if err != nil {
		return wErrors(err)
	}
	var out [][]any
	for _, r := range res {
		if r.Rows == nil {
			continue
		}
		for r.Rows.Next() {
			v, verr := r.Rows.Values()
			if verr != nil {
				return rowText(out) + " !! " + wErrors(verr)
			}
			out = append(out, v)
		}
		if e := r.Rows.Err(); e != nil {
			return rowText(out) + " !! " + wErrors(e)
		}
		_ = r.Rows.Close()
	}
	if len(out) == 0 && (len(res) == 0 || res[len(res)-1].Rows == nil) {
		return "(no rows)"
	}
	return rowText(out)
}

// wAnswer is the answer of a batch over the rows of outerBareSetup, with the digits SQL Server draws at random cut out.
func wAnswer(t *testing.T, sql string) string {
	t.Helper()
	sess := engine.NewSession(storedFixture(t, outerBareSetup...), "")
	sess.StreamRows()
	return wNormalize(wBatch(t, sess, sql))
}

func checkW(t *testing.T, cases []struct{ sql, want string }) {
	t.Helper()
	for _, c := range cases {
		if got := wAnswer(t, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// wLevels is the number, class and state of each error of a batch as it goes out (number/class/state, joined with " "), or "ok" for a batch that runs.
func wLevels(t *testing.T, sql string) string {
	t.Helper()
	sess := engine.NewSession(storedFixture(t, outerBareSetup...), "")
	sess.StreamRows()
	res, _, err := sess.ExecBatch(context.Background(), sql)
	if err == nil {
		for _, r := range res {
			if r.Rows != nil {
				for r.Rows.Next() {
					if _, verr := r.Rows.Values(); verr != nil {
						err = verr
						break
					}
				}
				if err == nil {
					err = r.Rows.Err()
				}
				_ = r.Rows.Close()
			}
		}
	}
	if err == nil {
		return "ok"
	}
	var parts []string
	for _, e := range exec.SplitErrors(err) {
		var num interface{ SQLNumber() int }
		n := 0
		if errors.As(e, &num) {
			n = num.SQLNumber()
		}
		class, state := sqlerr.ClassState(e, n, e.Error())
		parts = append(parts, fmt.Sprintf("%d/%d/%d", n, class, state))
	}
	return strings.Join(parts, " ")
}

func checkLevels(t *testing.T, cases []struct{ sql, want string }) {
	t.Helper()
	for _, c := range cases {
		if got := wLevels(t, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// wColumnNames is the names of the columns of the last result set of a batch, joined with "|".
func wColumnNames(t *testing.T, sql string) string {
	t.Helper()
	sess := engine.NewSession(storedFixture(t, outerBareSetup...), "")
	sess.StreamRows()
	res, _, err := sess.ExecBatch(context.Background(), sql)
	if err != nil {
		return wErrors(err)
	}
	names := "(no result)"
	for _, r := range res {
		if r.Rows == nil {
			continue
		}
		var cols []string
		for _, c := range r.Rows.Columns() {
			cols = append(cols, c.Name)
		}
		names = strings.Join(cols, "|")
		_ = r.Rows.Close()
	}
	return names
}

// wColumnTypes is the type of each column of the last result set of a batch, joined with "|": a character type with its length.
func wColumnTypes(t *testing.T, sql string) string {
	t.Helper()
	sess := engine.NewSession(storedFixture(t, outerBareSetup...), "")
	sess.StreamRows()
	res, _, err := sess.ExecBatch(context.Background(), sql)
	if err != nil {
		return wErrors(err)
	}
	got := "(no result)"
	for _, r := range res {
		if r.Rows == nil {
			continue
		}
		var cols []string
		for _, c := range r.Rows.Columns() {
			name := systypes.Name(c.Type)
			if name == "varchar" || name == "char" {
				name += fmt.Sprintf("(%d)", c.Type.MaxLen)
			}
			cols = append(cols, name)
		}
		got = strings.Join(cols, "|")
		_ = r.Rows.Close()
	}
	return got
}
