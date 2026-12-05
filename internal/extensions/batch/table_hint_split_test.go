// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"slices"
	"testing"
)

// A WITH after a table of the FROM list belongs to that table's hint, whatever follows it, and a WITH anywhere else starts a statement (1349).
func TestAWithAfterATableOfTheFromListEndsNoStatement(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"SELECT id FROM T WITH NOLOCK", []string{"SELECT id FROM T WITH NOLOCK"}},
		{"SELECT id FROM dbo.T WITH NOLOCK", []string{"SELECT id FROM dbo.T WITH NOLOCK"}},
		{"SELECT id FROM [T] WITH NOLOCK", []string{"SELECT id FROM [T] WITH NOLOCK"}},
		{"SELECT id FROM T a WITH NOLOCK", []string{"SELECT id FROM T a WITH NOLOCK"}},
		{"SELECT id FROM T AS a WITH NOLOCK", []string{"SELECT id FROM T AS a WITH NOLOCK"}},
		{"SELECT id FROM T a JOIN U b WITH NOLOCK ON 1 = 1", []string{"SELECT id FROM T a JOIN U b WITH NOLOCK ON 1 = 1"}},
		{"SELECT id FROM T a, U b WITH NOLOCK", []string{"SELECT id FROM T a, U b WITH NOLOCK"}},
		{"SELECT id FROM T WITH c AS (SELECT 2) SELECT * FROM c", []string{"SELECT id FROM T WITH c AS (SELECT 2)", "SELECT * FROM c"}},
		{"SELECT id FROM T WITH", []string{"SELECT id FROM T WITH"}},
		{"SELECT id FROM T WHERE id = 1 WITH NOLOCK", []string{"SELECT id FROM T WHERE id = 1", "WITH NOLOCK"}},
		{"SELECT 1 WITH NOLOCK", []string{"SELECT 1", "WITH NOLOCK"}},
		{"SELECT a, b WITH NOLOCK", []string{"SELECT a, b", "WITH NOLOCK"}},
		{"SELECT id FROM T a JOIN U b ON 1 = 1 WITH NOLOCK", []string{"SELECT id FROM T a JOIN U b ON 1 = 1", "WITH NOLOCK"}},
		{"SELECT id FROM T (NOLOCK) WITH NOLOCK", []string{"SELECT id FROM T (NOLOCK)", "WITH NOLOCK"}},
		{"SELECT id FROM T WHERE id = 1, c WITH NOLOCK", []string{"SELECT id FROM T WHERE id = 1, c WITH NOLOCK"}},
		{"SELECT id FROM T INNER JOIN U c WITH NOLOCK", []string{"SELECT id FROM T INNER JOIN U c WITH NOLOCK"}},
		{"SELECT id FROM T a JOIN U b ON a.id = b.id, V c WITH NOLOCK", []string{"SELECT id FROM T a JOIN U b ON a.id = b.id, V c WITH NOLOCK"}},
		{"SELECT * FROM STRING_SPLIT('a,b', ',') WITH x", []string{"SELECT * FROM STRING_SPLIT('a,b', ',')", "WITH x"}},
		{"SELECT a, b WITH NOLOCK", []string{"SELECT a, b", "WITH NOLOCK"}},
		{"SELECT id, name FROM T ORDER BY id WITH NOLOCK", []string{"SELECT id, name FROM T ORDER BY id", "WITH NOLOCK"}},
		{"SELECT id FROM T a b c WITH NOLOCK", []string{"SELECT id FROM T a b c", "WITH NOLOCK"}},
	} {
		if got := Split(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}
