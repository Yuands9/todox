package todo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	ics "github.com/arran4/golang-ical"
)

type CalendarAgenda struct {
	Events  []ExternalEvent
	Problem string
}

type calendarCache struct {
	sync.Mutex
	refresh     sync.Mutex
	address     string
	calendar    *ics.Calendar
	nextRefresh time.Time
	problem     string
}

var calendarClient = &http.Client{
	Timeout: 12 * time.Second,
	CheckRedirect: func(request *http.Request, previous []*http.Request) error {
		if len(previous) >= 5 || request.URL.Scheme != "https" || request.URL.User != nil {
			return errors.New("日历服务器的重定向无效")
		}
		return nil
	},
}

func (store *Store) CalendarSubscription() (string, error) {
	var address string
	err := store.GetJSON("calendar_subscription", &address)
	return address, err
}

func (store *Store) SetCalendarSubscription(address string) error {
	address = strings.TrimSpace(address)
	if address != "" {
		source, err := url.Parse(address)
		if err != nil || source.Hostname() == "" || source.User != nil || (source.Scheme != "https" && source.Scheme != "webcal") {
			return errors.New("请输入 HTTPS 或 webcal 格式的日历订阅链接")
		}
		source.Scheme = "https"
		source.Fragment = ""
		address = source.String()
	}
	if err := store.SetJSON("calendar_subscription", address); err != nil {
		return err
	}
	cache := &store.calendar
	cache.Lock()
	cache.address, cache.calendar, cache.nextRefresh, cache.problem = address, nil, time.Time{}, ""
	cache.Unlock()
	return nil
}

// CalendarAgenda keeps the previous successful subscription visible if a refresh fails.
func (store *Store) CalendarAgenda(ctx context.Context, date string, location *time.Location, refresh bool) CalendarAgenda {
	var agenda CalendarAgenda
	events, err := store.ExternalEvents(date, location)
	if err != nil {
		agenda.Problem = err.Error()
	}
	agenda.Events = events
	cache := &store.calendar
	cache.refresh.Lock()
	defer cache.refresh.Unlock()
	address, err := store.CalendarSubscription()
	if err != nil {
		agenda.Problem = strings.TrimSpace(agenda.Problem + " 无法读取日历订阅设置")
		return agenda
	}
	day, err := time.ParseInLocation(DateLayout, date, location)
	if err != nil {
		return agenda
	}

	cache.Lock()
	if cache.address != address {
		cache.address, cache.calendar, cache.nextRefresh, cache.problem = address, nil, time.Time{}, ""
	}
	if address == "" {
		cache.Unlock()
		return agenda
	}
	if refresh || !time.Now().Before(cache.nextRefresh) {
		cache.Unlock()
		calendar, err := downloadCalendar(ctx, address)
		cache.Lock()
		if cache.address != address {
			cache.Unlock()
			return agenda
		}
		if err == nil {
			cache.calendar, cache.nextRefresh, cache.problem = calendar, time.Now().Add(30*time.Minute), ""
		} else {
			cache.nextRefresh, cache.problem = time.Now().Add(time.Minute), err.Error()
		}
	}
	calendar, problem := cache.calendar, cache.problem
	cache.Unlock()
	if calendar != nil {
		agenda.Events = append(agenda.Events, eventsOnDay(calendar, day)...)
		sortCalendarEvents(agenda.Events)
	}
	agenda.Problem = strings.TrimSpace(agenda.Problem + " " + problem)
	return agenda
}

func downloadCalendar(ctx context.Context, address string) (*ics.Calendar, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || request.URL.Scheme != "https" || request.URL.User != nil {
		return nil, errors.New("日历订阅链接无效")
	}
	request.Header.Set("Accept", "text/calendar")
	response, err := calendarClient.Do(request)
	if err != nil {
		return nil, errors.New("无法连接日历服务器，可稍后重新读取")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("日历服务器未返回可用内容，请检查订阅链接")
	}
	if response.ContentLength > maxCalendarBytes {
		return nil, errors.New("订阅日历不能超过 4 MiB")
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, maxCalendarBytes+1))
	if err != nil {
		return nil, errors.New("订阅日历下载未完成，可稍后重新读取")
	}
	if len(content) > maxCalendarBytes {
		return nil, errors.New("订阅日历不能超过 4 MiB")
	}
	return parseCalendar(bytes.NewReader(content))
}
