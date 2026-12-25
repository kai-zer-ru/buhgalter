package deposit

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

//go:embed calendar/*.json
var embeddedCalendars embed.FS

type yearFile struct {
	Months map[string][]int `json:"months"`
}

type Calendar struct {
	extraDir string
	cache    map[int]map[int]map[int]bool
}

var calendarDir string

func SetCalendarDir(dir string) {
	calendarDir = dir
}

func DefaultCalendar() *Calendar {
	return NewCalendar(calendarDir)
}

func NewCalendar(extraDir string) *Calendar {
	return &Calendar{extraDir: extraDir, cache: map[int]map[int]map[int]bool{}}
}

// NonWorking reports a day listed in the year JSON. Missing year falls back to Saturday and Sunday.
func (c *Calendar) NonWorking(day time.Time) bool {
	year := day.Year()
	if c.cache[year] == nil {
		c.cache[year] = c.loadYear(year)
	}
	months := c.cache[year]
	if months == nil {
		wd := day.Weekday()
		return wd == time.Saturday || wd == time.Sunday
	}
	return months[int(day.Month())][day.Day()]
}

func (c *Calendar) Working(day time.Time) bool {
	return !c.NonWorking(day)
}

func (c *Calendar) loadYear(year int) map[int]map[int]bool {
	name := fmt.Sprintf("%d.json", year)
	var raw []byte
	var err error
	if c.extraDir != "" {
		raw, err = os.ReadFile(filepath.Join(c.extraDir, name))
	}
	if err != nil || len(raw) == 0 {
		raw, err = embeddedCalendars.ReadFile("calendar/" + name)
		if err != nil {
			return nil
		}
	}
	var parsed yearFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	out := map[int]map[int]bool{}
	for monthKey, days := range parsed.Months {
		month, err := strconv.Atoi(monthKey)
		if err != nil || month < 1 || month > 12 {
			continue
		}
		set := map[int]bool{}
		for _, d := range days {
			set[d] = true
		}
		out[month] = set
	}
	return out
}
