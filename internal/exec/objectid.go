// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// ObjectScope is what OBJECT_ID reads a name against: the objects of the current database, the system views, and the session's temporary tables.
type ObjectScope struct {
	DB      string
	System  func(schema, name string) bool // a view of the sys or INFORMATION_SCHEMA schema
	Temp    func(name string) bool         // a temporary table of the session
	Schema  catalog.Schema
	Routine []*tds.Routine
}

// ObjectIDFunc is OBJECT_ID: the id of the object a name names, false where SQL Server answers NULL. typ is the optional second argument, hasType whether there was one.
type ObjectIDFunc func(name, typ string, hasType bool) (int64, bool)

// CatalogObjectID builds the OBJECT_ID resolver over a database's tables, constraints and routines, the system views and the session's temporary tables.
func CatalogObjectID(sc ObjectScope) ObjectIDFunc {
	list, _ := catalogObjects(sc.Schema, sc.Routine)
	kinds := map[string]string{}
	for _, n := range list {
		if sc.DB != "" {
			if t := n.o.table; t.Catalog != "" && !strings.EqualFold(t.Catalog, sc.DB) {
				continue
			}
		}
		kinds[strings.ToLower(n.name)] = n.o.kind
	}
	return func(name, typ string, hasType bool) (int64, bool) {
		db, schema, obj, ok := splitObjectName(name)
		if !ok {
			return 0, false
		}
		typ = strings.ToUpper(strings.TrimRight(typ, " "))
		sysSchema := strings.EqualFold(schema, "sys") || strings.EqualFold(schema, "INFORMATION_SCHEMA")
		switch {
		case strings.EqualFold(db, "tempdb"):
			if sc.Temp == nil || !sc.Temp(obj) || (hasType && typ != "U") {
				return 0, false
			}
			return -functions.ObjectID(obj), true
		case sysSchema:
			if sc.System == nil || !sc.System(schema, obj) || (hasType && typ != "V" && typ != "S") {
				return 0, false
			}
			return functions.ObjectID(obj), true
		case db != "" && !strings.EqualFold(db, sc.DB):
			return 0, false
		case schema != "" && !strings.EqualFold(schema, "dbo"):
			return 0, false
		}
		kind, found := kinds[strings.ToLower(obj)]
		if !found || (hasType && !objectTypeMatches(kind, typ)) {
			return 0, false
		}
		return functions.ObjectID(obj), true
	}
}

// objectTypeMatches reads the type argument of OBJECT_ID against an object's kind; a function is FN, IF or TF.
func objectTypeMatches(kind, typ string) bool {
	if kind == "FN" {
		return typ == "FN" || typ == "IF" || typ == "TF"
	}
	return kind == typ
}

// SplitObjectName is splitObjectName for the statements that name an object.
func SplitObjectName(s string) (db, schema, obj string, ok bool) { return splitObjectName(s) }

// splitObjectName reads `[db.][schema.]name` with brackets or quotes, db..name and name; ok is false for more than three parts or a text left open.
func splitObjectName(s string) (db, schema, obj string, ok bool) {
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '[', '"':
			end := byte(']')
			if c == '"' {
				end = '"'
			}
			j := strings.IndexByte(s[i+1:], end)
			if j < 0 {
				return "", "", "", false
			}
			cur.WriteString(s[i+1 : i+1+j])
			i += j + 1
		case '.':
			parts = append(parts, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	parts = append(parts, strings.TrimSpace(cur.String()))
	switch len(parts) {
	case 1:
		return "", "", parts[0], true
	case 2:
		return "", parts[0], parts[1], true
	case 3:
		return parts[0], parts[1], parts[2], true
	}
	return "", "", "", false
}
