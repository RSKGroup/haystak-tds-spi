// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// serverCase is a statement with what SQL Server 2022 sends for it over the rows of W and T: the rows it sent, then each error it sent as its number and text.
type serverCase struct {
	sql  string
	rows string
	errs []string
}

func checkServerCases(t *testing.T, cases []serverCase) {
	t.Helper()
	checkServerCasesWith(t, cases, sourceSQL)
}

func checkServerCasesWith(t *testing.T, cases []serverCase, prepare func(string) string) {
	t.Helper()
	for _, c := range cases {
		rows, err := runToError(prepare(c.sql))
		var got []string
		if err != nil {
			for _, e := range append([]error{err}, followingErrors(err)...) {
				var num interface{ SQLNumber() int }
				n := 0
				if errors.As(e, &num) {
					n = num.SQLNumber()
				}
				got = append(got, fmt.Sprintf("%d %s", n, e.Error()))
			}
		}
		if rowText(rows) != c.rows || !reflect.DeepEqual(got, c.errs) {
			t.Errorf("%s\n got rows %q errors %q\nwant rows %q errors %q", c.sql, rowText(rows), got, c.rows, c.errs)
		}
	}
}
