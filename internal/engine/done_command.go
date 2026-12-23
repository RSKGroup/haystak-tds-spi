// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import "github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"

// The command SQL Server puts in the DONE of a statement that counts rows: a driver reads the count of an update from a DONE that names one of these.
const (
	cmdSelectInto uint16 = 194
	cmdInsert     uint16 = 195
	cmdDelete     uint16 = 196
	cmdUpdate     uint16 = 197
)

// doneCommand is the command SQL Server names a statement by in its DONE, for a statement that writes rows; 0 for any other.
func doneCommand(sql string) uint16 {
	switch leadKeyword(sql) {
	case "INSERT":
		return cmdInsert
	case "UPDATE":
		return cmdUpdate
	case "DELETE":
		return cmdDelete
	case "SELECT", "WITH":
		if _, _, into := batch.SelectInto(sql); into {
			return cmdSelectInto
		}
	}
	return 0
}
