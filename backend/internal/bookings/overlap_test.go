package bookings

import (
	"testing"
	"time"
)

func utcTime(hour, min int) time.Time {
	// 2026-12-21 is a Monday (Weekday == 1)
	return time.Date(2026, 12, 21, hour, min, 0, 0, time.UTC)
}

func TestIntervalsOverlap(t *testing.T) {
	baseStart := utcTime(10, 0)
	baseEnd := utcTime(11, 0)

	cases := []struct {
		name     string
		start    time.Time
		end      time.Time
		expected bool
	}{
		{"exact duplicate", utcTime(10, 0), utcTime(11, 0), true},
		{"partial overlap left", utcTime(9, 30), utcTime(10, 30), true},
		{"partial overlap right", utcTime(10, 30), utcTime(11, 30), true},
		{"enclosed inside", utcTime(10, 15), utcTime(10, 45), true},
		{"enclosing outside", utcTime(9, 0), utcTime(12, 0), true},
		{"adjacent before", utcTime(9, 0), utcTime(10, 0), false},
		{"adjacent after", utcTime(11, 0), utcTime(12, 0), false},
		{"disjoint after", utcTime(12, 0), utcTime(13, 0), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := IntervalsOverlap(baseStart, baseEnd, tc.start, tc.end)
			if got != tc.expected {
				t.Fatalf("IntervalsOverlap = %v, want %v", got, tc.expected)
			}
		})
	}
}

func TestFitsAvailabilityWindows(t *testing.T) {
	// Monday 09:00..17:00
	windows := []AvailabilityWindow{
		{DayOfWeek: 1, StartMinute: 9 * 60, EndMinute: 17 * 60},
	}

	if !FitsAvailabilityWindows(utcTime(9, 0), utcTime(10, 30), "UTC", windows) {
		t.Fatalf("expected 09:00..10:30 UTC to fit Monday window")
	}
	if FitsAvailabilityWindows(utcTime(8, 30), utcTime(9, 30), "UTC", windows) {
		t.Fatalf("expected 08:30..09:30 UTC to fail before 09:00 window")
	}
	if FitsAvailabilityWindows(utcTime(16, 30), utcTime(17, 30), "UTC", windows) {
		t.Fatalf("expected 16:30..17:30 UTC to fail past 17:00 window")
	}

	// Verify timezone conversion: 14:00..15:00 UTC is 09:00..10:00 America/New_York (EST, UTC-5 in Dec)
	if !FitsAvailabilityWindows(utcTime(14, 0), utcTime(15, 0), "America/New_York", windows) {
		t.Fatalf("expected 14:00..15:00 UTC to fit 09:00..10:00 America/New_York")
	}
	if FitsAvailabilityWindows(utcTime(13, 0), utcTime(14, 0), "America/New_York", windows) {
		t.Fatalf("expected 13:00..14:00 UTC (08:00..09:00 EST) to fall outside 09:00..17:00 EST")
	}
}
