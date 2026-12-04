// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestWindowOrderByConstants: a constant as a window ORDER BY term: Msg 5308 for a positive whole number and 5309 for any other constant, as SQL Server 2022 answers it.
func TestWindowOrderByConstants(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT ROW_NUMBER() OVER (ORDER BY 1) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY 0) FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY 1 + 1) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY 2 * 3) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY 1 - 1) FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY -1) FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY +1) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY 1.5) FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY 'a') FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY NULL) FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY CAST(1 AS int)) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY GETDATE()) FROM T", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT ROW_NUMBER() OVER (ORDER BY 'a' + 'b') FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY id, 1) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY 1, id) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY id, 'a') FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT ROW_NUMBER() OVER (PARTITION BY 1 ORDER BY id) FROM T", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT SUM(x) OVER (PARTITION BY 'a') FROM T", "110 ; 110 ; 110 ; 110 ; 110 ; 110 ; 110", nil},
		{"SELECT SUM(x) OVER (PARTITION BY 1 + 1) FROM T", "110 ; 110 ; 110 ; 110 ; 110 ; 110 ; 110", nil},
		{"SELECT SUM(x) OVER (PARTITION BY NULL) FROM T", "110 ; 110 ; 110 ; 110 ; 110 ; 110 ; 110", nil},
		{"SELECT SUM(x) OVER (PARTITION BY g, 1) FROM T", "90 ; 90 ; 90 ; 90 ; 20 ; 20 ; 20", nil},
		{"SELECT SUM(x) OVER (ORDER BY 1 ROWS BETWEEN 1 PRECEDING AND CURRENT ROW) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT SUM(x) OVER (ORDER BY 'a') FROM T", "", []string{"5309 Windowed functions, aggregates and NEXT VALUE FOR functions do not support constants as ORDER BY clause expressions."}},
		{"SELECT RANK() OVER (ORDER BY 1) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT SUM(x) OVER (ORDER BY id + 1) FROM T", "10 ; 30 ; 50 ; 90 ; 95 ; 95 ; 110", nil},
		{"SELECT ROW_NUMBER() OVER (ORDER BY (SELECT 1)) FROM T", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) FROM T", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
	})
}
