// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// PATINDEX answers as SQL Server 2022 does for random patterns of literals, %, _, [set], [^set] and [a-c] over random texts: each line of the file is the pattern, the text and the answer read from SQL Server.
func TestPatindexAnswersAsSQLServerDoes(t *testing.T) {
	raw, err := os.ReadFile("testdata/patindex_oracle.tsv")
	if err != nil {
		t.Fatal(err)
	}
	n, bad := 0, 0
	for _, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			t.Fatalf("line %q is not pattern, text and answer", line)
		}
		want, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		n++
		if got := registry["PATINDEX"]([]any{f[0], f[1]}); got != want {
			if bad++; bad <= 40 {
				t.Errorf("PATINDEX('%s', '%s') = %v, want %d", f[0], f[1], got, want)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d differ", bad, n)
	}
	if n < 4000 {
		t.Fatalf("read %d cases, want 4000", n)
	}
}
