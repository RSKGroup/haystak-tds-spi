// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

// callWith is the answer to sp_executesql of stmt with decls and one parameter.
func callWith(t *testing.T, c net.Conn, stmt, decls string, param []byte) []byte {
	t.Helper()
	return sendMessage(t, c, wire.PacketRPC, rpcByID(10, pNVar("", stmt), pNVar("", decls), param), false)
}

// firstColumn is the type byte of the first column an answer describes, and the byte after it (the scale of a time type, the width of a datetime).
func firstColumn(t *testing.T, p []byte) (typ, next byte) {
	t.Helper()
	for len(p) > 0 && p[0] != 0x81 {
		if p[0] == 0xAA {
			t.Fatalf("the call answered Msg %d", uint32(p[3])|uint32(p[4])<<8|uint32(p[5])<<16)
		}
		if p[0] != 0xE3 {
			t.Fatalf("token %#x before the columns", p[0])
		}
		p = p[3+int(p[1])+int(p[2])<<8:]
	}
	if len(p) < 12 {
		t.Fatalf("no columns in the answer %x", p)
	}
	return p[9], p[10]
}

// A date or time parameter of a SELECT is read back as the type it is declared as, so a driver's getTimestamp, GetDateTime and fetch read a date and not a string (2065); a write and a comparison find the same rows they found.
func TestADateParameterOfASelectAnswersItsDeclaredType(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	since1 := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	since1900 := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	days := func(base time.Time) uint64 {
		return uint64((time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC).Unix() - base.Unix()) / 86400)
	}
	for _, k := range []struct {
		name, decls string
		param, null []byte
		typ, next   byte
	}{
		{"datetime2(7)", "@P1 datetime2(7)", tdsParam("", []byte{0x2A, 7}, []byte{8}, le(36672*1e7+3456789, 5), le(days(since1), 3)), tdsParam("", []byte{0x2A, 7}, []byte{0}), 0x2A, 7},
		{"datetime2(3)", "@P1 datetime2(3)", tdsParam("", []byte{0x2A, 3}, []byte{7}, le(36672*1e3+345, 4), le(days(since1), 3)), tdsParam("", []byte{0x2A, 3}, []byte{0}), 0x2A, 3},
		{"date", "@P1 date", tdsParam("", []byte{0x28}, []byte{3}, le(days(since1), 3)), tdsParam("", []byte{0x28}, []byte{0}), 0x28, 0},
		{"time(3)", "@P1 time(3)", tdsParam("", []byte{0x29, 3}, []byte{4}, le(36672*1e3+345, 4)), tdsParam("", []byte{0x29, 3}, []byte{0}), 0x29, 3},
		{"datetime", "@P1 datetime", tdsParam("", []byte{0x6F, 8}, []byte{8}, le(days(since1900), 4), le(36672*300+104, 4)), tdsParam("", []byte{0x6F, 8}, []byte{0}), 0x6F, 8},
		{"datetimeoffset(2)", "@P1 datetimeoffset(2)", tdsParam("", []byte{0x2B, 2}, []byte{8}, le(3667234, 3), le(days(since1), 3), le(uint64(0xFFFF&-300), 2)), tdsParam("", []byte{0x2B, 2}, []byte{0}), 0x2B, 2},
	} {
		if typ, next := firstColumn(t, callWith(t, c, "SELECT @P1", k.decls, k.param)); typ != k.typ || next != k.next {
			t.Errorf("%s: SELECT @P1 answers the type %#x %d, want %#x %d", k.name, typ, next, k.typ, k.next)
		}
		if typ, next := firstColumn(t, callWith(t, c, "SELECT @P1", k.decls, k.null)); typ != k.typ || next != k.next {
			t.Errorf("%s: SELECT @P1 of a NULL answers the type %#x %d, want %#x %d", k.name, typ, next, k.typ, k.next)
		}
	}
	if typ, _ := firstColumn(t, callWith(t, c, "SELECT @P1 AS x, 1 AS y", "@P1 date", tdsParam("", []byte{0x28}, []byte{3}, le(days(since1), 3)))); typ != 0x28 {
		t.Errorf("an item with a name and another after it answers the type %#x, want 0x28", typ)
	}
	for _, sql := range []string{
		"CREATE TABLE #v (id int, m datetime2(7), dd date, tm time(3), dt datetime)",
		"INSERT #v VALUES (1, '2026-12-21T10:11:12.3456789', '2026-12-21', '10:11:12.345', '2026-12-21T10:11:12.347')",
		"INSERT #v VALUES (2, '2000-01-01T00:00:00', '2000-01-01', '00:00:01', '1900-01-01T00:00:00')",
	} {
		if n, _ := answerOf(t, c, sql, false); n != 0 {
			t.Fatalf("%s: Msg %d", sql, n)
		}
	}
	m := tdsParam("", []byte{0x2A, 7}, []byte{8}, le(36672*1e7+3456789, 5), le(days(since1), 3))
	d := tdsParam("", []byte{0x28}, []byte{3}, le(days(since1), 3))
	tm := tdsParam("", []byte{0x29, 3}, []byte{4}, le(36672*1e3+345, 4))
	dt := tdsParam("", []byte{0x6F, 8}, []byte{8}, le(days(since1900), 4), le(36672*300+104, 4))
	for _, k := range []struct {
		name, sql, decls string
		param            []byte
		want             int64
	}{
		{"an equality on a datetime2", "SELECT COUNT(*) FROM #v WHERE m = @P1", "@P1 datetime2(7)", m, 1},
		{"a range on a datetime2", "SELECT COUNT(*) FROM #v WHERE m < @P1", "@P1 datetime2(7)", m, 1},
		{"an equality on a date", "SELECT COUNT(*) FROM #v WHERE dd = @P1", "@P1 date", d, 1},
		{"a range on a date", "SELECT COUNT(*) FROM #v WHERE dd >= @P1", "@P1 date", d, 1},
		{"an equality on a time", "SELECT COUNT(*) FROM #v WHERE tm = @P1", "@P1 time(3)", tm, 1},
		{"an equality on a datetime", "SELECT COUNT(*) FROM #v WHERE dt = @P1", "@P1 datetime", dt, 1},
		{"a datetime2 against a date column", "SELECT COUNT(*) FROM #v WHERE dd <= @P1", "@P1 datetime2(7)", m, 2},
		{"an insert", "INSERT #v (id, m) VALUES (3, @P1)", "@P1 datetime2(7)", m, 0},
		{"the row the insert made", "SELECT COUNT(*) FROM #v WHERE id = 3 AND m = @P1", "@P1 datetime2(7)", m, 1},
		{"an update", "UPDATE #v SET dd = @P1 WHERE id = 2", "@P1 date", d, 0},
		{"the row the update changed", "SELECT COUNT(*) FROM #v WHERE id = 2 AND dd = @P1", "@P1 date", d, 1},
		{"a delete", "DELETE FROM #v WHERE m = @P1 AND id = 3", "@P1 datetime2(7)", m, 0},
		{"the rows left", "SELECT COUNT(*) FROM #v", "@P1 date", d, 2},
		{"an item beside a test", "SELECT COUNT(*) FROM (SELECT @P1 AS x, id FROM #v WHERE dd <= @P1) q", "@P1 date", d, 2},
		{"a table made of an item", "SELECT @P1 AS x, id INTO #made FROM #v", "@P1 date", d, 0},
		{"the rows of it", "SELECT COUNT(*) FROM #made WHERE x = @P1", "@P1 date", d, 2},
	} {
		_, n, v, _ := decodeAnswer(callWith(t, c, k.sql, k.decls, k.param))
		if n != 0 || (k.want != 0 && v != k.want) {
			t.Errorf("%s: %s\n  Msg %d, value %d, want %d", k.name, k.sql, n, v, k.want)
		}
	}
}

// A date parameter that is given a name, with or without AS, and the first one after TOP are read back as the type they are declared as too (2102); SELECT ? asof is the statement the JDBC driver sends for a prepared statement of that text.
func TestADateParameterWithANameOrAfterTopAnswersItsDeclaredType(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	since1 := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	day := uint64((time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC).Unix() - since1.Unix()) / 86400)
	m := tdsParam("", []byte{0x2A, 7}, []byte{8}, le(36672*1e7+3456789, 5), le(day, 3))
	for _, sql := range []string{
		"SELECT @P1 asof",
		"SELECT @P1 [asof]",
		"SELECT @P1 'asof'",
		"SELECT asof = @P1",
		"SELECT TOP 1 @P1",
		"SELECT TOP (1) @P1",
		"SELECT TOP 1 @P1 asof",
		"SELECT @P1 asof, 1 AS a",
		"SELECT @P1 AS asof",
	} {
		if typ, next := firstColumn(t, callWith(t, c, sql, "@P1 datetime2(7)", m)); typ != 0x2A || next != 7 {
			t.Errorf("%s answers the type %#x %d, want 0x2a 7", sql, typ, next)
		}
	}
}

// The columns a driver asks sp_prepare for, and those sp_prepexec and sp_execute answer, carry the declared type of a date parameter too.
func TestThePreparedColumnsOfADateParameterHaveItsType(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	since1 := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	day := uint64((time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC).Unix() - since1.Unix()) / 86400)
	m := tdsParam("", []byte{0x2A, 7}, []byte{8}, le(36672*1e7+3456789, 5), le(day, 3))
	prepare := rpcByID(11, pIntNull("", true), pNVar("", "@P1 datetime2(7)"), pNVar("", "select @P1"), pInt("", 1))
	if typ, next := firstColumn(t, sendMessage(t, c, wire.PacketRPC, prepare, false)); typ != 0x2A || next != 7 {
		t.Errorf("sp_prepare describes the type %#x %d, want 0x2a 7", typ, next)
	}
	prepexec := rpcByID(13, pIntNull("", true), pNVar("", "@P1 datetime2(7)"), pNVar("", "select @P1"), m)
	if typ, next := firstColumn(t, sendMessage(t, c, wire.PacketRPC, prepexec, false)); typ != 0x2A || next != 7 {
		t.Errorf("sp_prepexec answers the type %#x %d, want 0x2a 7", typ, next)
	}
	exec := rpcByID(12, pInt("", 1), m)
	if typ, next := firstColumn(t, sendMessage(t, c, wire.PacketRPC, exec, false)); typ != 0x2A || next != 7 {
		t.Errorf("sp_execute answers the type %#x %d, want 0x2a 7", typ, next)
	}
}

// A call of sp_executesql that gives the statement and nothing else, as the JDBC driver sends a prepared statement that has no parameter, runs the statement.
func TestAnExecuteSQLCallOfTheStatementAloneRuns(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	got := sendMessage(t, c, wire.PacketRPC, rpcByID(10, pNVar("", "SELECT 41 + 1")), false)
	if _, n, v, rows := decodeAnswer(got); n != 0 || v != 42 || rows != 1 {
		t.Errorf("Msg %d, value %d, %d rows; want 42 in 1 row (%x)", n, v, rows, got)
	}
}
