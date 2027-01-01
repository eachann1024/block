package plugins

import (
	"errors"
	"time"
	_ "time/tzdata" // Include IANA zones on systems without a zoneinfo database.
)

// SchedulerCalendar describes a daily or weekly wall-clock time.
type SchedulerCalendar struct {
	Time     string `json:"time"`
	Timezone string `json:"timezone"`
	Weekday  *int   `json:"weekday,omitempty"`
}

func (c SchedulerCalendar) parse() (*time.Location, time.Time, error) {
	if c.Weekday != nil && (*c.Weekday < 0 || *c.Weekday > 6) {
		return nil, time.Time{}, errors.New("weekday must be 0 (Sunday) through 6 (Saturday)")
	}
	clock, err := time.Parse("15:04", c.Time)
	if err != nil || len(c.Time) != 5 {
		return nil, time.Time{}, errors.New("calendar time must be HH:MM")
	}
	if c.Timezone == "" || c.Timezone == "Local" || len(c.Timezone) > 128 {
		return nil, time.Time{}, errors.New("calendar requires an IANA timezone")
	}
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return nil, time.Time{}, errors.New("unknown calendar timezone")
	}
	return loc, clock, nil
}

// Check only the latest matching slot. Local dates are advanced at UTC midnight
// to avoid skipping a date when a timezone transition crosses midnight.
func (j ScheduledJob) due(now time.Time) bool {
	if j.Paused {
		return false
	}
	anchor := parseScheduledTime(j.LastRunAt)
	if anchor.IsZero() {
		anchor = parseScheduledTime(j.RegisteredAt)
	}
	if j.Calendar == nil {
		return anchor.IsZero() || now.Sub(anchor) >= time.Duration(clampSchedulerInterval(j.IntervalSec))*time.Second
	}
	loc, clock, err := j.Calendar.parse()
	if err != nil || anchor.IsZero() {
		return false
	}
	y, m, d := now.In(loc).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	for i := 0; i <= 14; i++ {
		date := day.AddDate(0, 0, -i)
		if w := j.Calendar.Weekday; w != nil && date.Weekday() != time.Weekday(*w) {
			continue
		}
		year, month, dom := date.Date()
		slot := time.Date(year, month, dom, clock.Hour(), clock.Minute(), 0, 0, loc)
		// A spring-forward gap has no such wall time. For repeated hours
		// time.Date picks a single occurrence for the entire date.
		if slot.After(now) || slot.Hour() != clock.Hour() || slot.Minute() != clock.Minute() || slot.Day() != dom {
			continue
		}
		return slot.After(anchor) && (j.Missed == "once" || now.Sub(slot) < time.Minute)
	}
	return false
}

func scheduledJobActive(dir, id, event, registeredAt string) bool {
	mu := schedulerLock(dir)
	mu.Lock()
	defer mu.Unlock()
	jobs, err := loadScheduledJobsDir(dir)
	if err != nil {
		return false
	}
	for _, job := range jobs {
		if job.ID == id {
			return !job.Paused && job.RegisteredAt == registeredAt && (job.Event == event || job.Event == "" && event == defaultSchedulerEvent)
		}
	}
	return false
}
