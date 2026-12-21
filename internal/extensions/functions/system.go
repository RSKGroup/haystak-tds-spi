// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"time"
)

func init() {
	register("SERVERPROPERTY", func(a []any) any { return serverProperty(argStr(a, 0)) })
	register("FULLTEXTSERVICEPROPERTY", func([]any) any { return int64(0) })
	register("DATABASEPROPERTYEX", func(a []any) any { return databaseProperty(argStr(a, 1)) })
	register("NEWID", func([]any) any { return newID() })
	register("ASSEMBLYPROPERTY", func(a []any) any { return assemblyProperty(a) })
	// no identity tracking: NULL outside scope. The ERROR_* family is env-resolved (it reads the caught
	// error from the request context inside a CATCH block) -- see internal/exec/value.go.
	register("SCOPE_IDENTITY", nilFn)
	register("IDENT_CURRENT", nilFn)
	register("NEWSEQUENTIALID", func([]any) any { return newID() })
	register("XACT_STATE", func([]any) any { return int64(0) }) // no active transaction
	register("CURSOR_STATUS", func([]any) any { return int64(-3) })
	register("CONNECTIONPROPERTY", func(a []any) any {
		switch strings.ToLower(argStr(a, 0)) {
		case "net_transport":
			return "TCP"
		case "protocol_type":
			return "TSQL"
		case "local_net_address":
			return "127.0.0.1"
		case "local_tcp_port":
			return int64(1433)
		case "client_net_address":
			return "127.0.0.1"
		}
		return nil
	})
}

func nilFn([]any) any { return nil }

// newID is NEWID(): a random v4 GUID in SQL Server's uppercase form.
func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return strings.ToUpper(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]))
}

// productVersion is the version the gateway answers as ProductVersion (SQL Server 2022 RTM); the major version, the minor version and the build are read from it, so the four answers cannot differ.
const productVersion = "16.0.1000.6"

const (
	productLevel   = "RTM"
	productEdition = "Developer Edition (64-bit)"
)

// serverBanner is the text of @@VERSION in the layout SQL Server gives it (product, level, version, build date, copyright, edition and host); the version, the level and the edition are the ones SERVERPROPERTY answers.
const serverBanner = "Microsoft SQL Server 2022 (" + productLevel + ") - " + productVersion + " (X64) \n\tOct  8 2022 05:58:25 \n\tCopyright (C) 2022 Microsoft Corporation\n\t" + productEdition + " on Windows 10.0 <X64>"

// serverProperty answers SERVERPROPERTY(name) with the values native GUIs read on connect. The name is read in any case and with the spaces after it ignored, as SQL Server reads it; a name it does not know (and no name) is NULL, as it is there, and so is the name of the default instance. The properties that name a thing the gateway does not have (the default data, log and backup paths, a Filestream share, a license count, a build type, an update level) are NULL too.
func serverProperty(name string) any {
	switch strings.ToUpper(strings.TrimRight(name, " ")) {
	case "PRODUCTVERSION":
		return productVersion
	case "PRODUCTMAJORVERSION":
		return strings.Split(productVersion, ".")[0]
	case "PRODUCTMINORVERSION":
		return strings.Split(productVersion, ".")[1]
	case "PRODUCTBUILD":
		return strings.Split(productVersion, ".")[2]
	case "PRODUCTLEVEL":
		return productLevel
	case "EDITION":
		return productEdition
	case "EDITIONID":
		return int64(-2117995310) // the id of the Developer edition
	case "ENGINEEDITION":
		return int64(3)
	case "COLLATION":
		return "SQL_Latin1_General_CP1_CI_AS"
	case "LICENSETYPE":
		return "DISABLED"
	case "LCID":
		return int64(1033)
	case "PROCESSID":
		return int64(os.Getpid())
	case "ISCLUSTERED", "ISINTEGRATEDSECURITYONLY", "ISFULLTEXTINSTALLED", "ISHADRENABLED",
		"ISSINGLEUSER", "ISXTPSUPPORTED", "ISLOCALDB", "ISPOLYBASEINSTALLED", "HADRMANAGERSTATUS",
		"ISADVANCEDANALYTICSINSTALLED", "ISBIGDATACLUSTER", "ISTEMPDBMETADATAMEMORYOPTIMIZED",
		"ISSERVERSUSPENDEDFORSNAPSHOTBACKUP", "SUSPENDEDDATABASECOUNT",
		"FILESTREAMCONFIGUREDLEVEL", "FILESTREAMEFFECTIVELEVEL":
		return int64(0)
	case "MACHINENAME", "SERVERNAME", "COMPUTERNAMEPHYSICALNETBIOS":
		return "haystak-tds-spi"
	case "BUILDCLRVERSION":
		return "v4.0.30319"
	case "PATHSEPARATOR":
		return "\\"
	case "COLLATIONID":
		return int64(872468488)
	case "COMPARISONSTYLE":
		return int64(196609)
	case "SQLCHARSET":
		return int64(1)
	case "SQLCHARSETNAME":
		return "iso_1"
	case "SQLSORTORDER":
		return int64(52)
	case "SQLSORTORDERNAME":
		return "nocase_iso"
	case "RESOURCEVERSION":
		return "16.00.1000"
	case "RESOURCELASTUPDATEDATETIME":
		return time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC)
	}
	return nil
}

// databaseProperty answers DATABASEPROPERTYEX(db, property) for an online, read-write, simple-recovery database.
func databaseProperty(name string) any {
	switch strings.ToUpper(name) {
	case "STATUS":
		return "ONLINE"
	case "UPDATEABILITY":
		return "READ_WRITE"
	case "USERACCESS":
		return "MULTI_USER"
	case "RECOVERY":
		return "SIMPLE"
	case "COLLATION":
		return "SQL_Latin1_General_CP1_CI_AS"
	case "LCID":
		return int64(1033)
	case "COMPARISONSTYLE":
		return int64(196609)
	case "SQLSORTORDER":
		return int64(52)
	case "VERSION":
		return int64(904)
	case "MAXSIZEINBYTES":
		return int64(-1)
	case "ISAUTOCREATESTATISTICS", "ISAUTOUPDATESTATISTICS", "ISFULLTEXTENABLED":
		return int64(1)
	case "ISAUTOCLOSE", "ISAUTOSHRINK", "ISINSTANDBY", "ISMERGEPUBLISHED", "ISSUBSCRIBED",
		"ISSYNCWITHBACKUP", "ISTORNPAGEDETECTIONENABLED", "ISPARAMETERIZATIONFORCED",
		"ISANSINULLDEFAULT", "ISANSINULLSENABLED", "ISANSIPADDINGENABLED", "ISANSIWARNINGSENABLED",
		"ISARITHMETICABORTENABLED", "ISCLOSECURSORSONCOMMITENABLED", "ISLOCALCURSORSDEFAULT",
		"ISNULLCONCAT", "ISNUMERICROUNDABORTENABLED", "ISQUOTEDIDENTIFIERSENABLED",
		"ISRECURSIVETRIGGERSENABLED":
		return int64(0)
	}
	return nil
}

const (
	// AssemblyName is the one assembly SQL Server keeps in every database, the one that holds hierarchyid, geometry and geography.
	AssemblyName = "Microsoft.SqlServer.Types"
	// AssemblyCLRName is the name the catalog gives that assembly to the CLR.
	AssemblyCLRName = "microsoft.sqlserver.types, version=16.0.0.0, culture=neutral, publickeytoken=89845dcd8080cc91, processorarchitecture=msil"
)

// assemblyProperty answers ASSEMBLYPROPERTY(assembly, property) for the system assembly; the assembly and the property are read in any case with the spaces after them ignored, and a name or a property it does not know, and a NULL, give NULL.
func assemblyProperty(a []any) any {
	if len(a) != 2 {
		return nil
	}
	if !strings.EqualFold(strings.TrimRight(toStr(a[0]), " "), AssemblyName) {
		return nil
	}
	switch strings.ToUpper(strings.TrimRight(toStr(a[1]), " ")) {
	case "VERSIONMAJOR":
		return int64(16)
	case "VERSIONMINOR", "VERSIONBUILD", "VERSIONREVISION":
		return int64(0)
	case "PUBLICKEY":
		return []byte{0x89, 0x84, 0x5d, 0xcd, 0x80, 0x80, 0xcc, 0x91}
	case "CLRNAME":
		return AssemblyCLRName
	case "SIMPLENAME":
		return AssemblyName
	case "ARCHITECTURE":
		return "msil"
	case "MVID":
		return "DB3C8DDE-5516-4782-8DC2-D90FD30E7EEB"
	}
	return nil
}
