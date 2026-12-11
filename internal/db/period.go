package db

import (
	"time"
)

// should this be in db package ???

type Period string

const (
	PeriodDay     Period = "day"
	PeriodWeek    Period = "week"
	PeriodMonth   Period = "month"
	PeriodYear    Period = "year"
	PeriodAllTime Period = "all_time"
)

func (p Period) IsZero() bool {
	return p == ""
}

func StartTimeFromPeriod(p Period) time.Time {
	now := time.Now()
	switch p {
	case "day":
		return now.AddDate(0, 0, -1)
	case "week":
		return now.AddDate(0, 0, -7)
	case "month":
		return now.AddDate(0, -1, 0)
	case "year":
		return now.AddDate(-1, 0, 0)
	case "all_time":
		return time.Time{}
	default:
		// default 1 day
		return now.AddDate(0, 0, -1)
	}
}

type StepInterval string

const (
	StepDay     StepInterval = "day"
	StepWeek    StepInterval = "week"
	StepMonth   StepInterval = "month"
	StepYear    StepInterval = "year"
	StepDefault StepInterval = "day"

	DefaultRange int = 12
)

// LocalDayStart returns the first instant on or after a calendar date in loc.
// When a timezone transition skips midnight, the day starts at the transition.
func LocalDayStart(date time.Time, loc *time.Location) time.Time {
	year, month, day := date.Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	spanStart := midnight.Add(-24 * time.Hour).In(loc)
	for {
		_, offset := spanStart.Zone()
		_, next := spanStart.ZoneBounds()
		start := midnight.Add(-time.Duration(offset) * time.Second)
		if start.Before(spanStart) {
			start = spanStart
		}
		if !next.After(spanStart) || start.Before(next) {
			return start.In(loc)
		}
		spanStart = next
	}
}

// start is the time of 00:00 at the beginning of opts.Range opts.Steps ago,
// end is the end time of the current opts.Step.
// E.g. if step is StepWeek and range is 4, start will be the time 00:00 on Sunday on the 4th week ago,
// and end will be 23:59:59 on Saturday at the end of the current week.
// If opts.Year (or opts.Year + opts.Month) is provided, start and end will simply by the start and end times of that year/month.
func ListenActivityOptsToTimes(opts ListenActivityOpts) (start, end time.Time) {
	loc := opts.Timezone
	if loc == nil {
		loc, _ = time.LoadLocation("UTC")
	}
	now := time.Now().In(loc)

	// If Year (and optionally Month) are specified, use calendar boundaries
	if opts.Year != 0 {
		month := time.January
		months := 12
		if opts.Month != 0 {
			month = time.Month(opts.Month)
			months = 1
		}
		date := time.Date(opts.Year, month, 1, 0, 0, 0, 0, time.UTC)
		start = LocalDayStart(date, loc)
		end = LocalDayStart(date.AddDate(0, months, 0), loc).Add(-time.Nanosecond)
		return start, end
	}

	// X days ago + today = range
	opts.Range = opts.Range - 1

	// Determine step and align accordingly
	switch opts.Step {
	case StepWeek:
		// Align to most recent Sunday
		weekday := int(now.Weekday()) // Sunday = 0
		startOfThisWeek := time.Date(now.Year(), now.Month(), now.Day()-weekday, 0, 0, 0, 0, loc)
		// need to subtract 1 from range for week because we are going back from the beginning of this
		// week, so we sort of already went back a week
		start = startOfThisWeek.AddDate(0, 0, -7*(opts.Range-1))
		end = startOfThisWeek.AddDate(0, 0, 7).Add(-time.Nanosecond)

	case StepMonth:
		firstOfThisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		start = firstOfThisMonth.AddDate(0, -opts.Range, 0)
		end = firstOfThisMonth.AddDate(0, 1, 0).Add(-time.Nanosecond)

	case StepYear:
		firstOfThisYear := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, loc)
		start = firstOfThisYear.AddDate(-opts.Range, 0, 0)
		end = firstOfThisYear.AddDate(1, 0, 0).Add(-time.Nanosecond)

	default:
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		start = LocalDayStart(today.AddDate(0, 0, -opts.Range), loc)
		end = LocalDayStart(today.AddDate(0, 0, 1), loc).Add(-time.Nanosecond)
	}

	return start, end
}
