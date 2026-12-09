// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"os"
	"strings"
	"testing"
)

// SERVERPROPERTY answers the value of the properties a connecting tool reads (the major and the minor version, the build, the license type, the edition id, the locale, the filestream levels) and NULL for a name it does not know, written as SQL Server reads it (a name in any case, with spaces after it, as N'...', as a text joined from two, from a variable); every answer was read from SQL Server 2022 over the same table (the statements keep to what the instance does not change: the build and the process id are read as numbers above 0 and as the parts of the version the instance gives).
func TestServerPropertyAnswersTheValueOrNull(t *testing.T) {
	raw, err := os.ReadFile("testdata/serverproperty_oracle.txt")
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
	if n < 40 {
		t.Fatalf("read %d statements of the SQL Server answers, want at least 40", n)
	}
}
