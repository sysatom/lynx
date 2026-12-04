package main

import (
	"strconv"
	"strings"

	"github.com/bytedance/sonic"
)

// diskSnapshot is the health view we keep between polls.
type diskSnapshot struct {
	Device   string
	Passed   *bool
	Temp     int
	HasTemp  bool
	Prefails []smartAttr
	NVMeWarn int
	HasNVMe  bool
}

type smartAttr struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	WhenFailed string `json:"when_failed"`
}

type smartctlJSON struct {
	SmartStatus *struct {
		Passed *bool `json:"passed"`
	} `json:"smart_status"`
	Temperature *struct {
		Current *int `json:"current"`
	} `json:"temperature"`
	ATA *struct {
		Table []smartAttr `json:"table"`
	} `json:"ata_smart_attributes"`
	NVMe *struct {
		Temperature     *int `json:"temperature"`
		CriticalWarning *int `json:"critical_warning"`
	} `json:"nvme_smart_health_information_log"`
}

func parseSmartctlJSON(device, raw string) (diskSnapshot, error) {
	var doc smartctlJSON
	if err := sonic.Unmarshal([]byte(raw), &doc); err != nil {
		return diskSnapshot{}, err
	}
	d := diskSnapshot{Device: device}
	if doc.SmartStatus != nil {
		d.Passed = doc.SmartStatus.Passed
	}
	if doc.Temperature != nil && doc.Temperature.Current != nil {
		d.Temp = *doc.Temperature.Current
		d.HasTemp = true
	}
	if doc.ATA != nil {
		for _, a := range doc.ATA.Table {
			if strings.EqualFold(strings.TrimSpace(a.WhenFailed), "FAILING_NOW") {
				d.Prefails = append(d.Prefails, a)
			}
		}
	}
	if doc.NVMe != nil {
		d.HasNVMe = true
		if doc.NVMe.CriticalWarning != nil {
			d.NVMeWarn = *doc.NVMe.CriticalWarning
		}
		if !d.HasTemp && doc.NVMe.Temperature != nil {
			d.Temp = *doc.NVMe.Temperature
			d.HasTemp = true
		}
	}
	return d, nil
}

func (d diskSnapshot) failed() bool {
	if d.Passed != nil && !*d.Passed {
		return true
	}
	return d.HasNVMe && d.NVMeWarn != 0
}

type diskEvent struct {
	Type  string
	Title string
	Key   string
	Attr  *smartAttr
}

func classifyDisk(hasPrev bool, prev, cur diskSnapshot, tempLimit int) []diskEvent {
	if !hasPrev {
		return nil
	}
	events := diskHealthEvents(prev, cur)
	events = append(events, diskPrefailEvents(prev, cur)...)
	return append(events, diskTempEvents(prev, cur, tempLimit)...)
}

func diskHealthEvents(prev, cur diskSnapshot) []diskEvent {
	var events []diskEvent
	if !prev.failed() && cur.failed() {
		events = append(events, diskEvent{
			Type:  "smart.disk.failed",
			Title: "SMART: " + cur.Device + " overall health failed",
			Key:   "smart.disk.failed",
		})
	}
	if prev.failed() && !cur.failed() && cur.Passed != nil && *cur.Passed {
		events = append(events, diskEvent{
			Type:  "smart.disk.recovered",
			Title: "SMART: " + cur.Device + " overall health recovered",
			Key:   "smart.disk.recovered",
		})
	}
	return events
}

func diskPrefailEvents(prev, cur diskSnapshot) []diskEvent {
	prevFail := map[int]struct{}{}
	for _, a := range prev.Prefails {
		prevFail[a.ID] = struct{}{}
	}
	var events []diskEvent
	for i := range cur.Prefails {
		a := cur.Prefails[i]
		if _, ok := prevFail[a.ID]; ok {
			continue
		}
		name := a.Name
		if name == "" {
			name = "attribute"
		}
		events = append(events, diskEvent{
			Type:  "smart.disk.prefail",
			Title: "SMART: " + cur.Device + " pre-fail attribute " + name,
			Key:   "smart.disk.prefail:" + strconv.Itoa(a.ID),
			Attr:  &cur.Prefails[i],
		})
	}
	return events
}

func diskTempEvents(prev, cur diskSnapshot, tempLimit int) []diskEvent {
	if tempLimit <= 0 || !cur.HasTemp {
		return nil
	}
	var events []diskEvent
	hot := cur.Temp >= tempLimit
	wasHot := prev.HasTemp && prev.Temp >= tempLimit
	if hot && !wasHot {
		events = append(events, diskEvent{
			Type:  "smart.disk.temperature_high",
			Title: "SMART: " + cur.Device + " temperature is high",
			Key:   "smart.disk.temperature_high",
		})
	}
	if wasHot && cur.Temp <= tempLimit-2 {
		events = append(events, diskEvent{
			Type:  "smart.disk.temperature_recovered",
			Title: "SMART: " + cur.Device + " temperature is back to normal",
			Key:   "smart.disk.temperature_recovered",
		})
	}
	return events
}
