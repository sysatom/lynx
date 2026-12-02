package server

import (
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/connector/drone"
	"github.com/sysatom/lynx/pkg/connector/fireflyiii"
	"github.com/sysatom/lynx/pkg/connector/gitea"
	"github.com/sysatom/lynx/pkg/connector/kanboard"
	"github.com/sysatom/lynx/pkg/connector/karakeep"
	"github.com/sysatom/lynx/pkg/connector/memos"
	"github.com/sysatom/lynx/pkg/connector/miniflux"
	"github.com/sysatom/lynx/pkg/connector/netalertx"
	"github.com/sysatom/lynx/pkg/connector/nocodb"
	"github.com/sysatom/lynx/pkg/connector/shiori"
	"github.com/sysatom/lynx/pkg/connector/transmission"
	"github.com/sysatom/lynx/pkg/connector/trilium"
	"github.com/sysatom/lynx/pkg/connector/uptimekuma"
	"github.com/sysatom/lynx/pkg/connector/wakapi"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
)

type connectorBuilder struct {
	enabled bool
	build   func() (connector.Connector, error)
}

// buildConnectors constructs every enabled polling connector and the
// catalog entries they contribute, on top of the built-in entries.
// GitHub is not built here: it stays on its webhook path.
func buildConnectors(cfg config.Config) ([]connector.Connector, []event.TypeCatalogEntry, error) {
	builders := []connectorBuilder{
		{cfg.Connectors.Miniflux.Enabled, func() (connector.Connector, error) { return miniflux.New(cfg.Connectors.Miniflux) }},
		{cfg.Connectors.Transmission.Enabled, func() (connector.Connector, error) { return transmission.New(cfg.Connectors.Transmission) }},
		{cfg.Connectors.Memos.Enabled, func() (connector.Connector, error) { return memos.New(cfg.Connectors.Memos) }},
		{cfg.Connectors.Gitea.Enabled, func() (connector.Connector, error) { return gitea.New(cfg.Connectors.Gitea) }},
		{cfg.Connectors.Shiori.Enabled, func() (connector.Connector, error) { return shiori.New(cfg.Connectors.Shiori) }},
		{cfg.Connectors.Karakeep.Enabled, func() (connector.Connector, error) { return karakeep.New(cfg.Connectors.Karakeep) }},
		{cfg.Connectors.Kanboard.Enabled, func() (connector.Connector, error) { return kanboard.New(cfg.Connectors.Kanboard) }},
		{cfg.Connectors.FireflyIII.Enabled, func() (connector.Connector, error) { return fireflyiii.New(cfg.Connectors.FireflyIII) }},
		{cfg.Connectors.Drone.Enabled, func() (connector.Connector, error) { return drone.New(cfg.Connectors.Drone) }},
		{cfg.Connectors.Trilium.Enabled, func() (connector.Connector, error) { return trilium.New(cfg.Connectors.Trilium) }},
		{cfg.Connectors.NocoDB.Enabled, func() (connector.Connector, error) { return nocodb.New(cfg.Connectors.NocoDB) }},
		{cfg.Connectors.UptimeKuma.Enabled, func() (connector.Connector, error) { return uptimekuma.New(cfg.Connectors.UptimeKuma) }},
		{cfg.Connectors.NetAlertX.Enabled, func() (connector.Connector, error) { return netalertx.New(cfg.Connectors.NetAlertX) }},
		{cfg.Connectors.Wakapi.Enabled, func() (connector.Connector, error) { return wakapi.New(cfg.Connectors.Wakapi) }},
	}
	var connectors []connector.Connector
	for _, b := range builders {
		if !b.enabled {
			continue
		}
		c, err := b.build()
		if err != nil {
			return nil, nil, err
		}
		connectors = append(connectors, c)
	}
	entries := event.DefaultCatalogEntries()
	names := make([]string, 0, len(connectors))
	for _, c := range connectors {
		entries = append(entries, c.CatalogEntries()...)
		names = append(names, c.Name())
	}
	if len(names) > 0 {
		flog.Module("server").Info().Strs("connectors", names).Msg("polling connectors enabled")
	}
	return connectors, entries, nil
}
