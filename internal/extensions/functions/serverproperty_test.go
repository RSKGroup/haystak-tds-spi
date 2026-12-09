// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Every name SQL Server 2022 gives a value (read from an instance) answers one here, of the type it has there: a number for the flags, the levels, the ids and the sort and collation numbers, a text for the rest, and the version's parts agree with the version.
func TestServerPropertyAnswersEveryPropertyAConnectingToolReads(t *testing.T) {
	number := func(v any) bool { _, ok := v.(int64); return ok }
	text := func(v any) bool { s, ok := v.(string); return ok && s != "" }
	for _, c := range []struct {
		name string
		ok   func(any) bool
		want any // nil: any answer of the type
	}{
		{"ProductVersion", text, "16.0.1000.6"},
		{"ProductMajorVersion", text, "16"},
		{"ProductMinorVersion", text, "0"},
		{"ProductBuild", text, "1000"},
		{"ProductLevel", text, "RTM"},
		{"Edition", text, "Developer Edition (64-bit)"},
		{"EditionID", number, int64(-2117995310)},
		{"EngineEdition", number, int64(3)},
		{"LicenseType", text, "DISABLED"},
		{"LCID", number, int64(1033)},
		{"ProcessID", number, int64(os.Getpid())},
		{"Collation", text, "SQL_Latin1_General_CP1_CI_AS"},
		{"CollationID", number, int64(872468488)},
		{"ComparisonStyle", number, int64(196609)},
		{"SqlCharSet", number, int64(1)},
		{"SqlCharSetName", text, "iso_1"},
		{"SqlSortOrder", number, int64(52)},
		{"SqlSortOrderName", text, "nocase_iso"},
		{"BuildClrVersion", text, "v4.0.30319"},
		{"ResourceVersion", text, "16.00.1000"},
		{"IsClustered", number, int64(0)},
		{"IsHadrEnabled", number, int64(0)},
		{"HadrManagerStatus", number, int64(0)},
		{"IsIntegratedSecurityOnly", number, int64(0)},
		{"IsFullTextInstalled", number, int64(0)},
		{"IsSingleUser", number, int64(0)},
		{"IsLocalDB", number, int64(0)},
		{"IsPolyBaseInstalled", number, int64(0)},
		{"IsXTPSupported", number, int64(0)},
		{"IsAdvancedAnalyticsInstalled", number, int64(0)},
		{"IsBigDataCluster", number, int64(0)},
		{"IsTempdbMetadataMemoryOptimized", number, int64(0)},
		{"IsServerSuspendedForSnapshotBackup", number, int64(0)},
		{"SuspendedDatabaseCount", number, int64(0)},
		{"FilestreamConfiguredLevel", number, int64(0)},
		{"FilestreamEffectiveLevel", number, int64(0)},
		{"ResourceLastUpdateDateTime", func(v any) bool { _, ok := v.(time.Time); return ok }, nil},
	} {
		got, ok := Eval("SERVERPROPERTY", []any{c.name})
		if !ok || !c.ok(got) {
			t.Errorf("SERVERPROPERTY(%q) = %#v, want a value of its type", c.name, got)
			continue
		}
		if c.want != nil && got != c.want {
			t.Errorf("SERVERPROPERTY(%q) = %#v, want %#v", c.name, got, c.want)
		}
	}
	version, _ := Eval("SERVERPROPERTY", []any{"ProductVersion"})
	major, _ := Eval("SERVERPROPERTY", []any{"ProductMajorVersion"})
	minor, _ := Eval("SERVERPROPERTY", []any{"ProductMinorVersion"})
	build, _ := Eval("SERVERPROPERTY", []any{"ProductBuild"})
	if p := strings.SplitN(version.(string), ".", 4); len(p) != 4 || p[0] != major || p[1] != minor || p[2] != build {
		t.Errorf("ProductVersion %v and its parts %v.%v.%v disagree", version, major, minor, build)
	}
}

// A name SQL Server does not know is NULL there, and so are the properties that name a thing the gateway does not have; the name is read in any case, with the spaces after it ignored and none before it.
func TestServerPropertyIsNullForAnyOtherNameAndReadsTheNameAsSQLServerDoes(t *testing.T) {
	for _, name := range []any{
		"zzz", "", " ", " Edition", "\tEdition", "Edition\t", "Edition\r", "Edition\u00a0", "Edition x", "Editions", "Product", "ProductMajor",
		"InstanceName", "NumLicenses", "ProductUpdateLevel", "ProductUpdateReference", "ProductUpdateType", "ProductBuildType",
		"InstanceDefaultDataPath", "InstanceDefaultLogPath", "InstanceDefaultBackupPath", "FilestreamShareName",
		"IsExternalAuthenticationOnly", "IsExternalScriptsEnabled", nil, int64(1), 1.5, []byte("Edition"),
	} {
		if got, ok := Eval("SERVERPROPERTY", []any{name}); !ok || got != nil {
			t.Errorf("SERVERPROPERTY(%#v) = %#v, want NULL", name, got)
		}
	}
	if got, ok := Eval("SERVERPROPERTY", nil); !ok || got != nil {
		t.Errorf("SERVERPROPERTY() = %#v, want NULL", got)
	}
	for _, name := range []string{"edition", "EDITION", "eDiTiOn", "Edition ", "Edition      "} {
		if got, _ := Eval("SERVERPROPERTY", []any{name}); got != "Developer Edition (64-bit)" {
			t.Errorf("SERVERPROPERTY(%q) = %#v, want the edition", name, got)
		}
	}
}
