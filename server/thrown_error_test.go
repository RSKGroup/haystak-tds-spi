// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"encoding/binary"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// THROW, RAISERROR, a THROW of a caught error and the errors of a DROP reach the client under the number, class and state SQL Server sends (1536). Each row is the Msg, Level and State SQL Server 2022 printed for the batch.
func TestAThrownErrorIsSentUnderItsNumberClassAndState(t *testing.T) {
	for _, c := range []struct {
		sql                  string
		number, class, state int
	}{
		{"THROW 50001, 'boom', 1", 50001, 16, 1},
		{"THROW 50001, 'boom', 7", 50001, 16, 7},
		{"THROW 60000, 'x', 255", 60000, 16, 255},
		{"RAISERROR('x', 16, 1)", 50000, 16, 1},
		{"RAISERROR('x', 11, 1)", 50000, 11, 1},
		{"RAISERROR('x', 15, 3)", 50000, 15, 3},
		{"BEGIN TRY DROP TABLE nosuchx END TRY BEGIN CATCH THROW END CATCH", 3701, 11, 5},
		{"BEGIN TRY DROP VIEW tDrop END TRY BEGIN CATCH THROW END CATCH", 3705, 16, 1},
		{"BEGIN TRY SELECT 1/0 END TRY BEGIN CATCH THROW END CATCH", 8134, 16, 1},
		{"BEGIN TRY THROW 50002, 'inner', 4 END TRY BEGIN CATCH THROW END CATCH", 50002, 16, 4},
		{"BEGIN TRY DROP TABLE nosuchx END TRY BEGIN CATCH THROW 50003, 'wrapped', 2 END CATCH", 50003, 16, 2},
		{"BEGIN TRY DROP TABLE nosuchx END TRY BEGIN CATCH DECLARE @m nvarchar(200) = ERROR_MESSAGE(); RAISERROR(@m, 16, 1) END CATCH", 50000, 16, 1},
		{"DROP TABLE nosuchx", 3701, 11, 5},
		{"DROP VIEW tDrop", 3705, 16, 1},
		{"DROP TABLE a.b.c.d", 117, 15, 1},
		{"DROP VIEW master.dbo.tDrop", 166, 15, 1},
	} {
		b := inmem.New()
		if _, _, err := engine.Exec(context.Background(), b, "CREATE TABLE dbo.tDrop (a int)"); err != nil {
			t.Fatal(err)
		}
		_, _, err := engine.Exec(context.Background(), b, c.sql)
		if err == nil {
			t.Errorf("%s: no error", c.sql)
			continue
		}
		out := errorResponse(err)
		number, state, class := int(binary.LittleEndian.Uint32(out[3:7])), int(out[7]), int(out[8])
		if number != c.number || class != c.class || state != c.state {
			t.Errorf("%s: Msg %d Level %d State %d, want Msg %d Level %d State %d", c.sql, number, class, state, c.number, c.class, c.state)
		}
	}
}
