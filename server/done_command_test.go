// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"
)

// doneTokens names the DONE tokens of a response that holds nothing else but a procedure's return status: the kind, the status word, the command and the count.
func doneTokens(t *testing.T, p []byte) []string {
	t.Helper()
	var out []string
	for len(p) > 0 {
		switch p[0] {
		case 0xFD, 0xFE, 0xFF:
			kind := map[byte]string{0xFD: "DONE", 0xFE: "DONEPROC", 0xFF: "DONEINPROC"}[p[0]]
			out = append(out, fmt.Sprintf("%s %#04x cmd %d n %d", kind, binary.LittleEndian.Uint16(p[1:3]), binary.LittleEndian.Uint16(p[3:5]), binary.LittleEndian.Uint64(p[5:13])))
			p = p[13:]
		case 0x79:
			p = p[5:]
		default:
			t.Fatalf("token %#x in the response", p[0])
		}
	}
	return out
}

// The DONE of an INSERT, UPDATE, DELETE or SELECT INTO names its command and carries its count, as SQL Server sends it, so that a JDBC executeUpdate and executeBatch read the number of rows; with command 0 they read -1 and -2 (2066). Every DONE here is the oracle's: the status, the command and the count of the same statement on SQL Server 2022.
func TestTheDoneOfAStatementThatWroteNamesItsCommand(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	sendBatch(t, c, "CREATE TABLE ut (id int NOT NULL, v varchar(20) NULL)", false)
	for _, k := range []struct {
		sql  string
		want []string
	}{
		{"INSERT ut VALUES (1, 'a')", []string{"DONE 0x0010 cmd 195 n 1"}},
		{"INSERT ut VALUES (2, 'b'), (3, 'c')", []string{"DONE 0x0010 cmd 195 n 2"}},
		{"UPDATE ut SET v = 'x' WHERE id > 1", []string{"DONE 0x0010 cmd 197 n 2"}},
		{"UPDATE ut SET v = 'q' WHERE id = 99", []string{"DONE 0x0010 cmd 197 n 0"}},
		{"DELETE FROM ut WHERE id = 3", []string{"DONE 0x0010 cmd 196 n 1"}},
		{"INSERT ut VALUES (10, 'a'); INSERT ut VALUES (11, 'b')", []string{"DONE 0x0011 cmd 195 n 1", "DONE 0x0010 cmd 195 n 1"}},
		{"SELECT id INTO #u FROM ut", []string{"DONE 0x0010 cmd 194 n 4"}},
		{"WITH c AS (SELECT id FROM ut) SELECT id INTO #w FROM c", []string{"DONE 0x0010 cmd 194 n 4"}},
		{"UPDATE ut SET v = 'm'; DELETE FROM ut WHERE id > 5", []string{"DONE 0x0011 cmd 197 n 4", "DONE 0x0010 cmd 196 n 2"}},
	} {
		if got := doneTokens(t, sendBatch(t, c, k.sql, false)); !reflect.DeepEqual(got, k.want) {
			t.Errorf("%s\n got %v\nwant %v", k.sql, got, k.want)
		}
	}
}

// A write inside sp_executesql, a procedure or an IF carries its command and its count too (2066); SQL Server wraps the statement of a call in a DONEINPROC and ends the call with a DONEPROC, which the gateway has not done, so the token is the gateway's and the command and the count are the oracle's.
func TestTheDoneOfAWriteInsideACallNamesItsCommand(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	sendBatch(t, c, "CREATE TABLE ut (id int NOT NULL, v varchar(20) NULL)", false)
	sendBatch(t, c, "CREATE PROCEDURE ins AS INSERT ut VALUES (30, 'p')", false)
	for _, k := range []struct {
		name string
		resp func() []byte
		want []string
	}{
		{"sp_executesql INSERT", func() []byte { return sendExecuteSQL(t, c, "INSERT ut VALUES (20, 'a')", false) },
			[]string{"DONE 0x0010 cmd 195 n 1"}},
		{"sp_executesql UPDATE", func() []byte { return sendExecuteSQL(t, c, "UPDATE ut SET v = 'k' WHERE id = 20", false) },
			[]string{"DONE 0x0010 cmd 197 n 1"}},
		{"a procedure that inserts", func() []byte { return sendBatch(t, c, "EXEC ins", false) },
			[]string{"DONE 0x0010 cmd 195 n 1"}},
		{"an IF that inserts", func() []byte { return sendBatch(t, c, "IF 1 = 1 INSERT ut VALUES (40, 'i')", false) },
			[]string{"DONE 0x0010 cmd 195 n 1"}},
	} {
		if got := doneTokens(t, k.resp()); !reflect.DeepEqual(got, k.want) {
			t.Errorf("%s\n got %v\nwant %v", k.name, got, k.want)
		}
	}
}
