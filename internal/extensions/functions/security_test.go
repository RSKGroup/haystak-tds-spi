// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import "testing"

// Each want is SQL Server 2022's answer: the name of the principal an id or a sid names, NULL for one that is none, and the connected login for no argument.
func TestUserNamesAnswerThePrincipalAnIdNames(t *testing.T) {
	cases := []struct {
		fn   string
		args []any
		want any
	}{
		{"USER_NAME", []any{int64(1)}, "dbo"},
		{"USER_NAME", []any{int64(0)}, "public"},
		{"USER_NAME", []any{int64(2)}, "guest"},
		{"USER_NAME", []any{int64(3)}, "INFORMATION_SCHEMA"},
		{"USER_NAME", []any{int64(4)}, "sys"},
		{"USER_NAME", []any{int64(16384)}, "db_owner"},
		{"USER_NAME", []any{int64(16390)}, "db_datareader"},
		{"USER_NAME", []any{int64(-1)}, nil},
		{"USER_NAME", []any{nil}, nil},
		{"USER_NAME", nil, "haystak"},
		{"SUSER_NAME", []any{int64(1)}, "sa"},
		{"SUSER_NAME", []any{int64(2)}, "public"},
		{"SUSER_NAME", []any{nil}, nil},
		{"SUSER_NAME", nil, "haystak"},
		{"SUSER_SNAME", []any{[]byte{1}}, "sa"},
		{"SUSER_SNAME", []any{[]byte{0}}, nil},
		{"SUSER_SNAME", []any{int64(1)}, nil},
		{"SUSER_SNAME", []any{nil}, nil},
		{"SUSER_SNAME", nil, "haystak"},
	}
	for _, c := range cases {
		got, ok := Eval(c.fn, c.args)
		if !ok || got != c.want {
			t.Errorf("%s(%v) = %v (%v), want %v", c.fn, c.args, got, ok, c.want)
		}
	}
}
