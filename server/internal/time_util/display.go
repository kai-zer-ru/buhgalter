package time_util

import "time"

// User-facing display layouts (change here to update the whole project).
// See docs/date-time-display.md
const (
	DisplayDateLayout          = "02.01.2006"
	DisplayDateTimeLayout      = "02.01.2006 15:04:05"
	DisplayDateTimeShortLayout = "02.01.2006 15:04"
)

func displayLocation(timezone string) (*time.Location, error) {
	if timezone == "" {
		timezone = "Europe/Moscow"
	}
	return time.LoadLocation(timezone)
}

func formatDisplayInTimezone(value, timezone, layout string) string {
	tm, err := ParseFlexibleUTC(value)
	if err != nil {
		return value
	}
	loc, err := displayLocation(timezone)
	if err != nil {
		return value
	}
	return tm.In(loc).Format(layout)
}

func FormatDisplayDateInTimezone(value, timezone string) string {
	return formatDisplayInTimezone(value, timezone, DisplayDateLayout)
}

func FormatDisplayDateTimeInTimezone(value, timezone string) string {
	return formatDisplayInTimezone(value, timezone, DisplayDateTimeLayout)
}

func FormatDisplayDateTimeShortInTimezone(value, timezone string) string {
	return formatDisplayInTimezone(value, timezone, DisplayDateTimeShortLayout)
}
