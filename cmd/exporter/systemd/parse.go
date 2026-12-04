package main

import (
	"strings"
)

// unitSnapshot is one systemd unit's show(1) properties.
type unitSnapshot struct {
	ID          string
	ActiveState string
	SubState    string
	Result      string
	Description string
	LoadState   string
	NRestarts   string
}

func parseSystemctlShow(out string) []unitSnapshot {
	var units []unitSnapshot
	var cur unitSnapshot
	has := false
	flush := func() {
		if !has {
			return
		}
		if cur.ID == "" {
			cur = unitSnapshot{}
			has = false
			return
		}
		units = append(units, cur)
		cur = unitSnapshot{}
		has = false
	}
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		has = true
		switch key {
		case "Id":
			cur.ID = val
		case "ActiveState":
			cur.ActiveState = val
		case "SubState":
			cur.SubState = val
		case "Result":
			cur.Result = val
		case "Description":
			cur.Description = val
		case "LoadState":
			cur.LoadState = val
		case "NRestarts":
			cur.NRestarts = val
		}
	}
	flush()
	return units
}

func isStableActive(state string) bool {
	switch state {
	case "active", "inactive", "failed":
		return true
	default:
		return false
	}
}

func isFailed(u unitSnapshot) bool {
	if u.ActiveState == "failed" {
		return true
	}
	return u.ActiveState == "inactive" && u.SubState == "failed"
}

func sameUnit(a, b unitSnapshot) bool {
	return a.ActiveState == b.ActiveState && a.SubState == b.SubState && a.Result == b.Result && a.LoadState == b.LoadState
}

// classifyUnit returns a catalog type for a transition. remember is false
// for transient states (activating, deactivating) so the last stable
// snapshot is kept. The first observed stable state is a silent baseline.
func classifyUnit(hasPrev bool, prev, cur unitSnapshot) (typ string, remember bool) {
	if !isStableActive(cur.ActiveState) {
		return "", false
	}
	if !hasPrev {
		return "", true
	}
	if sameUnit(prev, cur) {
		return "", true
	}
	if isFailed(cur) {
		return "systemd.unit.failed", true
	}
	if isFailed(prev) && cur.ActiveState == "active" {
		return "systemd.unit.recovered", true
	}
	return "systemd.unit.changed", true
}

func unitTitle(typ string, u unitSnapshot, host string) string {
	switch typ {
	case "systemd.unit.failed":
		return "systemd: " + u.ID + " failed on " + host
	case "systemd.unit.recovered":
		return "systemd: " + u.ID + " recovered on " + host
	default:
		return "systemd: " + u.ID + " is " + u.ActiveState + " on " + host
	}
}

func unitExternalID(host string, typ string, u unitSnapshot) string {
	return host + ":" + u.ID + ":" + typ + ":" + u.ActiveState + ":" + u.SubState + ":" + u.Result
}
