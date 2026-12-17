package bookings

import "time"

type AvailabilityWindow struct {
	DayOfWeek   int
	StartMinute int
	EndMinute   int
}

// IntervalsOverlap returns true when half-open intervals [aStart, aEnd) and [bStart, bEnd) overlap.
// Adjacent intervals like [10:00, 11:00) and [11:00, 12:00) do not overlap.
func IntervalsOverlap(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && aEnd.After(bStart)
}

// FitsAvailabilityWindows checks whether [startUTC, endUTC) fits completely within
// at least one availability window on the resource's local calendar day.
func FitsAvailabilityWindows(startUTC, endUTC time.Time, timezone string, windows []AvailabilityWindow) bool {
	if !startUTC.Before(endUTC) || len(windows) == 0 {
		return false
	}

	if timezone == "" {
		timezone = "UTC"
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return false
	}

	startLocal := startUTC.In(loc)
	endLocal := endUTC.In(loc)

	y1, m1, d1 := startLocal.Date()
	y2, m2, d2 := endLocal.Date()

	startMin := startLocal.Hour()*60 + startLocal.Minute()
	var endMin int

	if y1 == y2 && m1 == m2 && d1 == d2 {
		endMin = endLocal.Hour()*60 + endLocal.Minute()
		if endLocal.Second() > 0 || endLocal.Nanosecond() > 0 {
			endMin++
		}
	} else {
		nextDay := startLocal.AddDate(0, 0, 1)
		ny, nm, nd := nextDay.Date()
		if y2 == ny && m2 == nm && d2 == nd &&
			endLocal.Hour() == 0 && endLocal.Minute() == 0 && endLocal.Second() == 0 && endLocal.Nanosecond() == 0 {
			endMin = 1440
		} else {
			return false
		}
	}

	day := int(startLocal.Weekday())
	for _, w := range windows {
		if w.DayOfWeek == day && startMin >= w.StartMinute && endMin <= w.EndMinute {
			return true
		}
	}

	return false
}
