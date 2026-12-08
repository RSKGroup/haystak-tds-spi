// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

// stateNumbered is an error that sends the state it names, for a number whose state depends on what the statement named.
type stateNumbered struct {
	numberedError
	state uint8
}

func (e *stateNumbered) SQLState() uint8 { return e.state }

// withState is the error of the number and the message given, sent with the state SQL Server gives it there.
func withState(number int, msg string, state uint8) error {
	return &stateNumbered{numberedError{number, msg}, state}
}
