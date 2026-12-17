package calendar

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// "system" uses the Polish server clock, independent of the web display zone
// and of the two accelerated calendars. Its uptime is in real seconds.
var systemDate = regexp.MustCompile(`^[a-z]{2,4},\s*([0-9]{1,2})\s+([ivx]+)\s+([0-9]{4}),\s*([0-9]{1,2}):([0-9]{2}):([0-9]{2})$`)
var systemMonths = [...]string{"", "i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix", "x", "xi", "xii"}
var systemUnits = map[string]int64{
	"dzien": 86400, "dni": 86400,
	"godzina": 3600, "godziny": 3600, "godzin": 3600, "godzine": 3600,
	"minuta": 60, "minuty": 60, "minut": 60, "minute": 60,
	"sekunda": 1, "sekundy": 1, "sekund": 1, "sekunde": 1,
}

func systemStamp(raw string, zone *time.Location) []int64 {
	m := systemDate.FindStringSubmatch(polish.Replace(strings.ToLower(strings.TrimSpace(raw))))
	if m == nil {
		return nil
	}
	var month time.Month
	for i, name := range systemMonths {
		if name == m[2] {
			month = time.Month(i)
			break
		}
	}
	if month == 0 {
		return nil
	}
	num := func(i int) int { n, _ := strconv.Atoi(m[i]); return n }
	y, d, h, min, sec := num(3), num(1), num(4), num(5), num(6)
	t := time.Date(y, month, d, h, min, sec, 0, zone)
	// The same local hour occurs twice in October. Match both candidates
	// against server time and reported uptime. Reject normalized invalid dates.
	var times []int64
	for _, candidate := range []time.Time{t, t.Add(-time.Hour), t.Add(time.Hour)} {
		if candidate.Year() == y && candidate.Month() == month && candidate.Day() == d && candidate.Hour() == h && candidate.Minute() == min && candidate.Second() == sec {
			times = append(times, candidate.Unix())
		}
	}
	return times
}

func systemUptime(raw string) (int64, bool) {
	fields := strings.Fields(polish.Replace(strings.ToLower(strings.TrimSpace(strings.TrimSuffix(raw, ".")))))
	if len(fields) == 0 || len(fields) > 8 || len(fields)%2 != 0 {
		return 0, false
	}
	var total int64
	prev := int64(86401)
	for i := 0; i < len(fields); i += 2 {
		n, err := strconv.ParseUint(fields[i], 10, 32)
		unit := systemUnits[fields[i+1]]
		if err != nil || unit == 0 || unit >= prev || unit == 3600 && n >= 24 || unit < 3600 && n >= 60 {
			return 0, false
		}
		total += int64(n) * unit
		prev = unit
	}
	return total, true
}

func parseSystem(p map[string]string, now int64) (int64, worldPoint, error) {
	bad := func(reason string) (int64, worldPoint, error) {
		return 0, worldPoint{}, fmt.Errorf("Nieprawidlowy pomiar system (%s). Wpisz ponownie system.", reason)
	}
	percent, err := strconv.ParseUint(p["darkness"], 10, 8)
	if err != nil || percent > 100 {
		return bad("procent Ciemnosci")
	}
	// Uptime is optional corroboration, particularly for a repeated local
	// hour in autumn. All elapsed times are derived from the restart stamp.
	raw, reported := p["uptime"]
	uptime, ok := systemUptime(raw)
	if reported && !ok {
		return bad("czas istnienia")
	}
	zone, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		return bad("brak strefy Europe/Warsaw na serwerze")
	}
	born := systemStamp(p["born"], zone)
	local := systemStamp(p["local_time"], zone)
	if len(born) == 0 || len(local) == 0 || (!reported && len(born) != 1) {
		return bad("data")
	}
	for _, at := range local {
		if at < now-300 || at > now+60 {
			continue
		}
		for _, start := range born {
			delta := at - start - uptime
			if start > 0 && start <= at && (!reported || (delta >= -2 && delta <= 2)) {
				return start, worldPoint{At: at, Percent: int(percent)}, nil
			}
		}
		return bad("daty nie zgadzaja sie z czasem istnienia")
	}
	return bad("nieaktualny czas lokalny Arkadii")
}
