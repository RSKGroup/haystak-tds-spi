// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"os"
	"strings"
	"testing"
)

// SYSTEM_USER, CURRENT_USER, SESSION_USER and USER are functions wherever an expression stands, not only as the one item of a select list; every answer was read from SQL Server 2022 over the same table (the statements keep to what the identity does not change: its presence, its length, its equality to the other forms).
func TestTheIdentityKeywordsAreFunctionsEverywhere(t *testing.T) {
	raw, err := os.ReadFile("testdata/niladic_user_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	b := unitsBackend(t)
	n := 0
	for _, block := range strings.Split(string(raw), "<<<\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		head, want, _ := strings.Cut(strings.TrimPrefix(block, ">>> "), "\n")
		n++
		if got := nullabilityText(b, head); got != strings.TrimRight(want, "\n") {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", head, got, want)
		}
	}
	if n < 22 {
		t.Fatalf("read %d statements of the SQL Server answers, want at least 22", n)
	}
}
