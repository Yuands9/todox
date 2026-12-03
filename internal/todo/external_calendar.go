package todo

import (
	"cmp"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	ics "github.com/arran4/golang-ical"
	"github.com/teambition/rrule-go"
)

type ExternalEvent struct {
	Title string
	Time  string
}

const maxCalendarBytes = 4 << 20

func (store *Store) CalendarFile() (string, error) {
	var path string
	err := store.GetJSON("calendar_file", &path)
	return path, err
}

func (store *Store) SetCalendarFile(path string) error {
	if path != "" {
		if _, err := readCalendar(path); err != nil {
			return err
		}
	}
	return store.SetJSON("calendar_file", path)
}

func readCalendar(path string) (*ics.Calendar, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("无法打开日历文件，请重新选择 .ics 文件")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCalendarBytes {
		return nil, errors.New("请选择不超过 4 MiB 的 .ics 日历文件")
	}
	return parseCalendar(io.LimitReader(file, maxCalendarBytes))
}

func parseCalendar(reader io.Reader) (*ics.Calendar, error) {
	calendar, err := ics.ParseCalendar(reader)
	if err != nil {
		return nil, errors.New("无法读取 .ics 日历内容")
	}
	return calendar, nil
}

func (store *Store) ExternalEvents(date string, location *time.Location) ([]ExternalEvent, error) {
	path, err := store.CalendarFile()
	if err != nil || path == "" {
		return nil, err
	}
	day, err := time.ParseInLocation(DateLayout, date, location)
	if err != nil {
		return nil, err
	}
	calendar, err := readCalendar(path)
	if err != nil {
		return nil, err
	}
	return eventsOnDay(calendar, day), nil
}

func eventsOnDay(calendar *ics.Calendar, day time.Time) []ExternalEvent {
	location := day.Location()
	next := day.AddDate(0, 0, 1)
	type occurrence struct {
		uid string
		at  int64
	}
	overrides := make(map[occurrence]bool)
	for _, event := range calendar.Events() {
		if original, err := event.GetRecurrenceID(); err == nil {
			overrides[occurrence{event.Id(), original.Unix()}] = true
		}
	}
	var events []ExternalEvent
	for _, event := range calendar.Events() {
		if status := event.GetProperty(ics.ComponentPropertyStatus); status != nil && status.Value == "CANCELLED" {
			continue
		}
		start, err := event.GetStartAt()
		if err != nil {
			continue
		}
		end, _ := event.GetEndAt()
		allDay := len(event.GetProperty(ics.ComponentPropertyDtStart).Value) == 8
		if allDay {
			start = calendarDateIn(start, location)
			if end.IsZero() {
				end = start.AddDate(0, 0, 1)
			} else {
				end = calendarDateIn(end, location)
			}
		}
		duration := max(end.Sub(start), 0)
		var starts rrule.Set
		starts.DTStart(start)
		starts.RDate(start)
		if property := event.GetProperty(ics.ComponentPropertyRrule); property != nil {
			if option, err := rrule.StrToROptionInLocation(property.Value, start.Location()); err == nil && option.Freq <= rrule.DAILY {
				option.Dtstart = start
				if rule, err := rrule.NewRRule(*option); err == nil {
					starts.RRule(rule)
				}
			}
		}
		if extra, err := event.GetRDates(); err == nil {
			for _, date := range extra {
				if allDay {
					date = calendarDateIn(date, location)
				}
				starts.RDate(date)
			}
		}
		if excluded, err := event.GetExDates(); err == nil {
			for _, date := range excluded {
				if allDay {
					date = calendarDateIn(date, location)
				}
				starts.ExDate(date)
			}
		}
		title := "未命名日程"
		if property := event.GetProperty(ics.ComponentPropertySummary); property != nil && strings.TrimSpace(property.Value) != "" {
			title = property.Value
		}
		for _, occurrenceStart := range starts.Between(day.Add(-duration), next, true) {
			if !occurrenceStart.Before(next) || occurrenceStart.Before(day) && !occurrenceStart.Add(duration).After(day) {
				continue
			}
			if event.GetProperty(ics.ComponentPropertyRecurrenceId) == nil && overrides[occurrence{event.Id(), occurrenceStart.Unix()}] {
				continue
			}
			label := occurrenceStart.In(location).Format("15:04")
			if allDay {
				label = "全天"
			} else if occurrenceStart.Before(day) {
				label = "进行中"
			}
			events = append(events, ExternalEvent{Title: title, Time: label})
		}
	}
	sortCalendarEvents(events)
	return events
}

func sortCalendarEvents(events []ExternalEvent) {
	slices.SortStableFunc(events, func(a, b ExternalEvent) int {
		if (a.Time == "全天") != (b.Time == "全天") {
			if a.Time == "全天" {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Time, b.Time)
	})
}

func calendarDateIn(date time.Time, location *time.Location) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, location)
}
