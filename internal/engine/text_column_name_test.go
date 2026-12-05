// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

func TestAStoredTextWithNoDeclaredNameIsOneTypeInEveryMessage(t *testing.T) {
	for _, sql := range []string{
		"SELECT name * name FROM users",
		"SELECT name + 1 FROM users",
		"SELECT CAST('2026-03-01' AS date) + name FROM users",
		"SELECT CAST(name AS int) FROM users",
	} {
		_, err := runToError(sql)
		if err == nil {
			t.Errorf("%s: no error", sql)
			continue
		}
		if strings.Contains(err.Error(), "nvarchar") || !strings.Contains(err.Error(), "varchar") {
			t.Errorf("%s: %v, want the type named varchar", sql, err)
		}
	}
}
