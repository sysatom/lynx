package fakes

import (
	"net/http"
	"strings"
	"time"
)

// Drone is a fake Drone /api/repos/{repo}/builds server.
type Drone struct {
	server
	token  string
	builds []map[string]any
}

// NewDrone starts a fake with one successful baseline build.
func NewDrone(token string) *Drone {
	now := time.Now().UTC().Add(-time.Hour).Unix()
	f := &Drone{
		token: token,
		builds: []map[string]any{
			{"id": 71, "number": 5, "status": "success", "created": now, "finished": now},
		},
	}
	f.start(f.handler())
	return f
}

// SetBuild updates a build's status and finished timestamp.
func (f *Drone) SetBuild(id int, status string, finished int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, b := range f.builds {
		if idEQ(b["id"], id) {
			b["status"] = status
			b["finished"] = finished
		}
	}
}

// Add appends a build (newest first, matching the vendor API).
func (f *Drone) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.builds = append([]map[string]any{rec}, f.builds...)
}

func (f *Drone) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r, f.token) {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, f.builds)
	}
}

// Grafana is a fake Grafana Alertmanager v2 alerts server.
type Grafana struct {
	server
	token  string
	alerts []map[string]any
}

// NewGrafana starts a fake with one already-active baseline alert.
func NewGrafana(token string) *Grafana {
	f := &Grafana{
		token:  token,
		alerts: []map[string]any{grafanaAlert("a1b2c3d4e5f6a7b8", "HighCPU", "CPU is high on host-a", "2026-11-01T10:00:00.000Z")},
	}
	f.start(f.handler())
	return f
}

func grafanaAlert(fp, name, summary, startsAt string) map[string]any {
	return map[string]any{
		"fingerprint": fp,
		"status":      map[string]any{"state": "active", "silencedBy": []any{}, "inhibitedBy": []any{}},
		"labels":      map[string]any{"alertname": name, "instance": "host-a:9100", "severity": "warning"},
		"annotations": map[string]any{"summary": summary},
		"startsAt":    startsAt,
		"endsAt":      "0001-01-01T00:00:00.000Z",
		"updatedAt":   startsAt,
	}
}

// ClearAlerts resolves every firing alert (empty list).
func (f *Grafana) ClearAlerts() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alerts = []map[string]any{}
}

// SetAlerts replaces the alert list.
func (f *Grafana) SetAlerts(alerts []map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alerts = alerts
}

// FiringAlert is a convenience constructor for a new firing Grafana alert.
func FiringAlert(fingerprint, name, startsAt string) map[string]any {
	return grafanaAlert(fingerprint, name, name, startsAt)
}

func (f *Grafana) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r, f.token) {
			unauthorized(w)
			return
		}
		if r.URL.Path != "/api/alertmanager/grafana/api/v2/alerts" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, f.alerts)
	}
}

// Prometheus is a fake Prometheus /api/v1/alerts server.
type Prometheus struct {
	server
	alerts []map[string]any
}

// NewPrometheus starts a fake with one already-firing baseline alert.
func NewPrometheus() *Prometheus {
	f := &Prometheus{
		alerts: []map[string]any{promAlert("HighRequestLatency", "2018-07-01T20:10:51.781Z")},
	}
	f.start(f.handler())
	return f
}

func promAlert(name, activeAt string) map[string]any {
	return map[string]any{
		"labels":      map[string]any{"alertname": name, "instance": "localhost:9090", "severity": "page"},
		"annotations": map[string]any{"summary": "High request latency"},
		"state":       "firing",
		"activeAt":    activeAt,
		"value":       "1e+00",
	}
}

// ClearAlerts resolves every firing alert.
func (f *Prometheus) ClearAlerts() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alerts = []map[string]any{}
}

// SetAlerts replaces the alert list.
func (f *Prometheus) SetAlerts(alerts []map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alerts = alerts
}

// FiringPromAlert is a convenience constructor for a new firing Prometheus alert.
func FiringPromAlert(name, activeAt string) map[string]any {
	return promAlert(name, activeAt)
}

func (f *Prometheus) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/alerts" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"status": "success", "data": map[string]any{"alerts": f.alerts}})
	}
}

// NetAlertX is a fake NetAlertX /devices server.
type NetAlertX struct {
	server
	token   string
	devices []map[string]any
}

// NewNetAlertX starts a fake with two online baseline devices.
func NewNetAlertX(token string) *NetAlertX {
	f := &NetAlertX{
		token: token,
		devices: []map[string]any{
			{"devName": "Phone", "devMAC": "AA:BB:CC:DD:EE:01", "devStatus": "online", "devLastConnection": time.Now().UTC().Add(-time.Hour).Format("2006-01-02 15:04:05")},
			{"devName": "Laptop", "devMAC": "AA:BB:CC:DD:EE:02", "devStatus": "online", "devLastConnection": time.Now().UTC().Add(-time.Hour).Format("2006-01-02 15:04:05")},
		},
	}
	f.start(f.handler())
	return f
}

// SetStatus updates one device's devStatus by MAC. Coming online also
// refreshes devLastConnection to now, matching NetAlertX: that field
// is both OccurredAt and the ExternalID edge, so a stale value would
// bury the reconnect under newer Events in the default list page.
func (f *NetAlertX) SetStatus(mac, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.devices {
		if d["devMAC"] == mac {
			d["devStatus"] = status
			if status == "online" {
				d["devLastConnection"] = time.Now().UTC().Format("2006-01-02 15:04:05")
			}
		}
	}
}

func (f *NetAlertX) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r, f.token) {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"success": true, "devices": f.devices})
	}
}

// UptimeKuma is a fake Uptime Kuma status-page + heartbeat server.
type UptimeKuma struct {
	server
	statusPage map[string]any
	heartbeats map[string]any
}

// NewUptimeKuma starts a fake with two UP monitors on slug "default".
func NewUptimeKuma() *UptimeKuma {
	at := time.Now().UTC().Add(-time.Hour).Format("2006-01-02 15:04:05")
	f := &UptimeKuma{
		statusPage: map[string]any{
			"config":   map[string]any{"slug": "default", "title": "Service Status", "published": true},
			"incident": nil,
			"publicGroupList": []map[string]any{{
				"id": 1, "name": "Services", "weight": 1,
				"monitorList": []map[string]any{
					{"id": 1, "name": "Web", "type": "http"},
					{"id": 2, "name": "API", "type": "http"},
				},
			}},
			"maintenanceList": []any{},
		},
		heartbeats: map[string]any{
			"heartbeatList": map[string]any{
				"1": []map[string]any{{"monitorID": 1, "status": 1, "time": at, "msg": "200 - OK", "ping": 12, "important": true, "duration": 60}},
				"2": []map[string]any{{"monitorID": 2, "status": 1, "time": at, "msg": "200 - OK", "ping": 30, "important": true, "duration": 60}},
			},
		},
	}
	f.start(f.handler())
	return f
}

// SetStatus updates one monitor's latest heartbeat (0 down, 1 up, 3 maintenance).
func (f *UptimeKuma) SetStatus(id string, status int, at string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.heartbeats["heartbeatList"].(map[string]any)
	list[id] = []map[string]any{{"monitorID": 1, "status": status, "time": at, "msg": "", "ping": 10, "important": true, "duration": 60}}
}

func (f *UptimeKuma) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		payload := f.heartbeats
		if strings.HasPrefix(r.URL.Path, "/api/status-page/") && !strings.Contains(r.URL.Path, "/heartbeat/") {
			payload = f.statusPage
		}
		writeJSON(w, payload)
	}
}

// Transmission is a fake Transmission RPC torrent-get server.
type Transmission struct {
	server
	torrents []map[string]any
}

// NewTransmission starts a fake with one incomplete baseline torrent.
func NewTransmission() *Transmission {
	f := &Transmission{
		torrents: []map[string]any{{
			"hashString": "abc123", "name": "ubuntu.iso", "status": 4,
			"dateCreated": time.Now().UTC().Add(-2 * time.Hour).Unix(), "doneDate": 0, "percentDone": 0.5, "totalSize": 1000,
		}},
	}
	f.start(f.handler())
	return f
}

// CompleteFirst marks the first torrent completed.
func (f *Transmission) CompleteFirst() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.torrents[0]["percentDone"] = 1.0
	f.torrents[0]["doneDate"] = time.Now().UTC().Unix()
	f.torrents[0]["status"] = 6
}

// Add appends a torrent.
func (f *Transmission) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.torrents = append(f.torrents, rec)
}

// RemoveHash drops a torrent by hashString (emits torrent.removed).
func (f *Transmission) RemoveHash(hash string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var kept []map[string]any
	for _, t := range f.torrents {
		if t["hashString"] != hash {
			kept = append(kept, t)
		}
	}
	f.torrents = kept
}

func (f *Transmission) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Transmission-Session-Id") != "sess-1" {
			w.Header().Set("X-Transmission-Session-Id", "sess-1")
			w.WriteHeader(http.StatusConflict)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"result": "success", "arguments": map[string]any{"torrents": f.torrents}})
	}
}
