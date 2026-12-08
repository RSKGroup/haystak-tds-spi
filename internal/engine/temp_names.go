// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// nameAt is a name a CREATE TABLE or an ALTER TABLE gives, in the order it was written: kind is 'K' for a key, 'D' for a DEFAULT, 'C' for a CHECK, 'F' for a FOREIGN KEY and 'I' for an index; cluster is whether a key or an index is clustered.
type nameAt struct {
	name    string
	kind    byte
	cluster bool
}

// couldNotCreateIndex is Msg 1750 as it follows a name taken, a duplicate key or an index of the name, which has state 1.
var couldNotCreateIndex = withState(1750, "Could not create constraint or index. See previous errors.", 1)

// note records a name as written; an empty name is not one.
func (d *tempDef) note(name string, kind byte, cluster bool) {
	if name != "" {
		d.named = append(d.named, nameAt{name, kind, cluster})
	}
}

// nameErrors is what SQL Server lists first when it reads the names of a CREATE TABLE or an ALTER TABLE: Msg 8166 for each constraint name that starts with #, then Msg 8168 for each name that an earlier one of the statement already has (an index name that is repeated has state 1).
func (d *tempDef) nameErrors() []error {
	var errs []error
	for _, n := range d.named {
		if n.kind != 'I' && strings.HasPrefix(n.name, "#") {
			errs = append(errs, &numberedError{8166, "Constraint name '" + n.name + "' not permitted. Constraint names cannot begin with a number sign (#)."})
		}
	}
	seen := map[string]bool{}
	for _, n := range d.named {
		key := strings.ToLower(n.name)
		if seen[key] {
			state := uint8(0)
			if n.kind == 'I' {
				state = 1
			}
			errs = append(errs, withState(8168, "Cannot create, drop, enable, or disable more than one constraint, column, index, or trigger named '"+n.name+"' in this context. Duplicate names are not allowed.", state))
		}
		seen[key] = true
	}
	return errs
}

// keyOrder is the order SQL Server makes the keys of the statement in: the clustered one, then the others from the last written to the first.
func (d *tempDef) keyOrder() []int {
	for ki := range d.keys {
		d.keys[ki].ord = -ki
	}
	return keyOrder(d.keys)
}

// madeOrder is the names of the statement's constraints and indexes in the order SQL Server makes them: the keys and indexes (the clustered one first, then from the last written to the first), then the DEFAULTs and CHECKs in the order written.
func (d *tempDef) madeOrder() []string {
	var out []string
	first := -1
	for i, n := range d.named {
		if (n.kind == 'K' || n.kind == 'I') && n.cluster {
			first = i
			out = append(out, n.name)
			break
		}
	}
	for i := len(d.named) - 1; i >= 0; i-- {
		if n := d.named[i]; (n.kind == 'K' || n.kind == 'I') && i != first {
			out = append(out, n.name)
		}
	}
	for _, n := range d.named {
		if n.kind == 'D' || n.kind == 'C' {
			out = append(out, n.name)
		}
	}
	return out
}

// takenName is Msg 2714 with Msg 1750 after it for the first constraint the statement makes whose name a temporary table that the statement can see already has: all of them share the names of the database's objects.
func (d *tempDef) takenName(s *tempStore) error {
	for _, n := range d.madeOrder() {
		if s.objectNamed(n) {
			return exec.ErrorList([]error{withState(2714, "There is already an object named '"+n+"' in the database.", 5), couldNotCreateIndex})
		}
	}
	return nil
}

// refusal is the error SQL Server gives for the CREATE TABLE as read, nil for one it makes: Msg 8147 and the names first (Msg 8166 and 8168, which the errors that follow are added to), then the errors of the keys, the computed columns, the CHECKs and the DEFAULTs, then, for a # table, the first name a table of the session already has.
func (d *tempDef) refusal(ctx context.Context, b tds.Backend, s *tempStore, variable bool) error {
	rest := d.err
	if rest == nil {
		rest = d.typeComputed(ctx, b)
	}
	if rest == nil {
		rest = d.checkChecks(ctx, b)
	}
	if rest == nil {
		rest = refuseDefaults(ctx, b, d.cols, d.decls)
	}
	if head := append(append([]error(nil), d.lead...), d.bad...); len(head) > 0 {
		if rest != nil {
			head = append(head, exec.SplitErrors(rest)...)
		}
		return exec.ErrorList(head)
	}
	if rest != nil || variable {
		return rest
	}
	return d.takenName(s)
}
