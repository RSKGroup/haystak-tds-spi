// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"github.com/RSKGroup/haystak-tds-spi/internal/collate"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// opConflictName is how SQL Server names a comparison in Msg 468.
var opConflictName = map[tds.Op]string{
	tds.OpEq: "equal to", tds.OpNe: "not equal to", tds.OpLt: "less than", tds.OpLe: "less than or equal to",
	tds.OpGt: "greater than", tds.OpGe: "greater than or equal to",
}

// operandLabel is the COLLATE an operand carries as a comparison reads it.
var operandLabel = collate.OfOperand

// holdConflict keeps Msg 468 for the operands of one operation, in the order they were written, once the statement has parsed: the first label is set against each later one that names another collation, and the last such conflict is the one SQL Server reports. A name SQL Server does not list is Msg 448, which the engine raises, and which comes first where it was read first.
func (p *parser) holdConflict(op string, labels ...string) {
	for _, ve := range p.collated {
		if _, ok := exec.CanonicalCollation(ve.Collate); !ok {
			return
		}
	}
	if err := exec.Conflict(op, labels...); err != nil && p.collateErr == nil {
		p.collateErr = err
	}
}

// holdSub keeps the conflict of a subquery that is compared: first that of its own set operation, which SQL Server binds first, then its first column against the label of the other operand.
func (p *parser) holdSub(op, label string, sub *tds.Query) {
	if sub.Union != nil {
		var labels []string
		var ops []tds.SetOp
		for a := sub; a != nil; a = a.Union {
			l := ""
			if len(a.Select) > 0 { // a * stands for columns the parser does not list
				l = collate.OfItem(a.Select[0])
			}
			labels = append(labels, l)
			if a.Union != nil {
				ops = append(ops, a.SetOp)
			}
		}
		if err := exec.SetOpConflict(labels, ops); err != nil && p.collateErr == nil {
			p.collateErr = err
		}
	}
	p.holdConflict(op, label, collate.OfQuery(sub))
}
