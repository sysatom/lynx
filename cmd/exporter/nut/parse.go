package main

import (
	"strconv"
	"strings"
	"time"
)

// upsSnapshot is one UPS as reported by upsc.
type upsSnapshot struct {
	Name    string
	Status  string
	Charge  string
	Runtime string
	Load    string
	flags   map[string]bool
}

func parseUpsc(name, out string) upsSnapshot {
	u := upsSnapshot{Name: name, flags: map[string]bool{}}
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "ups.status":
			u.Status = val
			u.flags = parseUpsFlags(val)
		case "battery.charge":
			u.Charge = val
		case "battery.runtime":
			u.Runtime = val
		case "ups.load":
			u.Load = val
		}
	}
	if u.flags == nil {
		u.flags = map[string]bool{}
	}
	return u
}

func parseUpsFlags(status string) map[string]bool {
	flags := map[string]bool{}
	for tok := range strings.FieldsSeq(strings.ToUpper(status)) {
		flags[tok] = true
	}
	return flags
}

func (u upsSnapshot) onBattery() bool { return u.flags["OB"] }
func (u upsSnapshot) online() bool    { return u.flags["OL"] }
func (u upsSnapshot) lowBattery() bool {
	return u.flags["LB"]
}

func (u upsSnapshot) runtimeSeconds() (int, bool) {
	if strings.TrimSpace(u.Runtime) == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(strings.Fields(u.Runtime)[0]))
	if err != nil {
		return 0, false
	}
	return n, true
}

type upsEvent struct {
	Type  string
	Title string
	Key   string
}

func classifyUPS(hasPrev bool, prev, cur upsSnapshot, runtimeLow int, reminder time.Duration, lastReminder time.Time, now time.Time) ([]upsEvent, time.Time) {
	if !hasPrev {
		return nil, lastReminder
	}
	events := upsStatusEvents(prev, cur, runtimeLow)
	return upsReminder(events, prev, cur, reminder, lastReminder, now)
}

func upsEventKey(typ, extra string) string {
	if extra == "" {
		return typ
	}
	return typ + ":" + extra
}

func upsStatusEvents(prev, cur upsSnapshot, runtimeLow int) []upsEvent {
	var events []upsEvent
	if !prev.onBattery() && cur.onBattery() {
		events = append(events, upsEvent{
			Type:  "nut.ups.on_battery",
			Title: "UPS " + cur.Name + " is on battery",
			Key:   upsEventKey("nut.ups.on_battery", "start"),
		})
	}
	if prev.onBattery() && cur.online() && !cur.onBattery() {
		events = append(events, upsEvent{
			Type:  "nut.ups.online",
			Title: "UPS " + cur.Name + " is back online",
			Key:   upsEventKey("nut.ups.online", ""),
		})
	}
	if !prev.lowBattery() && cur.lowBattery() {
		events = append(events, upsEvent{
			Type:  "nut.ups.low_battery",
			Title: "UPS " + cur.Name + " reports a low battery",
			Key:   upsEventKey("nut.ups.low_battery", ""),
		})
	}
	if runtimeLow <= 0 {
		return events
	}
	curSec, curOK := cur.runtimeSeconds()
	prevSec, prevOK := prev.runtimeSeconds()
	if curOK && curSec < runtimeLow && !(prevOK && prevSec < runtimeLow) {
		events = append(events, upsEvent{
			Type:  "nut.ups.runtime_low",
			Title: "UPS " + cur.Name + " runtime is low",
			Key:   upsEventKey("nut.ups.runtime_low", ""),
		})
	}
	return events
}

func upsReminder(events []upsEvent, prev, cur upsSnapshot, reminder time.Duration, lastReminder time.Time, now time.Time) ([]upsEvent, time.Time) {
	if reminder <= 0 || !cur.onBattery() || (!prev.onBattery() && cur.onBattery()) {
		if !prev.onBattery() && cur.onBattery() {
			return events, now
		}
		return events, lastReminder
	}
	if !lastReminder.IsZero() && now.Before(lastReminder.Add(reminder)) {
		return events, lastReminder
	}
	bucket := now.UTC().Truncate(reminder).Unix()
	events = append(events, upsEvent{
		Type:  "nut.ups.on_battery",
		Title: "UPS " + cur.Name + " is still on battery",
		Key:   upsEventKey("nut.ups.on_battery", "reminder:"+strconv.FormatInt(bucket, 10)),
	})
	return events, now
}
