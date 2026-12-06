// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package routines

import "testing"

func TestSplitAS(t *testing.T) {
	cases := []struct{ in, head, body string }{
		{"CREATE PROCEDURE p AS SELECT 1", "CREATE PROCEDURE p", "SELECT 1"},
		{"CREATE PROCEDURE p -- as it is\n@a int AS SELECT 1", "CREATE PROCEDURE p -- as it is\n@a int", "SELECT 1"},
		{"CREATE PROCEDURE p /* as */ @a varchar(3) = 'x as y' AS SELECT 1 AS c", "CREATE PROCEDURE p /* as */ @a varchar(3) = 'x as y'", "SELECT 1 AS c"},
		{"CREATE PROCEDURE p WITH EXECUTE AS OWNER AS SELECT 1", "CREATE PROCEDURE p WITH EXECUTE AS OWNER", "SELECT 1"},
		{"CREATE VIEW v AS\nSELECT 1", "CREATE VIEW v", "SELECT 1"},
		{"CREATE VIEW [as] AS SELECT 1", "CREATE VIEW [as]", "SELECT 1"},
		{"CREATE VIEW v AS--c\nSELECT 1", "CREATE VIEW v", "--c\nSELECT 1"},
	}
	for _, c := range cases {
		h, b, ok := SplitAS(c.in)
		if !ok || h != c.head || b != c.body {
			t.Errorf("SplitAS(%q) = %q, %q, %v; want %q, %q", c.in, h, b, ok, c.head, c.body)
		}
	}
	if _, _, ok := SplitAS("CREATE PROCEDURE p"); ok {
		t.Error("SplitAS with no AS answered ok")
	}
}
