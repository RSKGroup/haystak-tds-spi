// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

var dropObjects = map[string]struct{ typ, word string }{
	"TABLE": {"U", "table"}, "VIEW": {"V", "view"}, "PROCEDURE": {"P", "procedure"}, "FUNCTION": {"FN", "function"},
}

// dropByType is the DROP word and the name of each kind of object a DROP of another kind finds in the name's place.
var dropByType = func() map[string]struct{ object, word string } {
	m := map[string]struct{ object, word string }{}
	for object, k := range dropObjects {
		m[k.typ] = struct{ object, word string }{object, k.word}
	}
	return m
}()

// dropIfExists runs DROP <object> IF EXISTS: an object that is there goes through the plain DROP, one that is not answers nothing, one of another kind is Msg 3705. Kinds the gateway never holds (index, schema, trigger, sequence, synonym, type) are never there.
func dropIfExists(ctx context.Context, b tds.Backend, sql string) (bool, error) {
	d, ok := batch.ParseDropIf(sql)
	if !ok {
		return false, nil
	}
	if _, known := dropObjects[d.Object]; known {
		if err := tooManyParts(d.Names); err != nil {
			return true, err
		}
	}
	var errs []error
	for _, name := range d.Names {
		if d.Object == "DATABASE" {
			if err := dropDatabaseIfExists(ctx, b, name); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if err := dropName(ctx, b, d.Object, name, true); err != nil {
			errs = append(errs, err) // SQL Server goes on to the next name after one it refuses
		}
	}
	return true, exec.ErrorList(errs)
}

// dropPlain runs DROP TABLE, VIEW, PROCEDURE or FUNCTION of a list of names: each name that is there and of that kind is dropped, each that is not there is Msg 3701 and each of another kind Msg 3705, all of them in the order written; a name of more than three parts is Msg 117 and nothing is dropped.
func dropPlain(ctx context.Context, b tds.Backend, sql string) (bool, error) {
	d, ok := batch.ParseDrop(sql)
	if !ok {
		return false, nil
	}
	if err := tooManyParts(d.Names); err != nil {
		return true, err
	}
	var errs []error
	for _, name := range d.Names {
		if err := dropName(ctx, b, d.Object, name, false); err != nil {
			errs = append(errs, err)
		}
	}
	return true, exec.ErrorList(errs)
}

// tooManyParts is Msg 117 for the first of the names that has more parts than SQL Server reads (it reads the statement before it drops any), nil if none has.
func tooManyParts(names []string) error {
	for _, name := range names {
		if _, _, _, ok := exec.SplitObjectName(name); !ok && batch.PlainName(name) {
			written := strings.NewReplacer("[", "", "]", "", "\"", "").Replace(strings.TrimSpace(name))
			return &procError{number: 117, state: 1, msg: "The object name '" + written + "' contains more than the maximum number of prefixes. The maximum is 2."}
		}
	}
	return nil
}

func dropName(ctx context.Context, b tds.Backend, object, name string, ifExists bool) error {
	want, known := dropObjects[object]
	db, schema, obj, ok := exec.SplitObjectName(name)
	if !known || !ok {
		return nil
	}
	written := strings.NewReplacer("[", "", "]", "", "\"", "").Replace(strings.TrimSpace(name))
	if db != "" && object != "TABLE" {
		return &procError{number: 166, state: 1, msg: "'DROP " + object + "' does not allow specifying the database name as a prefix to the object name."}
	}
	have, listed := "", true
	switch {
	case strings.HasPrefix(obj, "#"):
		if strings.EqualFold(db, "tempdb") {
			written = obj
		}
		if sessionTemp(ctx)(obj) {
			have = "U"
		}
	case schema != "" && !strings.EqualFold(schema, "dbo"): // every object the gateway holds is in dbo
	default:
		if db != "" {
			target := databaseNamed(ctx, b, db)
			if target == "" {
				break
			}
			ctx = WithDatabase(ctx, target)
		}
		have, listed = kindListed(ctx, b, obj)
	}
	switch {
	case !listed: // the backend lists no objects: the drop is tried as it was before
		if ifExists {
			return nil
		}
		return execDrop(ctx, b, object, obj)
	case have == want.typ:
		return execDrop(ctx, b, object, obj)
	case have == "":
		if ifExists {
			return nil
		}
		return &procError{number: 3701, state: 5, msg: "Cannot drop the " + want.word + " '" + written + "', because it does not exist or you do not have permission."}
	}
	other := dropByType[have]
	return &procError{number: 3705, state: 1, msg: "Cannot use DROP " + object + " with '" + written + "' because '" + written + "' is a " + other.word + ". Use DROP " + other.object + "."}
}

// execDrop drops the table, view, procedure or function a bare name names in the session's database; a temporary table is dropped from the session's own store.
func execDrop(ctx context.Context, b tds.Backend, object, obj string) error {
	if object != "TABLE" {
		store, ok := b.(tds.RoutineStore)
		if !ok {
			return tds.ErrUnsupported
		}
		return routines.Drop(ctx, store, currentDB(ctx), obj)
	}
	if s := tempStoreFrom(ctx); s != nil && isTempName(obj) {
		s.drop(obj)
		return nil
	}
	d, ok := b.(tds.DDL)
	if !ok {
		return tds.ErrUnsupported
	}
	return d.DropTable(ctx, obj)
}

// kindOf is the type code of the user table, view, procedure or function a bare name names in the session's database, "" where it names none.
func kindOf(ctx context.Context, b tds.Backend, obj string) string {
	kind, _ := kindListed(ctx, b, obj)
	return kind
}

// kindListed is kindOf and whether the backend could be read: listed is false where it could not.
func kindListed(ctx context.Context, b tds.Backend, obj string) (kind string, listed bool) {
	schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: currentDB(ctx)})
	if err != nil {
		return "", false
	}
	id := exec.CatalogObjectID(exec.ObjectScope{DB: currentDB(ctx), System: isSystemView, Temp: sessionTemp(ctx), Schema: schema, Routine: listRoutines(ctx, b, currentDB(ctx))})
	for _, typ := range []string{"U", "V", "P", "FN"} {
		if _, found := id(obj, typ, true); found {
			return typ, true
		}
	}
	return "", true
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
