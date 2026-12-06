// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

// arithNullErrors are the errors a session with ARITHABORT OFF and ANSI_WARNINGS OFF answers NULL for: a divide by zero, an overflow, a value past its type, a float with no result.
var arithNullErrors = map[int]bool{220: true, 232: true, 242: true, 244: true, 248: true, 3623: true, 8115: true, 8134: true}

// arithNull is NULL in place of the value of an arithmetic error where the session asks for it, and v and err as they were otherwise.
func (e *Env) arithNull(v any, err error) (any, error) {
	if err != nil && e != nil && e.ArithNull && arithNullErrors[errNumber(err)] {
		return nil, nil
	}
	return v, err
}
