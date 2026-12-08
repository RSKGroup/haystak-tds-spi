// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"
	"sync"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	collationsOnce sync.Once
	collations     map[string]string
)

// defaultCollation is the collation DATABASE_DEFAULT and CATALOG_DEFAULT name.
const defaultCollation = "SQL_Latin1_General_CP1_CI_AS"

// CanonicalCollation is the name SQL Server prints for a COLLATE name written in any case, and false where it lists no such collation; DATABASE_DEFAULT and CATALOG_DEFAULT are the default collation.
func CanonicalCollation(name string) (string, bool) {
	collationsOnce.Do(func() {
		collations = map[string]string{"database_default": defaultCollation, "catalog_default": defaultCollation}
		for base, class := range collationBases {
			for _, sfx := range strings.Fields(collationClasses[class]) {
				collations[strings.ToLower(base+sfx)] = base + sfx
			}
		}
	})
	c, ok := collations[strings.ToLower(name)]
	return c, ok
}

func knownCollation(name string) bool {
	_, ok := CanonicalCollation(name)
	return ok
}

// collateOperandName is the SQL type of an operand a COLLATE follows, and whether it is a text, which is the only type SQL Server takes the clause on.
func collateOperandName(ve *tds.ValueExpr, env *Env) (string, bool) {
	if isNullLiteral(ve) {
		return "NULL", false
	}
	if ve.Kind == tds.ValLit && ve.LitType == nil {
		switch n := ve.Lit.(type) {
		case int64:
			if ve.Dec != nil || n < -2147483648 || n > 2147483647 {
				return "numeric", false
			}
			return "int", false
		case float64:
			if ve.Dec != nil {
				return "numeric", false
			}
			return "float", false
		case []byte:
			return "varbinary", false
		}
		return "", true
	}
	if ve.Kind == tds.ValCast {
		switch name := strings.ToLower(ve.Cast); name {
		case "varchar", "nvarchar", "char", "nchar", "text", "ntext", "sysname":
			return "", true
		default:
			return name, false
		}
	}
	t := exprType(ve, env.srcCols, env.srcIdx)
	if hasAggCall(ve) {
		t = aggExprType(ve, env.srcCols, env.srcIdx)
	}
	if name := typeName(t); name != "" {
		return name, false
	}
	switch t.Kind {
	case types.Bool:
		return "bit", false
	case types.UUID:
		return "uniqueidentifier", false
	case types.Bytes:
		return fallbackName(t.Name, "varbinary"), false
	case types.Time:
		name, _ := temporalType(ve, env)
		return name, false
	case types.Unknown:
		return "NULL", false
	}
	return "", true
}

// collateClash is Msg 447 for a COLLATE on an operand that is not a text, and Msg 448 for a text operand whose collation is not one SQL Server lists; SQL Server finds both before any row is read.
func collateClash(q *tds.Query, env *Env) error {
	for _, ve := range q.Collated {
		if name, text := collateOperandName(ve, env); !text {
			return &sqlError{447, "Expression type " + name + " is invalid for COLLATE clause."}
		}
		if !knownCollation(ve.Collate) {
			return &sqlError{448, "Invalid collation '" + ve.Collate + "'."}
		}
	}
	return nil
}
