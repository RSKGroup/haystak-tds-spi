// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package routines

import (
	"context"
	"strings"
	"testing"
)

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

func TestDefinitionText(t *testing.T) {
	const lead = "-- lead comment\n/* block */\n"
	cases := []struct{ name, batch, stmt, want string }{
		{"as written", lead + "cReAtE   pRoCeDuRe  dbo.pdef1   @a int = 1 -- header\nAS\n  /* inside */\n  SELECT   @a   AS  v ;  -- end\n", "cReAtE   pRoCeDuRe  dbo.pdef1   @a int = 1 -- header\nAS\n  /* inside */\n  SELECT   @a   AS  v ;  -- end", lead + "cReAtE   pRoCeDuRe  dbo.pdef1   @a int = 1 -- header\nAS\n  /* inside */\n  SELECT   @a   AS  v ;  -- end\n"},
		{"alter", "alter procedure dbo.pdef1 as select 4 as v", "alter procedure dbo.pdef1 as select 4 as v", "CREATE procedure dbo.pdef1 as select 4 as v"},
		{"alter after comments", "/* c */ aLtEr  /* d */ proc dbo.pdef1 as select 5 as v", "aLtEr  /* d */ proc dbo.pdef1 as select 5 as v", "/* c */ CREATE  /* d */ proc dbo.pdef1 as select 5 as v"},
		{"create or alter", "create or alter proc dbo.pdef1 as select 6 as v", "create or alter proc dbo.pdef1 as select 6 as v", "create   proc dbo.pdef1 as select 6 as v"},
		{"create or alter spread", "create  or\n alter\tview dbo.vq1 as select 5 as a", "create  or\n alter\tview dbo.vq1 as select 5 as a", "create  \n \tview dbo.vq1 as select 5 as a"},
		{"create or alter with a comment", "CREATE OR /*x*/ ALTER VIEW dbo.vq1 AS SELECT 6 AS a", "CREATE OR /*x*/ ALTER VIEW dbo.vq1 AS SELECT 6 AS a", "CREATE  /*x*/  VIEW dbo.vq1 AS SELECT 6 AS a"},
		{"white space around the batch", "  \r\n  \tCREATE VIEW dbo.vw1 AS SELECT 1 AS a\r\n\r\n  \t ", "CREATE VIEW dbo.vw1 AS SELECT 1 AS a", "  \r\n  \tCREATE VIEW dbo.vw1 AS SELECT 1 AS a\r\n\r\n  \t "},
		{"view with ; and a comment after", "\r\n-- c\r\nCREATE VIEW dbo.vw2 AS SELECT 1 AS a ;\r\n-- u\r\n", "CREATE VIEW dbo.vw2 AS SELECT 1 AS a", "\r\n-- c\r\nCREATE VIEW dbo.vw2 AS SELECT 1 AS a ;\r\n-- u\r\n"},
		{"not the first statement", "SELECT 1; ALTER VIEW v AS SELECT 2", "ALTER VIEW v AS SELECT 2", "CREATE VIEW v AS SELECT 2"},
		{"statements follow the view", "CREATE VIEW v AS SELECT 1; SELECT 2", "CREATE VIEW v AS SELECT 1", "CREATE VIEW v AS SELECT 1"},
		{"a word that only starts like ALTER", "ALTERNATE VIEW v AS SELECT 1", "ALTERNATE VIEW v AS SELECT 1", "ALTERNATE VIEW v AS SELECT 1"},
		{"CREATE OR with no ALTER", "CREATE ORDER v AS SELECT 1", "CREATE ORDER v AS SELECT 1", "CREATE ORDER v AS SELECT 1"},
		{"CREATE OR something else", "CREATE OR REPLACE VIEW v AS SELECT 1", "CREATE OR REPLACE VIEW v AS SELECT 1", "CREATE OR REPLACE VIEW v AS SELECT 1"},
		{"a statement longer than its batch", "SELECT 1", "ALTER VIEW v AS SELECT 2", "CREATE VIEW v AS SELECT 2"},
		{"a statement of the length of its batch", "CREATE VIEW a AS SELECT 1", "CREATE VIEW b AS SELECT 1", "CREATE VIEW b AS SELECT 1"},
	}
	for _, c := range cases {
		if got := DefinitionText(WithBatch(context.Background(), c.batch), c.stmt); got != c.want {
			t.Errorf("%s: DefinitionText(%q, %q) = %q, want %q", c.name, c.batch, c.stmt, got, c.want)
		}
	}
	if got := DefinitionText(context.Background(), "ALTER PROC p AS SELECT 1"); got != "CREATE PROC p AS SELECT 1" {
		t.Errorf("no batch in the context: %q", got)
	}
}

func TestInfoSchemaText(t *testing.T) {
	long := strings.Repeat("x", 5000)
	if got := InfoSchemaText(long); len(got) != 4000 {
		t.Errorf("5000 characters read %d", len(got))
	}
	if got := InfoSchemaText(long[:4000]); len(got) != 4000 {
		t.Errorf("4000 characters read %d", len(got))
	}
	if got := InfoSchemaText("short"); got != "short" {
		t.Errorf("short text read %q", got)
	}
	wide := strings.Repeat("\U0001F600", 2500)
	if got := InfoSchemaText(wide); len([]rune(got)) != 2000 {
		t.Errorf("2500 supplementary characters read %d", len([]rune(got)))
	}
}

func TestHasHead(t *testing.T) {
	cases := []struct {
		sql, verb, object string
		want              bool
	}{
		{"CREATE VIEW V AS SELECT 1", "CREATE", "VIEW", true},
		{"CREATE   VIEW\tV AS SELECT 1", "CREATE", "VIEW", true},
		{"CREATE\r\nPROC\r\ndbo.p AS SELECT 1", "CREATE", "PROC", true},
		{"CREATE VIEW[dbo].[v] AS SELECT 1", "CREATE", "VIEW", true},
		{"ALTER /* d */ PROC P AS SELECT 1", "ALTER", "PROC", true},
		{"CREATE -- c\n OR\r\n /* x */ ALTER PROCEDURE P AS SELECT 1", "CREATE OR ALTER", "PROCEDURE", true},
		{"DROP VIEW IF EXISTS V", "DROP", "VIEW", true},
		{"CREATE PROCEDURES P AS SELECT 1", "CREATE", "PROCEDURE", false},
		{"CREATE PROCEDURE P AS SELECT 1", "CREATE", "PROC", false},
		{"ALTERNATE VIEW V AS SELECT 1", "ALTER", "VIEW", false},
		{"CREATE VIEW", "CREATE", "VIEW", false},
		{"CREATE VIEW  \r\n", "CREATE", "VIEW", false},
		{"CREATE TABLE T (A INT)", "CREATE", "VIEW", false},
		{"CREATE OR REPLACE VIEW V AS SELECT 1", "CREATE OR ALTER", "VIEW", false},
		{"SELECT 1", "CREATE", "VIEW", false},
	}
	for _, c := range cases {
		if got := HasHead(c.sql, c.verb, c.object); got != c.want {
			t.Errorf("HasHead(%q, %q, %q) = %v, want %v", c.sql, c.verb, c.object, got, c.want)
		}
	}
}
