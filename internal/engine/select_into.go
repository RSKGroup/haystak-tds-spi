// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// numberedError is an error of a temporary-table statement under SQL Server's number; the server gives it its class and state.
type numberedError struct {
	number int
	msg    string
}

func (e *numberedError) Error() string  { return e.msg }
func (e *numberedError) SQLNumber() int { return e.number }

// execSelectInto runs SELECT ... INTO #t: the SELECT without its INTO (read as a query, so its columns keep their names), then the temporary table of the columns it described holding the rows it answered, whose count is the rows affected.
func execSelectInto(ctx context.Context, b tds.Backend, sql string) (bool, int64, error) {
	s := tempStoreFrom(ctx)
	if s == nil {
		return false, 0, nil
	}
	target, rest, ok := batch.SelectInto(sql)
	if !ok {
		return false, 0, nil
	}
	name := strings.Trim(target, "[]\"")
	switch {
	case strings.HasPrefix(name, "@"):
		return true, 0, &numberedError{102, "Incorrect syntax near '" + name + "'."}
	case strings.HasPrefix(name, "#@"):
		return true, 0, &numberedError{102, "Incorrect syntax near '" + name[1:] + "'."}
	case !isTempName(name):
		return false, 0, nil
	}
	if s.exists(name) {
		return true, 0, &numberedError{2714, "There is already an object named '" + name + "' in the database."}
	}
	var ident *identityCall
	if strings.Contains(strings.ToUpper(sql), "IDENTITY") {
		var err error
		if sql, ident, err = takeIdentity(sql, name); err != nil {
			return true, 0, err
		}
		if ident != nil {
			_, rest, _ = batch.SelectInto(sql)
		}
	}
	rs, err := selectQuery(ctx, b, rest)
	if err != nil || rs == nil {
		return true, 0, err
	}
	cols, data, err := materialize(rs)
	if err != nil {
		return true, 0, err
	}
	for _, c := range cols {
		if c.Name == "" {
			return true, 0, &numberedError{1038, "An object or column name is missing or empty. For SELECT INTO statements, verify each column has a name. For other statements, look for empty alias names. Aliases defined as \"\" or [] are not allowed. Change the alias to a valid name."}
		}
	}
	def := &tempDef{}
	seen := map[string]bool{}
	numbered := -1
	var numbers []int64
	var next int64
	if ident != nil {
		for i, c := range cols {
			if strings.EqualFold(c.Name, ident.alias) {
				numbered = i
				break
			}
		}
		if numbers, next, err = ident.number(len(data)); err != nil {
			return true, 0, err
		}
	}
	for i, c := range cols {
		key := strings.ToLower(c.Name)
		if seen[key] {
			return true, 0, &numberedError{2705, "Column names in each table must be unique. Column name '" + c.Name + "' in table '" + name + "' is specified more than once."}
		}
		seen[key] = true
		typ := c.Type
		if typ.Kind == types.Unknown {
			typ = types.Type{Kind: types.Int32, Name: "int", NonNull: false}
		}
		typ.Nullable, typ.NonNull = !typ.NonNull || c.Identity, false // a column that carries an identity stays nullable
		def.cols = append(def.cols, catalog.Column{Name: c.Name, Type: typ, Identity: i == numbered})
		def.decls = append(def.decls, castable(declOf(typ)))
		def.seed = append(def.seed, 1)
		def.origin = append(def.origin, 1)
		def.step = append(def.step, 1)
		if i == numbered {
			def.cols[i].Type.Nullable = false
			def.seed[i], def.step[i], def.origin[i] = next, ident.incr, ident.seed
			for r := range data {
				data[r][i] = numbers[r]
			}
		}
	}
	s.create(&catalog.Table{Name: name, Columns: def.cols}, def)
	n, err := s.insertRows(ctx, b, name, nil, data)
	return true, n, err
}

// declOf is the declaration of a column's type as a CREATE TABLE writes it: a length for the character and binary types (max past what a declaration holds), precision and scale for a decimal, the scale of a time that declares one.
func declOf(t types.Type) string {
	name := systypes.Name(t)
	switch name {
	case "char", "varchar", "nchar", "nvarchar", "binary", "varbinary":
		limit := 8000
		if name == "nchar" || name == "nvarchar" {
			limit = 4000
		}
		switch {
		case t.MaxLen > 0 && t.MaxLen <= limit:
			return name + "(" + strconv.Itoa(t.MaxLen) + ")"
		case name == "char" || name == "nchar" || name == "binary":
			return ""
		}
		return name + "(max)"
	case "decimal", "numeric":
		p, sc := systypes.PrecScale(t)
		return name + "(" + strconv.FormatInt(p, 10) + "," + strconv.FormatInt(sc, 10) + ")"
	case "time", "datetime2", "datetimeoffset":
		if t.ScaleDeclared || t.Scale > 0 {
			return name + "(" + strconv.Itoa(t.Scale) + ")"
		}
	}
	return name
}
