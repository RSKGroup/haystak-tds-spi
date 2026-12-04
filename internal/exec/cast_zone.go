// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"regexp"
	"strings"
)

var (
	reZoneISO1   = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,3})?$`)
	reZoneISO2   = regexp.MustCompile(`^\d{4}-\d{1,2}-\d{1,2}T\d\d:\d\d:\d\d(?:\.\d+)?$`)
	reZoneT      = regexp.MustCompile(`^\d+(?:[-/.]\d+){0,2}T`)
	reZoneDate   = regexp.MustCompile(`^\d{4}-\d\d-\d\d$`)
	reZoneClock  = regexp.MustCompile(`^\d{1,2}:\d\d(?::\d\d(?:[.:]\d+)?)?$`)
	reZoneClock2 = regexp.MustCompile(`^\d{1,2}:\d\d(?::\d\d(?:[.:]\d+)?)?\s*[AaPp][Mm]$`)
	reZoneOffset = regexp.MustCompile(`([+-])(\d\d):(\d\d)$`)
)

// splitZone takes the zone off the end of a date text as SQL Server reads it for the type: a Z or a +hh:mm. A datetime and a smalldatetime take only a Z, after the T form with seconds, a date or a clock alone; the other types take a Z or an offset (to +14:00) after the T form with seconds attached, a date alone attached (offset only), a clock, or a date and a clock in any other form. It returns the text without the zone, the zone as +hh:mm and false where SQL Server refuses the text.
func splitZone(s, typ string) (string, string, bool) {
	t := strings.TrimSpace(s)
	zone, body := "", ""
	z := strings.HasSuffix(t, "Z")
	switch m := reZoneOffset.FindStringSubmatchIndex(t); {
	case z:
		zone, body = "+00:00", t[:len(t)-1]
	case m != nil && m[0] > 0 && (t[m[0]-1] == ' ' || t[m[0]-1] >= '0' && t[m[0]-1] <= '9' || t[m[0]-1] == 'M' || t[m[0]-1] == 'm'):
		hh, mm := atoiSafe(t[m[4]:m[5]]), atoiSafe(t[m[6]:m[7]])
		if hh*60+mm > 14*60 || mm > 59 {
			return "", "", false
		}
		zone, body = t[m[0]:], t[:m[0]]
		if hh == 0 && mm == 0 {
			zone = "+00:00"
		}
	default:
		return s, "", true
	}
	spaced := body != strings.TrimRight(body, " \t")
	body = strings.TrimRight(body, " \t")
	old := typ == "DATETIME" || typ == "SMALLDATETIME"
	if body == "" || strings.HasSuffix(body, "Z") || old && !z {
		return "", "", false
	}
	switch {
	case reZoneT.MatchString(body):
		if spaced && !old || old && !reZoneISO1.MatchString(body) || !old && !reZoneISO2.MatchString(body) {
			return "", "", false
		}
	case reZoneDate.MatchString(body):
		if spaced && !old {
			return "", "", false
		}
	case reZoneClock.MatchString(body):
	case reZoneClock2.MatchString(body):
		if old || z && !spaced {
			return "", "", false
		}
	default:
		if old || !strings.Contains(body, ":") || z && !spaced && (body[len(body)-1] < '0' || body[len(body)-1] > '9') {
			return "", "", false
		}
	}
	return body, zone, true
}
