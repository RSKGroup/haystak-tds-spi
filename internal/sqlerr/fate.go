// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlerr

import "errors"

// Fate is what an error does to the batch that raised it, as SQL Server 2022 answers each.
type Fate uint8

const (
	// Batch ends the batch and leaves its transaction alone: the default for an error not listed, and what THROW and a name that is not found at run time do.
	Batch Fate = iota
	// Statement ends only the statement that raised it: the statements after it run.
	Statement
	// BatchRollback ends the batch and rolls its transaction back: a conversion that fails, or a name already taken.
	BatchRollback
)

// statementErrors end their statement and no more.
var statementErrors = map[int]bool{
	8134: true, 8115: true, 220: true, 232: true, 242: true, 535: true, 517: true,
	2627: true, 2601: true, 515: true, 547: true, 2628: true, 8152: true, 512: true,
	3701: true, 3705: true, 2812: true, 266: true, 3902: true, 3903: true, 6401: true, 3930: true,
}

// rollbackErrors end the batch and roll its transaction back (a USE of a database that is not there among them).
var rollbackErrors = map[int]bool{
	245: true, 241: true, 8114: true, 8169: true, 295: true, 235: true, 289: true, 281: true,
	3623: true, 2714: true, 3931: true, 911: true,
}

// FateOf is what err does to its batch: an error that knows its own says so with SQLFate (RAISERROR ends its statement, THROW its batch), the others by their number.
func FateOf(err error) Fate {
	var own interface{ SQLFate() Fate }
	if errors.As(err, &own) {
		return own.SQLFate()
	}
	var numbered interface{ SQLNumber() int }
	if errors.As(err, &numbered) {
		switch n := numbered.SQLNumber(); {
		case statementErrors[n]:
			return Statement
		case rollbackErrors[n]:
			return BatchRollback
		}
	}
	return Batch
}

// compileErrors are the errors of class 16 that SQL Server finds while it binds the names of the batch.
var compileErrors = map[int]bool{
	8120: true, 8121: true, 8127: true, 1011: true, 205: true, 209: true, 116: true, 2705: true, 2715: true,
	911: true, 2717: true, 8156: true, 447: true, 448: true, 108: true, 243: true, 4104: true,
}

// found is whether err says for itself that SQL Server found it while it read the batch: a name made twice is Msg 2714 then and again as the batch runs.
func found(err error) bool {
	var own interface{ SQLCompiled() bool }
	return errors.As(err, &own) && own.SQLCompiled()
}

// Compile is whether err is one SQL Server finds while it reads the batch, before any statement of it runs: the errors of class 15 and the ones that bind a name or a type.
func Compile(err error) bool {
	if found(err) {
		return true
	}
	var numbered interface{ SQLNumber() int }
	if !errors.As(err, &numbered) {
		return false
	}
	n := numbered.SQLNumber()
	return class15[n] || compileErrors[n]
}

// Immune is whether SET XACT_ABORT ON leaves the error alone outside a TRY block: a RAISERROR, and a DROP of a name that is not there.
func Immune(err error) bool {
	var raised interface{ Raised() bool }
	if errors.As(err, &raised) && raised.Raised() {
		return true
	}
	var numbered interface{ SQLNumber() int }
	return errors.As(err, &numbered) && numbered.SQLNumber() == 3701
}

// Scope is whether err ends the call it was raised in and no more: an error SQL Server finds while it reads the text of an EXEC, or a name that is not found while a procedure runs, ends that call, and the batch that called it goes on.
func Scope(err error) bool {
	var numbered interface{ SQLNumber() int }
	if errors.As(err, &numbered) {
		n := numbered.SQLNumber()
		return n != 911 && (n == 207 || n == 208 || n == 213 || Compile(err)) // a USE of a database that is not there ends the batch that ran it
	}
	return false
}

// Parse is whether err is one SQL Server finds while it parses the text of a statement (the errors of class 15, and a size a type does not take): SET XACT_ABORT ON does not end the batch that ran the text.
func Parse(err error) bool {
	if found(err) {
		return true
	}
	var numbered interface{ SQLNumber() int }
	if !errors.As(err, &numbered) {
		return false
	}
	n := numbered.SQLNumber()
	return class15[n] || n == 2717
}
