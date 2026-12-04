// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import "github.com/RSKGroup/haystak-tds-spi/tds"

// A COALESCE, CASE or IIF of nothing but the NULL constant has no type, and NULLIF needs the type of its first argument; SQL Server stops at compile.

func nullOnlyClash(ve *tds.ValueExpr) error {
	switch {
	case ve.Kind == tds.ValCase:
		for _, w := range ve.Whens {
			if !isNullLit(w.Result) {
				return nil
			}
		}
		if ve.Else != nil && !isNullLit(ve.Else) {
			return nil
		}
		return &sqlError{8133, "At least one of the result expressions in a CASE specification must be an expression other than the NULL constant."}
	case ve.Kind == tds.ValFunc && ve.Func == "COALESCE" && len(ve.Args) > 0:
		for _, a := range ve.Args {
			if !isNullLit(a) {
				return nil
			}
		}
		return &sqlError{4127, "At least one of the arguments to COALESCE must be an expression that is not the NULL constant."}
	case ve.Kind == tds.ValFunc && ve.Func == "NULLIF" && len(ve.Args) == 2 && isNullLit(ve.Args[0]):
		return &sqlError{4151, "The type of the first argument to NULLIF cannot be the NULL constant because the type of the first argument has to be known."}
	}
	return nil
}
