// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

var dropObjects = map[string]struct{ typ, word string }{
	"TABLE": {"U", "table"}, "VIEW": {"V", "view"}, "PROCEDURE": {"P", "procedure"}, "FUNCTION": {"FN", "function"},
}

// dropIfExists runs DROP <object> IF EXISTS: an object that is there goes through the plain DROP, one that is not answers nothing, one of another kind is Msg 3705. Kinds the gateway never holds (index, schema, trigger, sequence, synonym, type) are never there.
func dropIfExists(ctx context.Context, b tds.Backend, sql string) (bool, error) {
	d, ok := batch.ParseDropIf(sql)
	if !ok {
		return false, nil
	}
	var first error
	for _, name := range d.Names {
		if err := dropNameIfExists(ctx, b, d.Object, name); err != nil && first == nil {
			first = err // SQL Server goes on to the next name after one it refuses
		}
	}
	return true, first
}

func dropNameIfExists(ctx context.Context, b tds.Backend, object, name string) error {
	if object == "DATABASE" {
		return dropDatabaseIfExists(ctx, b, name)
	}
	want, known := dropObjects[object]
	db, schema, obj, ok := exec.SplitObjectName(name)
	if !known || !ok || (schema != "" && !strings.EqualFold(schema, "dbo")) {
		return nil
	}
	if db != "" && object != "TABLE" {
		return &procError{number: 166, state: 1, msg: "'DROP " + object + "' does not allow specifying the database name as a prefix to the object name."}
	}
	plain := "DROP " + object + " " + name
	if strings.HasPrefix(obj, "#") {
		if !sessionTemp(ctx)(obj) {
			return nil
		}
		return dropOfKind(ctx, b, object, plain, "U", want.typ, name)
	}
	if db != "" {
		target := databaseNamed(ctx, b, db)
		if target == "" {
			return nil
		}
		ctx = WithDatabase(ctx, target)
	}
	return dropOfKind(ctx, b, object, plain, kindOf(ctx, b, obj), want.typ, name)
}

func dropOfKind(ctx context.Context, b tds.Backend, object, plain, have, want, name string) error {
	if have == want {
		_, _, err := queryOne(ctx, b, plain)
		return err
	}
	for o, k := range dropObjects {
		if k.typ == have {
			written := strings.NewReplacer("[", "", "]", "", "\"", "").Replace(strings.TrimSpace(name))
			return &procError{number: 3705, state: 1, msg: "Cannot use DROP " + object + " with '" + written + "' because '" + written + "' is a " + k.word + ". Use DROP " + o + "."}
		}
	}
	return nil
}

// kindOf is the type code of the user table, view, procedure or function a bare name names in the session's database, "" where it names none.
func kindOf(ctx context.Context, b tds.Backend, obj string) string {
	schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: currentDB(ctx)})
	if err != nil {
		return ""
	}
	id := exec.CatalogObjectID(exec.ObjectScope{DB: currentDB(ctx), System: isSystemView, Temp: sessionTemp(ctx), Schema: schema, Routine: listRoutines(ctx, b, currentDB(ctx))})
	for _, typ := range []string{"U", "V", "P", "FN"} {
		if _, found := id(obj, typ, true); found {
			return typ
		}
	}
	return ""
}

// databaseNamed is the backend's spelling of the database a name gives, "" where it has none of that name.
func databaseNamed(ctx context.Context, b tds.Backend, name string) string {
	if dbs, err := databaseNames(ctx, b); err == nil && len(dbs) > 0 {
		return sessionCatalog(dbs, name)
	}
	if strings.EqualFold(name, currentDB(ctx)) {
		return currentDB(ctx)
	}
	return ""
}

func dropDatabaseIfExists(ctx context.Context, b tds.Backend, name string) error {
	_, _, obj, ok := exec.SplitObjectName(name)
	if !ok || databaseNamed(ctx, b, obj) == "" {
		return nil
	}
	_, _, err := queryOne(ctx, b, "DROP DATABASE "+name)
	return err
}
