// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A specimen of what SQL Server 2022 answers to SELECT @@VERSION (a Linux build).
const versionSpecimen = "Microsoft SQL Server 2022 (RTM-CU27-GDR) (KB5129300) - 16.0.4315.2 (X64) \n\tOct 21 2026 13:09:05 \n\tCopyright (C) 2022 Microsoft Corporation\n\tDeveloper Edition (64-bit) on Linux (Ubuntu 22.04.5 LTS) <X64>"

var (
	versionLayout    = regexp.MustCompile(`^Microsoft SQL Server 2022 \([A-Za-z0-9-]+\)(?: \(KB\d+\))? - (\d+)\.(\d+)\.(\d+)\.(\d+) \(X64\) \n\t[A-Z][a-z]{2} [ 0-9]\d \d{4} \d\d:\d\d:\d\d \n\tCopyright \(C\) 2022 Microsoft Corporation\n\t(.+?) on .+ <X64>.*$`)
	sqlalchemyLayout = regexp.MustCompile(`Microsoft .*? - (\d+)\.(\d+)\.(\d+)\.(\d+)`)
)

// @@VERSION is the text SQL Server answers: the product, the level, the version, the build date, the copyright and the edition on a host, so a client that reads the version out of it (SQLAlchemy over pymssql reads the four numbers after the dash) finds the same one SERVERPROPERTY('ProductVersion') answers and the edition SERVERPROPERTY('Edition') answers.
func TestVersionIsTheTextSQLServerAnswers(t *testing.T) {
	if !versionLayout.MatchString(versionSpecimen) {
		t.Fatalf("the layout does not match the answer SQL Server gave: %q", versionSpecimen)
	}
	s := engine.NewSession(unitsBackend(t), "testdb")
	got := shapes(t, s, "SELECT @@VERSION AS v, @@version AS lower, SERVERPROPERTY('ProductVersion') AS pv, SERVERPROPERTY('ProductLevel') AS pl, SERVERPROPERTY('Edition') AS ed")
	if len(got) != 1 || len(got[0].rows) != 1 {
		t.Fatalf("want one row, got %+v", got)
	}
	row := got[0].rows[0]
	banner, _ := row[0].(string)
	m := versionLayout.FindStringSubmatch(banner)
	if m == nil {
		t.Fatalf("@@VERSION does not have the layout of SQL Server's: %q", banner)
	}
	if row[1] != banner {
		t.Errorf("@@version in lower case answers %q, want %q", row[1], banner)
	}
	if v := strings.Join(m[1:5], "."); v != row[2] {
		t.Errorf("@@VERSION says %s, SERVERPROPERTY('ProductVersion') says %v", v, row[2])
	}
	if m[5] != row[4] {
		t.Errorf("@@VERSION names the edition %q, SERVERPROPERTY('Edition') says %v", m[5], row[4])
	}
	if !strings.HasPrefix(banner, "Microsoft SQL Server 2022 ("+row[3].(string)+") - ") {
		t.Errorf("@@VERSION does not carry the product level %v: %q", row[3], banner)
	}
	sa := sqlalchemyLayout.FindStringSubmatch(banner)
	if sa == nil || strings.Join(sa[1:], ".") != row[2] {
		t.Errorf("the pattern SQLAlchemy reads the version with finds %v in %q", sa, banner)
	}
}

// SELECT @@VERSION is an nvarchar(300) column, as SQL Server describes it, alone and beside other columns, with and without a name.
func TestVersionIsAnNvarchar300Column(t *testing.T) {
	s := engine.NewSession(unitsBackend(t), "testdb")
	for _, k := range []struct {
		sql  string
		col  int
		cols int
	}{
		{"SELECT @@VERSION AS v", 0, 1},
		{"SELECT @@VERSION", 0, 1},
		{"SELECT @@version;", 0, 1},
		{"SELECT 1 AS one, @@VERSION AS v", 1, 2},
		{"SELECT @@VERSION AS v, 1 AS one", 0, 2},
	} {
		got := shapes(t, s, k.sql)
		if len(got) != 1 || len(got[0].cols) != k.cols {
			t.Errorf("%s: want one set of %d columns, got %+v", k.sql, k.cols, got)
			continue
		}
		ty := got[0].cols[k.col].Type
		if ty.Name != "nvarchar" || ty.MaxLen != 300 {
			t.Errorf("%s: the column is %s(%d), want nvarchar(300)", k.sql, ty.Name, ty.MaxLen)
		}
	}
}
