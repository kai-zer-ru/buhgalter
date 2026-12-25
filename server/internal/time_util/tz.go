package time_util

import (
	"fmt"
	"time"
)

func MonthBoundsUTC(tz string, now time.Time) (start, end string, err error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", "", fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	inTZ := now.In(loc)
	year, month, _ := inTZ.Date()
	monthStart := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	monthEnd := time.Date(year, month+1, 0, 23, 59, 59, 0, loc)
	return FormatUTC(monthStart.UTC()), FormatUTC(monthEnd.UTC()), nil
}

func TodayStartUTC(tz string, now time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	inTZ := now.In(loc)
	year, month, day := inTZ.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, loc).UTC(), nil
}

func IsOverdueInTZ(dueDate, now time.Time, tz string) (bool, error) {
	todayStart, err := TodayStartUTC(tz, now)
	if err != nil {
		return false, err
	}
	return dueDate.Before(todayStart), nil
}

func IsFutureInTZ(txDate, now time.Time, tz string) (bool, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return false, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return txDate.In(loc).After(now.In(loc)), nil
}
