// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A binary beside a text in a CASE, COALESCE, IIF or CHOOSE is read as a text, the type that outranks it, and each binary is the characters it spells (1499). Each answer is SQL Server 2022's for the rows of BN.
var binaryTextSetup = []string{
	"CREATE TABLE BN (Id INT, v VARBINARY(8), b BINARY(4), s VARCHAR(10), u NVARCHAR(10), n INT)",
	"INSERT INTO BN (Id, v, b, s, u, n) VALUES (1, 0x41, 0x41424344, 'abcdef', N'xyz', 10)",
	"INSERT INTO BN (Id, v, b, s, u, n) VALUES (2, 0x4142434445, 0x00010203, 'q', N'w', 20)",
	"INSERT INTO BN (Id, v, b, s, u, n) VALUES (3, NULL, NULL, NULL, NULL, NULL)",
	"INSERT INTO BN (Id, v, b, s, u, n) VALUES (4, 0x, 0xFFFFFFFF, '', N'', 0)",
}

var binaryTextCases = []struct{ sql, want string }{
	{`SELECT Id, COALESCE(v, s) FROM BN ORDER BY Id`, "1|A ; 2|ABCDE ; 3|NULL ; 4|"},
	{`SELECT Id, COALESCE(s, v) FROM BN ORDER BY Id`, "1|abcdef ; 2|q ; 3|NULL ; 4|"},
	{`SELECT Id, COALESCE(v, CAST(u AS nvarchar(10))) FROM BN ORDER BY Id`, "1|A ; 2|䉁䑃E ; 3|NULL ; 4|"},
	{`SELECT Id, CONVERT(varchar(40), CAST(COALESCE(b, s) AS varbinary(10)), 1), DATALENGTH(COALESCE(b, s)) FROM BN ORDER BY Id`, "1|0x41424344|4 ; 2|0x00010203|4 ; 3|NULL|NULL ; 4|0xFFFFFFFF|4"},
	{`SELECT Id, CONVERT(varchar(40), CAST(COALESCE(b, v, s) AS varbinary(10)), 1), DATALENGTH(COALESCE(b, v, s)) FROM BN ORDER BY Id`, "1|0x41424344|4 ; 2|0x00010203|4 ; 3|NULL|NULL ; 4|0xFFFFFFFF|4"},
	{`SELECT Id, CONVERT(varchar(40), COALESCE(v, b), 1) FROM BN ORDER BY Id`, "1|0x41 ; 2|0x4142434445 ; 3|NULL ; 4|0x"},
	{`SELECT Id, CONVERT(varchar(40), COALESCE(b, v), 1) FROM BN ORDER BY Id`, "1|0x41424344 ; 2|0x00010203 ; 3|NULL ; 4|0xFFFFFFFF"},
	{`SELECT Id, CASE WHEN Id < 3 THEN v ELSE s END FROM BN ORDER BY Id`, "1|A ; 2|ABCDE ; 3|NULL ; 4|"},
	{`SELECT Id, CASE WHEN Id < 3 THEN s ELSE v END FROM BN ORDER BY Id`, "1|abcdef ; 2|q ; 3|NULL ; 4|"},
	{`SELECT Id, CONVERT(varchar(40), CAST(CASE WHEN Id = 1 THEN v WHEN Id = 2 THEN b ELSE s END AS varbinary(10)), 1), DATALENGTH(CASE WHEN Id = 1 THEN v WHEN Id = 2 THEN b ELSE s END) FROM BN ORDER BY Id`, "1|0x41|1 ; 2|0x00010203|4 ; 3|NULL|NULL ; 4|0x|0"},
	{`SELECT Id, CASE Id WHEN 1 THEN v WHEN 2 THEN s ELSE u END FROM BN ORDER BY Id`, "1|A ; 2|q ; 3|NULL ; 4|"},
	{`SELECT Id, IIF(Id < 3, v, s) FROM BN ORDER BY Id`, "1|A ; 2|ABCDE ; 3|NULL ; 4|"},
	{`SELECT Id, IIF(Id < 3, s, v) FROM BN ORDER BY Id`, "1|abcdef ; 2|q ; 3|NULL ; 4|"},
	{`SELECT Id, CHOOSE(Id, v, s, b, u) FROM BN ORDER BY Id`, "1|A ; 2|q ; 3|NULL ; 4|"},
	{`SELECT Id, CHOOSE(Id, s, v) FROM BN ORDER BY Id`, "1|abcdef ; 2|ABCDE ; 3|NULL ; 4|NULL"},
	{`SELECT Id, DATALENGTH(COALESCE(v, s)) FROM BN ORDER BY Id`, "1|1 ; 2|5 ; 3|NULL ; 4|0"},
	{`SELECT Id, LEN(COALESCE(v, s)) FROM BN ORDER BY Id`, "1|1 ; 2|5 ; 3|NULL ; 4|0"},
	{`SELECT Id, UPPER(COALESCE(v, s)) FROM BN ORDER BY Id`, "1|A ; 2|ABCDE ; 3|NULL ; 4|"},
	{`SELECT Id, LOWER(COALESCE(v, s)) FROM BN ORDER BY Id`, "1|a ; 2|abcde ; 3|NULL ; 4|"},
	{`SELECT Id, COALESCE(v, s) + 'x' FROM BN ORDER BY Id`, "1|Ax ; 2|ABCDEx ; 3|NULL ; 4|x"},
	{`SELECT Id, 'x' + COALESCE(s, v) FROM BN ORDER BY Id`, "1|xabcdef ; 2|xq ; 3|NULL ; 4|x"},
	{`SELECT Id, SUBSTRING(COALESCE(v, s), 2, 3) FROM BN ORDER BY Id`, "1| ; 2|BCD ; 3|NULL ; 4|"},
	{`SELECT Id FROM BN WHERE COALESCE(v, s) = 'A' ORDER BY Id`, "1"},
	{`SELECT Id FROM BN WHERE COALESCE(v, s) = 'ABCDE' ORDER BY Id`, "2"},
	{`SELECT Id FROM BN WHERE COALESCE(s, v) = 'abcdef' ORDER BY Id`, "1"},
	{`SELECT Id FROM BN WHERE COALESCE(v, s) LIKE 'AB%' ORDER BY Id`, "2"},
	{`SELECT Id FROM BN WHERE COALESCE(v, s) IN ('A', 'q') ORDER BY Id`, "1"},
	{`SELECT Id FROM BN ORDER BY COALESCE(v, s), Id`, "3 ; 4 ; 1 ; 2"},
	{`SELECT Id FROM BN ORDER BY COALESCE(v, s) DESC, Id`, "2 ; 1 ; 4 ; 3"},
	{`SELECT COALESCE(v, s) AS c, COUNT(*) FROM BN GROUP BY COALESCE(v, s) ORDER BY c`, "NULL|1 ; |1 ; A|1 ; ABCDE|1"},
	{`SELECT MAX(COALESCE(v, s)) FROM BN`, "ABCDE"},
	{`SELECT MIN(COALESCE(v, s)) FROM BN`, ""},
	{`SELECT Id, CAST(COALESCE(v, s) AS varchar(3)) FROM BN ORDER BY Id`, "1|A ; 2|ABC ; 3|NULL ; 4|"},
	{`SELECT Id, ISNULL(COALESCE(v, s), 'z') FROM BN ORDER BY Id`, "1|A ; 2|ABCDE ; 3|z ; 4|"},
	{`SELECT Id, COALESCE(v, s, 'z') FROM BN ORDER BY Id`, "1|A ; 2|ABCDE ; 3|z ; 4|"},
	{`SELECT Id, COALESCE(NULLIF(v, 0x41), s) FROM BN ORDER BY Id`, "1|abcdef ; 2|ABCDE ; 3|NULL ; 4|"},
	{`SELECT Id, COALESCE(v, CAST(Id AS varchar(3))) FROM BN ORDER BY Id`, "1|A ; 2|ABCDE ; 3|3 ; 4|"},
	{`SELECT Id, CASE WHEN n > 15 THEN v ELSE s END FROM BN ORDER BY Id`, "1|abcdef ; 2|ABCDE ; 3|NULL ; 4|"},
	{`SELECT Id, CASE WHEN n IS NULL THEN 0x7A ELSE s END FROM BN ORDER BY Id`, "1|abcdef ; 2|q ; 3|z ; 4|"},
	{`SELECT Id, CASE WHEN n IS NULL THEN s ELSE 0x7A END FROM BN ORDER BY Id`, "1|z ; 2|z ; 3|NULL ; 4|z"},
	{`SELECT Id, COALESCE(v, n) FROM BN ORDER BY Id`, "1|65 ; 2|1111704645 ; 3|NULL ; 4|0"},
	{`SELECT Id, CONVERT(varchar(40), COALESCE(v, 0x5A), 1) FROM BN ORDER BY Id`, "1|0x41 ; 2|0x4142434445 ; 3|0x5A ; 4|0x"},
	{`SELECT Id, CONVERT(varchar(40), COALESCE(NULL, v), 1) FROM BN ORDER BY Id`, "1|0x41 ; 2|0x4142434445 ; 3|NULL ; 4|0x"},
	{`SELECT Id, CONVERT(varchar(40), CASE WHEN n IS NULL THEN NULL ELSE v END, 1) FROM BN ORDER BY Id`, "1|0x41 ; 2|0x4142434445 ; 3|NULL ; 4|0x"},
	{`SELECT Id, COALESCE(v, CAST(u AS nvarchar(10))) + N'!' FROM BN ORDER BY Id`, "1|A! ; 2|䉁䑃E! ; 3|NULL ; 4|!"},
	{`SELECT Id, ISNULL(s, v) FROM BN ORDER BY Id`, "1|abcdef ; 2|q ; 3|NULL ; 4|"},
	{`SELECT Id, ISNULL(NULLIF(s, 'abcdef'), v) FROM BN ORDER BY Id`, "1|A ; 2|q ; 3|NULL ; 4|"},
	{`SELECT Id, ISNULL(NULLIF(s, 'abcdef'), b) FROM BN ORDER BY Id`, "1|ABCD ; 2|q ; 3|NULL ; 4|"},
	{`SELECT Id, CONVERT(varchar(40), CAST(ISNULL(CAST(NULLIF(s, s) AS varchar(2)), b) AS varbinary(10)), 1) FROM BN ORDER BY Id`, "1|0x4142 ; 2|0x0001 ; 3|NULL ; 4|0xFFFF"},
	{`SELECT Id, CONVERT(varchar(40), CAST(ISNULL(CAST(NULLIF(s, s) AS varchar(3)), v) AS varbinary(10)), 1) FROM BN ORDER BY Id`, "1|0x41 ; 2|0x414243 ; 3|NULL ; 4|0x"},
	{`SELECT Id, CONVERT(varchar(40), CAST(ISNULL(CAST(NULLIF(u, u) AS nvarchar(1)), b) AS varbinary(10)), 1) FROM BN ORDER BY Id`, "1|0x4142 ; 2|0x0001 ; 3|NULL ; 4|0xFFFF"},
	{`SELECT CONVERT(varchar(40), CAST(ISNULL(CAST(NULL AS varchar(2)), 0x41424344) AS varbinary(10)), 1)`, "0x4142"},
	{`SELECT COALESCE(CAST(NULL AS varbinary(4)), 'abcdef')`, "abcdef"},
	{`SELECT COALESCE(0x41, 'abcdef')`, "A"},
	{`SELECT COALESCE('abcdef', 0x41)`, "abcdef"},
	{`SELECT CASE WHEN 1=1 THEN 0x41 ELSE 'abcdef' END`, "A"},
	{`SELECT CASE WHEN 1=0 THEN 0x41 ELSE 'abcdef' END`, "abcdef"},
	{`SELECT CASE WHEN 1=1 THEN 0x4142434445 ELSE 'ab' END`, "ABCDE"},
	{`SELECT CASE WHEN 1=0 THEN 'ab' ELSE 0x4142434445 END`, "ABCDE"},
	{`SELECT IIF(1=1, 0x41, 'abcdef')`, "A"},
	{`SELECT IIF(1=0, 0x41, 'abcdef')`, "abcdef"},
	{`SELECT CHOOSE(1, 0x41, 'abcdef')`, "A"},
	{`SELECT CHOOSE(2, 0x41, 'abcdef')`, "abcdef"},
	{`SELECT CHOOSE(2, 0x41, N'abcdef')`, "abcdef"},
	{`SELECT CASE WHEN 1=1 THEN 0x41 ELSE N'abcdef' END`, "A"},
	{`SELECT COALESCE(0x41, N'abcdef')`, "A"},
	{`SELECT COALESCE(NULL, 0x41, 'abcdef')`, "A"},
	{`SELECT COALESCE(0x414243, 'ab')`, "ABC"},
	{`SELECT COALESCE(0x, 'abcdef')`, ""},
	{`SELECT CASE WHEN 1=1 THEN 0x41 WHEN 1=1 THEN 'abcdef' ELSE 0x42 END`, "A"},
	{`SELECT COALESCE(0x80, 'abcdef')`, "€"},
	{`SELECT COALESCE(0xE9, 'abcdef')`, "é"},
	{`SELECT COALESCE(0x41424344, N'a')`, "䉁䑃"},
	{`SELECT DATALENGTH(COALESCE(0x41424344, 'ab'))`, "4"},
	{`SELECT DATALENGTH(COALESCE(0x41424344, N'ab'))`, "4"},
	{`SELECT DATALENGTH(COALESCE(CAST(NULL AS varbinary(4)), N'ab'))`, "4"},
	{`SELECT COALESCE(0x41, 5)`, "65"},
	{`SELECT CASE WHEN 1=1 THEN 0x41 ELSE 5 END`, "65"},
	{`SELECT CONVERT(varchar(20), COALESCE(0x41, 0x4243), 1)`, "0x41"},
	{`SELECT CONVERT(varchar(20), CASE WHEN 1=1 THEN 0x41 ELSE 0x4243 END, 1)`, "0x41"},
}

func TestABinaryBesideATextIsTheText(t *testing.T) {
	b := storedFixture(t, binaryTextSetup...)
	for _, c := range binaryTextCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func binaryLengthBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	col := func(name string, k types.Kind, typeName string, n int) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: k, Name: typeName, MaxLen: n, Nullable: true}}
	}
	def := &catalog.Table{Name: "BL", Columns: []catalog.Column{
		col("Id", types.Int32, "", 0),
		col("v12", types.Bytes, "varbinary", 12), col("v3", types.Bytes, "varbinary", 3), col("b6", types.Bytes, "binary", 6),
		col("vm", types.Bytes, "varbinary", -1), col("vu", types.Bytes, "varbinary", 0),
		col("s10", types.String, "varchar", 10), col("s2", types.String, "varchar", 2), col("u5", types.String, "nvarchar", 5),
	}}
	if err := b.CreateTable(context.Background(), def); err != nil {
		t.Fatal(err)
	}
	return b
}

// A binary beside a text is described as the text of the longer length, each byte a character (SQL Server 2022 describes each statement as written here); a binary whose source gave no length counts as the 8000 bytes the gateway declares for it, and a varbinary(max) makes a max.
func TestABinaryBesideATextIsDescribedAsTheLongerOfTheTwo(t *testing.T) {
	b := binaryLengthBackend(t)
	cases := []struct {
		expr     string
		national bool
		length   int
	}{
		{"COALESCE(v12, s10)", false, 12}, {"COALESCE(s10, v12)", false, 12},
		{"COALESCE(v3, s10)", false, 10}, {"COALESCE(s10, v3)", false, 10},
		{"COALESCE(v12, s2)", false, 12}, {"COALESCE(s2, v12)", false, 12},
		{"COALESCE(b6, s2)", false, 6}, {"COALESCE(s2, b6)", false, 6},
		{"COALESCE(v12, s2, s10)", false, 12}, {"COALESCE(s2, v12, s10)", false, 12},
		{"CASE WHEN Id = 1 THEN v12 ELSE s10 END", false, 12}, {"CASE WHEN Id = 1 THEN s10 ELSE v12 END", false, 12},
		{"CASE WHEN Id = 1 THEN s2 ELSE v12 END", false, 12}, {"CASE WHEN Id = 1 THEN v3 ELSE s10 END", false, 10},
		{"CHOOSE(Id, v12, s2)", false, 12}, {"CHOOSE(Id, s2, v12)", false, 12},
		{"IIF(Id = 1, v12, s2)", false, 12}, {"IIF(Id = 1, s2, v12)", false, 12},
		{"COALESCE(v12, u5)", true, 12}, {"COALESCE(u5, v12)", true, 12},
		{"COALESCE(s2, v12, u5)", true, 12}, {"COALESCE(v12, s2, u5)", true, 12},
		{"COALESCE(v3, u5)", true, 5},
		{"COALESCE(vm, s2)", false, -1}, {"COALESCE(s2, vm)", false, -1},
		{"COALESCE(vu, s2)", false, 8000}, {"COALESCE(s2, vu)", false, 8000},
		{"COALESCE(s10, s2)", false, 10},
		{"ISNULL(s2, v12)", false, 2}, {"ISNULL(s10, v3)", false, 10},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), b, "SELECT "+c.expr+" FROM BL")
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		got := rs.Columns()[0].Type
		rs.Close()
		name := "varchar"
		if c.national {
			name = "nvarchar"
		}
		if got.Kind != types.String || got.MaxLen != c.length || isNational(got) != c.national {
			t.Errorf("%s: kind %v name %q length %d, want %s(%d)", c.expr, got.Kind, got.Name, got.MaxLen, name, c.length)
		}
	}
}

func isNational(t types.Type) bool { return t.Name == "nvarchar" || t.Name == "nchar" }
