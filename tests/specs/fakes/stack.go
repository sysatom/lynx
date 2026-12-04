package fakes

import "github.com/sysatom/lynx/pkg/config"

// Stack holds one fake HTTP server per polling connector except
// Miniflux, which already has a shared minifluxtest fake used by the
// existing BDD spec and unit tests.
type Stack struct {
	Transmission *Transmission
	Memos        *Memos
	Gitea        *Gitea
	Shiori       *Shiori
	Karakeep     *Karakeep
	Kanboard     *Kanboard
	Firefly      *Firefly
	Drone        *Drone
	Trilium      *Trilium
	NocoDB       *NocoDB
	UptimeKuma   *UptimeKuma
	NetAlertX    *NetAlertX
	Wakapi       *Wakapi
	Komga        *Komga
	MeTube       *MeTube
	Navidrome    *Navidrome
	Duplicati    *Duplicati
	N8n          *N8n
	Grafana      *Grafana
	Prometheus   *Prometheus
	Flowbot      *Flowbot
}

// NewStack starts every fake.
func NewStack() *Stack {
	return &Stack{
		Transmission: NewTransmission(),
		Memos:        NewMemos(SharedToken),
		Gitea:        NewGitea(SharedToken),
		Shiori:       NewShiori(SharedUser, SharedPassword),
		Karakeep:     NewKarakeep(SharedToken),
		Kanboard:     NewKanboard(SharedToken),
		Firefly:      NewFirefly(SharedToken),
		Drone:        NewDrone(SharedToken),
		Trilium:      NewTrilium(SharedToken),
		NocoDB:       NewNocoDB(SharedToken),
		UptimeKuma:   NewUptimeKuma(),
		NetAlertX:    NewNetAlertX(SharedToken),
		Wakapi:       NewWakapi(SharedToken),
		Komga:        NewKomga(SharedToken),
		MeTube:       NewMeTube(),
		Navidrome:    NewNavidrome(SharedUser, SharedToken),
		Duplicati:    NewDuplicati(SharedPassword),
		N8n:          NewN8n(SharedToken),
		Grafana:      NewGrafana(SharedToken),
		Prometheus:   NewPrometheus(),
		Flowbot:      NewFlowbot(SharedToken),
	}
}

// Close stops every fake server.
func (s *Stack) Close() {
	if s == nil {
		return
	}
	closers := []interface{ Close() }{
		s.Transmission, s.Memos, s.Gitea, s.Shiori, s.Karakeep, s.Kanboard,
		s.Firefly, s.Drone, s.Trilium, s.NocoDB, s.UptimeKuma, s.NetAlertX,
		s.Wakapi, s.Komga, s.MeTube, s.Navidrome, s.Duplicati, s.N8n,
		s.Grafana, s.Prometheus, s.Flowbot,
	}
	for _, c := range closers {
		if c != nil {
			c.Close()
		}
	}
}

const bddInterval = "30s"

// Apply wires every fake into cfg so buildConnectors can construct them.
func (s *Stack) Apply(cfg *config.Config) {
	enable := func(c *config.ConnectorConfig, url string) {
		c.Enabled = true
		c.Endpoint = url
		c.Interval = bddInterval
	}

	enable(&cfg.Connectors.Transmission.ConnectorConfig, s.Transmission.URL())
	enable(&cfg.Connectors.Memos.ConnectorConfig, s.Memos.URL())
	cfg.Connectors.Memos.Token = SharedToken

	enable(&cfg.Connectors.Gitea.ConnectorConfig, s.Gitea.URL())
	cfg.Connectors.Gitea.Token = SharedToken
	cfg.Connectors.Gitea.Repos = []string{"o/r"}

	enable(&cfg.Connectors.Shiori.ConnectorConfig, s.Shiori.URL())
	cfg.Connectors.Shiori.Username = SharedUser
	cfg.Connectors.Shiori.Password = SharedPassword

	enable(&cfg.Connectors.Karakeep.ConnectorConfig, s.Karakeep.URL())
	cfg.Connectors.Karakeep.APIKey = SharedToken

	enable(&cfg.Connectors.Kanboard.ConnectorConfig, s.Kanboard.URL())
	cfg.Connectors.Kanboard.Token = SharedToken
	cfg.Connectors.Kanboard.ProjectID = 3

	enable(&cfg.Connectors.FireflyIII.ConnectorConfig, s.Firefly.URL())
	cfg.Connectors.FireflyIII.Token = SharedToken

	enable(&cfg.Connectors.Drone.ConnectorConfig, s.Drone.URL())
	cfg.Connectors.Drone.Token = SharedToken
	cfg.Connectors.Drone.Repos = []string{"o/r"}

	enable(&cfg.Connectors.Trilium.ConnectorConfig, s.Trilium.URL())
	cfg.Connectors.Trilium.Token = SharedToken

	enable(&cfg.Connectors.NocoDB.ConnectorConfig, s.NocoDB.URL())
	cfg.Connectors.NocoDB.Token = SharedToken
	cfg.Connectors.NocoDB.TableID = "bdd-table"

	enable(&cfg.Connectors.UptimeKuma.ConnectorConfig, s.UptimeKuma.URL())
	cfg.Connectors.UptimeKuma.Token = SharedToken

	enable(&cfg.Connectors.NetAlertX.ConnectorConfig, s.NetAlertX.URL())
	cfg.Connectors.NetAlertX.Token = SharedToken

	enable(&cfg.Connectors.Wakapi.ConnectorConfig, s.Wakapi.URL())
	cfg.Connectors.Wakapi.APIKey = SharedToken

	enable(&cfg.Connectors.Komga.ConnectorConfig, s.Komga.URL())
	cfg.Connectors.Komga.APIKey = SharedToken

	enable(&cfg.Connectors.MeTube.ConnectorConfig, s.MeTube.URL())

	enable(&cfg.Connectors.Navidrome.ConnectorConfig, s.Navidrome.URL())
	cfg.Connectors.Navidrome.Username = SharedUser
	cfg.Connectors.Navidrome.APIKey = SharedToken

	enable(&cfg.Connectors.Duplicati.ConnectorConfig, s.Duplicati.URL())
	cfg.Connectors.Duplicati.Password = SharedPassword

	enable(&cfg.Connectors.N8n.ConnectorConfig, s.N8n.URL())
	cfg.Connectors.N8n.APIKey = SharedToken

	enable(&cfg.Connectors.Grafana.ConnectorConfig, s.Grafana.URL())
	cfg.Connectors.Grafana.Token = SharedToken

	enable(&cfg.Connectors.Prometheus.ConnectorConfig, s.Prometheus.URL())

	enable(&cfg.Connectors.Flowbot.ConnectorConfig, s.Flowbot.URL())
	cfg.Connectors.Flowbot.Token = SharedToken
}
