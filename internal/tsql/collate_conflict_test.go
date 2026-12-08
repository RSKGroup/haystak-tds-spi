// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "testing"

// Two COLLATE labels that name different collations in one operation are Msg 468 once the statement has parsed: after a syntax error and after the other errors the parser holds, never for a name SQL Server does not list (Msg 448 is the engine's), and never for one label or two spellings of one collation (1562).
func TestTwoCollateLabelsOfOneOperationAreHeldAsAConflict(t *testing.T) {
	const cs, bin, bin2 = "Latin1_General_CS_AS", "Latin1_General_BIN", "Latin1_General_BIN2"
	conflict := func(later, first, op string) string {
		return `Cannot resolve the collation conflict between "` + later + `" and "` + first + `" in the ` + op + ` operation.`
	}
	for _, c := range []struct{ sql, want string }{
		{"SELECT a FROM t WHERE g COLLATE " + cs + " = 'x' COLLATE " + bin, conflict(bin, cs, "equal to")},
		{"SELECT a FROM t WHERE 'x' COLLATE " + bin + " >= g COLLATE " + cs, conflict(cs, bin, "greater than or equal to")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " !> 'x' COLLATE " + bin, conflict(bin, cs, "less than or equal to")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " NOT LIKE 'x' COLLATE " + bin, conflict(bin, cs, "like")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " LIKE 'x' ESCAPE '!' COLLATE " + bin, conflict(bin, cs, "like")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " BETWEEN 'a' AND 'x' COLLATE " + bin, conflict(bin, cs, "less than or equal to")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " IN ('a', 'x' COLLATE " + bin + ", 'y' COLLATE " + bin2 + ")", conflict(bin2, cs, "equal to")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " <> ALL (SELECT b COLLATE " + bin + " FROM u)", conflict(bin, cs, "not equal to")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " IN (SELECT b COLLATE " + bin + " FROM u UNION ALL SELECT b COLLATE " + bin2 + " FROM u)", conflict(bin2, bin, "UNION ALL")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " = (SELECT MAX(b) COLLATE " + bin + " FROM u)", conflict(bin, cs, "equal to")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " = 'x' COLLATE " + bin + " AND h COLLATE " + bin + " = 'y' COLLATE " + bin2, conflict(bin, cs, "equal to")},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " = 'x' COLLATE " + bin + " garbage", "Incorrect syntax near 'garbage'."},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " IN (SELECT 'x' COLLATE " + bin + ", 1)", "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " BETWEEN 'a' COLLATE nosuchcoll AND 'x' COLLATE " + bin, ""},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " IN ('a' COLLATE " + bin + ", 'b' COLLATE nosuchcoll)", ""},
		{"SELECT a FROM t WHERE g IN ('a' COLLATE " + cs + ", 'b' COLLATE " + bin + ")", ""},
		{"SELECT a FROM t WHERE g BETWEEN 'a' COLLATE " + cs + " AND 'b' COLLATE " + bin, ""},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " = 'x' COLLATE LATIN1_GENERAL_CS_AS", ""},
		{"SELECT a FROM t WHERE g COLLATE DATABASE_DEFAULT = 'x' COLLATE CATALOG_DEFAULT", ""},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " = 1 COLLATE " + bin, ""},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " = LEN('x' COLLATE " + bin + ")", ""},
		{"SELECT a FROM t WHERE g COLLATE " + cs + " IN (SELECT * FROM u)", ""},
	} {
		_, err := Parse(c.sql)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s\n got  %q\n want %q", c.sql, got, c.want)
		}
	}
	_, err := Parse("SELECT a FROM t WHERE g COLLATE " + cs + " = 'x' COLLATE " + bin)
	if n, ok := err.(interface{ SQLNumber() int }); !ok || n.SQLNumber() != 468 {
		t.Errorf("the error is not number 468: %v", err)
	}
}
