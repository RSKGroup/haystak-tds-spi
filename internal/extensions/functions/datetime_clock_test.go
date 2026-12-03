// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"sync"
	"testing"
	"time"
)

func withClock(t *testing.T, now time.Time) {
	t.Helper()
	was := Clock
	Clock = func() time.Time { return now }
	t.Cleanup(func() { Clock = was })
}

func wall(y int, mo time.Month, d, h, mi, s, ns int) time.Time {
	return time.Date(y, mo, d, h, mi, s, ns, time.UTC)
}

// SQL Server answers the host's local wall clock for GETDATE, SYSDATETIME and CURRENT_TIMESTAMP and the UTC wall clock for the two UTC functions; a datetime has no zone, so the local ones are written as a time in UTC that holds the local fields.
func TestCurrentTimeFunctionsAnswerTheLocalWallClockAndUTC(t *testing.T) {
	zones := []struct {
		name string
		zone *time.Location
		at   time.Time
		loc  time.Time
		utc  time.Time
		off  int
	}{
		{"utc", time.UTC, time.Date(2026, 12, 3, 14, 15, 30, 123456700, time.UTC), wall(2026, 12, 3, 14, 15, 30, 123456700), wall(2026, 12, 3, 14, 15, 30, 123456700), 0},
		{"eastern", time.FixedZone("EST", -5*3600), time.Date(2026, 12, 3, 9, 15, 30, 123456700, time.FixedZone("EST", -5*3600)), wall(2026, 12, 3, 9, 15, 30, 123456700), wall(2026, 12, 3, 14, 15, 30, 123456700), -18000},
		{"india", time.FixedZone("IST", 5*3600+1800), time.Date(2026, 12, 3, 19, 45, 30, 0, time.FixedZone("IST", 5*3600+1800)), wall(2026, 12, 3, 19, 45, 30, 0), wall(2026, 12, 3, 14, 15, 30, 0), 19800},
		{"east of the date line", time.FixedZone("LINT", 14*3600), time.Date(2026, 12, 4, 4, 15, 30, 0, time.FixedZone("LINT", 14*3600)), wall(2026, 12, 4, 4, 15, 30, 0), wall(2026, 12, 3, 14, 15, 30, 0), 50400},
		{"west across midnight", time.FixedZone("EST", -5*3600), time.Date(2026, 12, 31, 23, 30, 0, 0, time.FixedZone("EST", -5*3600)), wall(2026, 12, 31, 23, 30, 0, 0), wall(2027, 1, 1, 4, 30, 0, 0), -18000},
	}
	for _, z := range zones {
		t.Run(z.name, func(t *testing.T) {
			withClock(t, z.at)
			for _, fn := range []string{"GETDATE", "SYSDATETIME", "CURRENT_TIMESTAMP"} {
				got, ok := Eval(fn, nil)
				tm, isTime := got.(time.Time)
				if !ok || !isTime || !tm.Equal(z.loc) || tm.Location() != time.UTC {
					t.Errorf("%s = %v (%T), want the local wall clock %v in UTC", fn, got, got, z.loc)
				}
			}
			for _, fn := range []string{"GETUTCDATE", "SYSUTCDATETIME"} {
				got, _ := Eval(fn, nil)
				tm, isTime := got.(time.Time)
				if !isTime || !tm.Equal(z.utc) || tm.Location() != time.UTC {
					t.Errorf("%s = %v, want %v", fn, got, z.utc)
				}
			}
			got, _ := Eval("SYSDATETIMEOFFSET", nil)
			tm, isTime := got.(time.Time)
			if !isTime || !tm.Equal(z.at) {
				t.Fatalf("SYSDATETIMEOFFSET = %v, want the instant %v", got, z.at)
			}
			if _, off := tm.Zone(); off != z.off {
				t.Errorf("SYSDATETIMEOFFSET offset = %d, want %d", off, z.off)
			}
			if tm.Format("2006-01-02 15:04:05.9999999") != z.loc.Format("2006-01-02 15:04:05.9999999") {
				t.Errorf("SYSDATETIMEOFFSET wall clock = %v, want %v", tm, z.loc)
			}
		})
	}
}

func TestCurrentTimeFunctionsReadTheClockEveryCall(t *testing.T) {
	var mu sync.Mutex
	n := 0
	was := Clock
	Clock = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		n++
		return time.Date(2026, 12, 3, 9, 0, n, 0, time.FixedZone("EST", -5*3600))
	}
	t.Cleanup(func() { Clock = was })
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if got, _ := Eval("GETDATE", nil); got.(time.Time).Hour() != 9 {
					t.Errorf("GETDATE = %v, want the local hour 9", got)
					return
				}
				if got, _ := Eval("GETUTCDATE", nil); got.(time.Time).Hour() != 14 {
					t.Errorf("GETUTCDATE = %v, want the UTC hour 14", got)
					return
				}
			}
		}()
	}
	wg.Wait()
}
