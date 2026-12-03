// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"encoding/hex"
	"sync"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Each want is what MS-TDS has a server write for the type: the TYPE_INFO and the value, the time and date of a datetimeoffset in UTC with the offset in minutes after them.
var timeWireCases = []struct {
	name     string
	typ      types.Type
	val      time.Time
	typeInfo string
	value    string
}{
	{"date", types.Type{Kind: types.Time, Name: "date"}, time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC), "28", "0360490b"},
	{"date keeps the wall day of an offset", types.Type{Kind: types.Time, Name: "date"}, time.Date(2026, 3, 6, 0, 0, 0, 0, time.FixedZone("", 5*3600)), "28", "0360490b"},
	{"date 0001-01-01", types.Type{Kind: types.Time, Name: "date"}, time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), "28", "03000000"},
	{"date 9999-12-31", types.Type{Kind: types.Time, Name: "date"}, time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), "28", "03dab937"},
	{"time(0)", types.Type{Kind: types.Time, Name: "time", Scale: 0}, time.Date(1900, 1, 1, 16, 25, 13, 0, time.UTC), "2900", "03e9e600"},
	{"time(3)", types.Type{Kind: types.Time, Name: "time", Scale: 3}, time.Date(1900, 1, 1, 16, 25, 13, 123000000, time.UTC), "2903", "04a3fe8503"},
	{"time(7)", types.Type{Kind: types.Time, Name: "time", Scale: 7}, time.Date(1900, 1, 1, 16, 25, 13, 123456700, time.UTC), "2907", "0507d12aa289"},
	{"time(2)", types.Type{Kind: types.Time, Name: "time", Scale: 2}, time.Date(1900, 1, 1, 16, 25, 13, 120000000, time.UTC), "2902", "0310335a"},
	{"time(5)", types.Type{Kind: types.Time, Name: "time", Scale: 5}, time.Date(1900, 1, 1, 16, 25, 13, 123450000, time.UTC), "2905", "05d977576001"},
	{"datetime2(0)", types.Type{Kind: types.Time, Name: "datetime2", Scale: 0}, time.Date(2026, 3, 6, 16, 25, 13, 0, time.UTC), "2a00", "06e9e60060490b"},
	{"datetime2(3)", types.Type{Kind: types.Time, Name: "datetime2", Scale: 3}, time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.UTC), "2a03", "07a3fe850360490b"},
	{"datetime2(7)", types.Type{Kind: types.Time, Name: "datetime2", Scale: 7}, time.Date(2026, 3, 6, 16, 25, 13, 123456700, time.UTC), "2a07", "0807d12aa28960490b"},
	{"datetime2(6)", types.Type{Kind: types.Time, Name: "datetime2", Scale: 6}, time.Date(2026, 3, 6, 16, 25, 13, 123456000, time.UTC), "2a06", "0880ae6ac30d60490b"},
	{"datetime2(1)", types.Type{Kind: types.Time, Name: "datetime2", Scale: 1}, time.Date(2026, 3, 6, 16, 25, 13, 100000000, time.UTC), "2a01", "061b050960490b"},
	{"a time with no name is a datetime2(7)", types.Type{Kind: types.Time}, time.Date(2026, 3, 6, 16, 25, 13, 123456700, time.UTC), "2a07", "0807d12aa28960490b"},
	{"a time with no name and a declared scale of 0 is a datetime2(0)", types.Type{Kind: types.Time, ScaleDeclared: true}, time.Date(2026, 3, 6, 16, 25, 13, 0, time.UTC), "2a00", "06e9e60060490b"},
	{"a time with no name and a declared scale of 0 holds the second the fraction rounds to", types.Type{Kind: types.Time, ScaleDeclared: true}, time.Date(2026, 3, 6, 16, 25, 13, 500000000, time.UTC), "2a00", "06eae60060490b"},
	{"a time with no name and a declared scale of 3 is a datetime2(3)", types.Type{Kind: types.Time, Scale: 3, ScaleDeclared: true}, time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.UTC), "2a03", "07a3fe850360490b"},
	{"a named datetime2 with a scale of 0 and none declared is still a datetime2(0)", types.Type{Kind: types.Time, Name: "datetime2"}, time.Date(2026, 3, 6, 16, 25, 13, 0, time.UTC), "2a00", "06e9e60060490b"},
	{"a time with no name and a scale of 3 is a datetime2(3)", types.Type{Kind: types.Time, Scale: 3}, time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.UTC), "2a03", "07a3fe850360490b"},
	{"datetimeoffset(3) +05:00", types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 3}, time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.FixedZone("", 5*3600)), "2b03", "092356730260490b2c01"},
	{"datetimeoffset(7) -03:30 across midnight", types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 7}, time.Date(2026, 3, 6, 22, 0, 0, 5000000, time.FixedZone("", -(3*3600+1800))), "2b07", "0a505fa7920c61490b2eff"},
	{"datetimeoffset(0) +00:00", types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 0}, time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC), "2b00", "0800000060490b0000"},
	{"datetimeoffset(7) +14:00 over a year start", types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 7}, time.Date(2026, 1, 1, 5, 0, 0, 0, time.FixedZone("", 14*3600)), "2b07", "0a001882ba7d1f490b4803"},
	{"datetime .123", types.Type{Kind: types.Time, Name: "datetime"}, time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.UTC), "6f08", "0805b4000031990e01"},
	{"datetime .125 is held to tick 38", types.Type{Kind: types.Time, Name: "datetime"}, time.Date(2026, 3, 6, 16, 25, 13, 125000000, time.UTC), "6f08", "0805b4000032990e01"},
	{"datetime .997 is tick 299", types.Type{Kind: types.Time, Name: "datetime"}, time.Date(1999, 12, 31, 23, 59, 59, 997000000, time.UTC), "6f08", "08ab8e0000ff818b01"},
	{"datetime .999 rolls to the next day", types.Type{Kind: types.Time, Name: "datetime"}, time.Date(2026, 3, 6, 23, 59, 59, 999000000, time.UTC), "6f08", "0806b4000000000000"},
	{"datetime before 1900", types.Type{Kind: types.Time, Name: "datetime"}, time.Date(1753, 1, 1, 0, 0, 0, 0, time.UTC), "6f08", "08462effff00000000"},
	{"smalldatetime", types.Type{Kind: types.Time, Name: "smalldatetime"}, time.Date(2026, 3, 6, 16, 25, 0, 0, time.UTC), "6f04", "0405b4d903"},
	{"smalldatetime rounds to the minute", types.Type{Kind: types.Time, Name: "smalldatetime"}, time.Date(2026, 3, 6, 16, 25, 35, 0, time.UTC), "6f04", "0405b4da03"},
	{"datetime2 scale 9 is 7", types.Type{Kind: types.Time, Name: "datetime2", Scale: 9}, time.Date(2026, 3, 6, 16, 25, 13, 123456700, time.UTC), "2a07", "0807d12aa28960490b"},
	{"datetime2 scale -1 is 0", types.Type{Kind: types.Time, Name: "datetime2", Scale: -1}, time.Date(2026, 3, 6, 16, 25, 13, 0, time.UTC), "2a00", "06e9e60060490b"},
	{"time(4) takes 4 bytes", types.Type{Kind: types.Time, Name: "time", Scale: 4}, time.Date(1900, 1, 1, 23, 59, 59, 123400000, time.UTC), "2904", "04c2757f33"},
	{"datetime2(4) takes 4 bytes", types.Type{Kind: types.Time, Name: "datetime2", Scale: 4}, time.Date(2026, 3, 6, 23, 59, 59, 123400000, time.UTC), "2a04", "07c2757f3360490b"},
	{"datetime2(3) rounds .1236 to .124", types.Type{Kind: types.Time, Name: "datetime2", Scale: 3}, time.Date(2026, 3, 6, 16, 25, 13, 123600000, time.UTC), "2a03", "07a4fe850360490b"},
	{"datetime2(0) rounds 23:59:59.5 into the next day", types.Type{Kind: types.Time, Name: "datetime2", Scale: 0}, time.Date(2026, 3, 6, 23, 59, 59, 500000000, time.UTC), "2a00", "0600000061490b"},
	{"time(0) rounds .5 up", types.Type{Kind: types.Time, Name: "time", Scale: 0}, time.Date(1900, 1, 1, 16, 25, 13, 500000000, time.UTC), "2900", "03eae600"},
	{"time(0) is cut at midnight, not rolled", types.Type{Kind: types.Time, Name: "time", Scale: 0}, time.Date(1900, 1, 1, 23, 59, 59, 600000000, time.UTC), "2900", "037f5101"},
	{"datetimeoffset(2) rounds .125 to .13", types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 2}, time.Date(2026, 3, 6, 16, 25, 13, 125000000, time.FixedZone("", 5*3600)), "2b02", "08d1bb3e60490b2c01"},
}

func TestATimeColumnIsWrittenAsItsOwnType(t *testing.T) {
	for _, c := range timeWireCases {
		if got := hex.EncodeToString(timeTypeInfo(c.typ)); got != c.typeInfo {
			t.Errorf("%s: TYPE_INFO %s, want %s", c.name, got, c.typeInfo)
		}
		if got := hex.EncodeToString(encodeValue(c.typ, c.val)); got != c.value {
			t.Errorf("%s: value %s, want %s", c.name, got, c.value)
		}
	}
}

func TestANullOrANonTimeInATimeColumnIsNull(t *testing.T) {
	for _, name := range []string{"", "date", "time", "datetime2", "datetimeoffset", "datetime", "smalldatetime"} {
		typ := types.Type{Kind: types.Time, Name: name, Scale: 3}
		for _, v := range []any{nil, "2026-03-06", int64(5)} {
			if got := encodeValue(typ, v); !bytes.Equal(got, []byte{0}) {
				t.Errorf("%q column, value %#v: %x, want a NULL (length 0)", name, v, got)
			}
		}
	}
}

func TestASmalldatetimeOutOfItsRangeIsNull(t *testing.T) {
	typ := types.Type{Kind: types.Time, Name: "smalldatetime"}
	for _, v := range []time.Time{time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(2079, 6, 7, 0, 0, 0, 0, time.UTC)} {
		if got := encodeValue(typ, v); !bytes.Equal(got, []byte{0}) {
			t.Errorf("%s: %x, want a NULL", v, got)
		}
	}
}

func TestAResultSetCarriesTheTypeOfEachTimeColumn(t *testing.T) {
	cols := []catalog.Column{
		{Name: "a", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "b", Type: types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 3}},
		{Name: "c", Type: types.Type{Kind: types.Time, Name: "datetime"}},
	}
	row := []any{time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.FixedZone("", 3600)), time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.UTC)}
	out := BuildResultSet(cols, [][]any{row}, false)
	want := []byte{tokenColMetadata, 3, 0}
	for _, c := range cols {
		want = append(want, 0, 0, 0, 0, 1, 0)
		want = append(want, timeTypeInfo(c.Type)...)
		want = append(want, byte(len(c.Name)), c.Name[0], 0)
	}
	if !bytes.HasPrefix(out, want) {
		t.Fatalf("COLMETADATA %x, want it to start with %x", out, want)
	}
	if !bytes.Contains(out, []byte{typeDATETIMEOFFSETN, 3}) || !bytes.Contains(out, []byte{typeDATEN}) || !bytes.Contains(out, []byte{typeDATETIMN, 8}) {
		t.Errorf("the metadata does not carry DATEN, DATETIMEOFFSETN(3) and DATETIMN(8): %x", out)
	}
}

func TestTimeColumnsAreWrittenConcurrently(t *testing.T) {
	typ := types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 3}
	v := time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.FixedZone("", 5*3600))
	want := encodeValue(typ, v)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if !bytes.Equal(encodeValue(typ, v), want) {
					t.Error("a datetimeoffset was written differently under concurrent calls")
					return
				}
			}
		}()
	}
	wg.Wait()
}
