// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A variable no DECLARE made, in the count of a TOP or an OFFSET or FETCH, is Msg 137 and not the Msg 4115 of a column (1349).
func TestAnUndeclaredVariableInATopCountIsMsg137(t *testing.T) {
	const m137n = `137 Must declare the scalar variable "@n".`
	const m137m = `137 Must declare the scalar variable "@m".`
	checkServerCases(t, []serverCase{
		{"SELECT TOP (@n) id FROM T", "", []string{m137n}},
		{"SELECT TOP (@n + 1) id FROM T", "", []string{m137n}},
		{"SELECT TOP (1 + @n) id FROM T", "", []string{m137n}},
		{"SELECT TOP (id + @n) id FROM T", "", []string{m137n}},
		{"SELECT TOP (@n + id) id FROM T", "", []string{m137n}},
		{"SELECT TOP (@n) PERCENT id FROM T", "", []string{m137n}},
		{"SELECT TOP ((SELECT @n)) id FROM T", "", []string{m137n}},
		{"SELECT TOP (@n) @m FROM T", "", []string{m137n}},
		{"SELECT TOP (@n) id FROM T WHERE id = @m", "", []string{m137n}},
		{"SELECT TOP (@n) a.id FROM T a JOIN T b ON a.id = b.id", "", []string{m137n}},
		{"SELECT TOP (@@n) id FROM T", "", []string{`137 Must declare the scalar variable "@@n".`}},
		{"SELECT TOP ((SELECT @n + 1)) id FROM T", "", []string{m137n}},
		{"SELECT id FROM T ORDER BY id OFFSET @@n ROWS", "", []string{`137 Must declare the scalar variable "@@n".`}},
		{"SELECT id FROM T ORDER BY id OFFSET 0 ROWS FETCH NEXT @@n ROWS ONLY", "", []string{`137 Must declare the scalar variable "@@n".`}},
		{"SELECT TOP (@@ROWCOUNT) id FROM T", "", nil},
		{"SELECT id FROM T ORDER BY id OFFSET @n ROWS", "", []string{m137n}},
		{"SELECT id FROM T ORDER BY id OFFSET 0 ROWS FETCH NEXT @n ROWS ONLY", "", []string{m137n}},
		{"SELECT id FROM T ORDER BY id OFFSET @n ROWS FETCH NEXT @m ROWS ONLY", "", []string{m137n, m137m}},
		{"DECLARE @n int = 2; SELECT TOP (@n + @m) id FROM T", "", []string{m137m}},
		{"DECLARE @n int = 2; SELECT TOP (@m + @n) id FROM T", "", []string{m137m}},
		{"DECLARE @n int = 2; SELECT TOP (@n) id FROM T ORDER BY id", "1 ; 2", nil},
		{"SELECT TOP @n id FROM T", "", []string{"102 Incorrect syntax near '@n'."}},
		{"SELECT TOP (id) id FROM T", "", []string{"4115 The reference to column \"id\" is not allowed in an argument to a TOP, OFFSET, or FETCH clause. Only references to columns at an outer scope or standalone expressions and subqueries are allowed here."}},
		{"SELECT TOP (x + 1) id FROM T", "", []string{"4115 The reference to column \"x\" is not allowed in an argument to a TOP, OFFSET, or FETCH clause. Only references to columns at an outer scope or standalone expressions and subqueries are allowed here."}},
	})
}
